package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/app/upkeep"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type fakeUpdates struct {
	disabled bool
	folder   string

	lock      sync.Mutex
	checked   []string
	installed []string
	installAs func() error
}

func (f *fakeUpdates) source() updateSource {
	return updateSource{enabled: func() bool { return !f.disabled }, check: f.check, install: f.install}
}

func (f *fakeUpdates) check(_ context.Context, current string) (upkeep.Release, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.checked = append(f.checked, current)
	return upkeep.Release{Version: "1.3.0", Download: f.download}, nil
}

func (f *fakeUpdates) download(context.Context) (string, error) {
	folder, err := os.MkdirTemp(f.folder, "")
	return filepath.Join(folder, "installer"), err
}

func (f *fakeUpdates) install(_ context.Context, path string) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.installed = append(f.installed, path)
	return f.installAs()
}

func (f *fakeUpdates) counts() (checks, installs int) {
	f.lock.Lock()
	defer f.lock.Unlock()
	return len(f.checked), len(f.installed)
}

func newUpdateRig(t *testing.T) *testRig {
	t.Helper()
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.options.MenuOnly, rig.options.Version = true, "1.2.3"
	rig.updates = &fakeUpdates{folder: t.TempDir(), installAs: func() error { return nil }}
	return rig
}

func atStage(stage tray.UpdateStage) func(tray.State) bool {
	return func(state tray.State) bool { return isReady(state) && state.Update.Stage == stage }
}

func TestAnUpdateIsInstalledOnlyWhenAskedAndThenTheHostQuits(t *testing.T) {
	rig := newUpdateRig(t)
	wasOnline := true
	rig.updates.installAs = func() error {
		wasOnline = rig.host.connection.Load() != nil
		return nil
	}
	stop := rig.start(t)
	menu := rig.system.tray
	state := menu.await(t, "the update settings", func(state tray.State) bool { return isReady(state) && state.Update.Offered })
	if state.Version != "1.2.3" || state.Update.Automatic {
		t.Fatalf("shows %+v", state)
	}
	if checks, _ := rig.updates.counts(); checks != 0 {
		t.Fatal("checked for updates without being asked")
	}
	menu.actions.CheckForUpdates()
	found := menu.await(t, "the update", atStage(tray.UpdateAvailable))
	if _, installs := rig.updates.counts(); found.Update.Version != "1.3.0" || installs != 0 || rig.updates.checked[0] != "1.2.3" {
		t.Fatalf("found %+v and installed it %d times", found.Update, installs)
	}
	menu.actions.InstallUpdate()
	select {
	case <-menu.stopped:
	case <-time.After(waitLimit):
		t.Fatal("the host kept running")
	}
	must(t, stop())
	if _, installs := rig.updates.counts(); installs != 1 || wasOnline {
		t.Fatalf("installed %d times, still online: %v", installs, wasOnline)
	}
}

func TestARefusedUpdateBringsTheHostBack(t *testing.T) {
	rig := newUpdateRig(t)
	rig.updates.installAs = func() error { return errors.New("move OpenDesk to Applications") }
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	menu.actions.CheckForUpdates()
	menu.await(t, "the update", atStage(tray.UpdateAvailable))
	menu.actions.InstallUpdate()
	state := menu.await(t, "the host to return", func(state tray.State) bool {
		return isReady(state) && state.Update.Problem != ""
	})
	if state.Update.Problem != "The update couldn't be installed: move OpenDesk to Applications." || state.Problem != "" {
		t.Fatalf("shows %+v", state)
	}
	if left, err := os.ReadDir(rig.updates.folder); err != nil || len(left) != 0 {
		t.Fatalf("%d downloads are left, %v", len(left), err)
	}
}

func TestAnUpdateNeverInterruptsAViewer(t *testing.T) {
	rig := newUpdateRig(t)
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	rig.host.showViewer("Chrome")
	serving := rig.host.connection.Load()
	if err := rig.host.handOverUpdate(t.Context(), "installer"); !errors.Is(err, upkeep.ErrInUse) {
		t.Fatalf("answered %v", err)
	}
	if _, installs := rig.updates.counts(); installs != 0 || rig.host.connection.Load() != serving {
		t.Fatal("the viewer was interrupted")
	}
}

func TestAutomaticUpdatesWorkWithoutAReadablePairing(t *testing.T) {
	rig := newUpdateRig(t)
	rig.system.secrets.lockUp(errLocked, nil)
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the problem", func(state tray.State) bool { return state.Problem != "" })
	menu.actions.CheckForUpdates()
	menu.await(t, "the update", func(state tray.State) bool { return state.Update.Stage == tray.UpdateAvailable })
	menu.actions.InstallUpdate()
	select {
	case <-menu.stopped:
	case <-time.After(waitLimit):
		t.Fatal("the update was not installed")
	}
}

func TestUpdatesAreOnlyOfferedInThePackagedApp(t *testing.T) {
	for name, prepare := range map[string]func(*testRig){
		"built from source": func(rig *testRig) { rig.options.MenuOnly = false },
		"unofficial":        func(rig *testRig) { rig.updates.disabled = true },
	} {
		t.Run(name, func(t *testing.T) {
			rig := newUpdateRig(t)
			must(t, os.WriteFile(filepath.Join(string(rig.options.Folder), "updates.json"), []byte(`{"automatic":true}`), 0o600))
			prepare(rig)
			stop := rig.start(t)
			state := rig.system.tray.await(t, "the host to be ready", isReady)
			actions := rig.system.tray.actions
			if state.Version != "1.2.3" || state.Update.Offered || actions.CheckForUpdates != nil || actions.InstallUpdate != nil {
				t.Fatalf("shows %+v", state)
			}
			must(t, stop())
			if checks, _ := rig.updates.counts(); checks != 0 {
				t.Fatal("checked for updates")
			}
		})
	}
}

func TestAHeadlessHostNeverChecksForUpdates(t *testing.T) {
	rig := newUpdateRig(t)
	rig.options.Headless = true
	must(t, os.WriteFile(filepath.Join(string(rig.options.Folder), "updates.json"), []byte(`{"automatic":true}`), 0o600))
	stop := rig.start(t)
	rig.awaitLine(t, "OPENDESK_STATUS=ready")
	must(t, stop())
	if checks, _ := rig.updates.counts(); checks != 0 {
		t.Fatal("checked for updates")
	}
}

func TestASavedChoiceChecksAtLaunch(t *testing.T) {
	rig := newUpdateRig(t)
	stop := rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	menu.actions.SetAutomaticUpdates(true)
	menu.await(t, "the update", atStage(tray.UpdateWaiting))
	must(t, stop())
	rig.start(t)
	state := rig.system.tray.await(t, "the update again", atStage(tray.UpdateWaiting))
	if checks, installs := rig.updates.counts(); checks != 2 || installs != 0 || !state.Update.Automatic {
		t.Fatalf("%d checks, %d installations, shows %+v", checks, installs, state.Update)
	}
}

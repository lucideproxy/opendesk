package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/tray"
)

func newScreenRig(t *testing.T) *testRig {
	t.Helper()
	rig := newRig(t)
	rig.options.Source = SourceScreen
	rig.pairBefore(t, protocol.IssuerDevice)
	return rig
}

func usesVirtualMonitor(state tray.State) bool {
	return isReady(state) && state.CanUseVirtualMonitor && state.VirtualMonitor
}

func (r *testRig) visit(t *testing.T) *display.Visitor {
	t.Helper()
	visitor := r.host.monitor.NewVisitor(false)
	visitor.Enter()
	visitor.Ready(t.Context())
	return visitor
}

func TestTheVirtualMonitorIsOffUntilChosenAndThenRemembered(t *testing.T) {
	rig := newScreenRig(t)
	stop := rig.start(t)
	state := rig.system.tray.await(t, "the host to be ready", isReady)
	if !state.CanUseVirtualMonitor || state.VirtualMonitor || state.Problem != "" {
		t.Fatalf("shows %+v", state)
	}
	rig.visit(t).Leave()
	if opened, _ := rig.system.monitors.count(); opened != 0 {
		t.Fatal("created a monitor nobody asked for")
	}
	rig.system.tray.actions.SetVirtualMonitor(true)
	rig.system.tray.await(t, "the setting", usesVirtualMonitor)
	must(t, stop())

	stop = rig.start(t)
	rig.system.tray.await(t, "the setting to return", usesVirtualMonitor)
	rig.visit(t)
	if _, present := rig.system.monitors.count(); present != 1 {
		t.Fatalf("%d monitors", present)
	}
	must(t, stop())
	if _, present := rig.system.monitors.count(); present != 0 {
		t.Fatal("the monitor outlived the host")
	}

	rig.start(t)
	rig.system.tray.await(t, "the setting to return", usesVirtualMonitor)
	rig.system.tray.actions.SetVirtualMonitor(false)
	rig.system.tray.await(t, "the setting", func(state tray.State) bool { return !state.VirtualMonitor })
	if enabled, err := rig.vault().VirtualMonitor(false); err != nil || enabled {
		t.Fatalf("saved %v, %v", enabled, err)
	}
}

func TestTheAppMatchesTheDisplayByDefaultUntilToldNotTo(t *testing.T) {
	rig := newScreenRig(t)
	rig.options.MenuOnly, rig.system.monitors.onByDefault = true, true
	stop := rig.start(t)
	rig.system.tray.await(t, "the setting to be on", usesVirtualMonitor)
	rig.visit(t)
	if _, present := rig.system.monitors.count(); present != 1 {
		t.Fatalf("%d monitors", present)
	}
	rig.system.tray.actions.SetVirtualMonitor(false)
	isOff := func(state tray.State) bool {
		return isReady(state) && state.CanUseVirtualMonitor && !state.VirtualMonitor
	}
	rig.system.tray.await(t, "the setting to be off", isOff)
	must(t, stop())
	if _, present := rig.system.monitors.count(); present != 0 {
		t.Fatal("the display stayed matched after the host stopped")
	}

	opened, _ := rig.system.monitors.count()
	stop = rig.start(t)
	rig.system.tray.await(t, "the setting to stay off", isOff)
	rig.visit(t)
	if again, _ := rig.system.monitors.count(); again != opened {
		t.Fatal("ignored the choice to keep the resolution")
	}
	must(t, stop())
}

func TestMatchingIsOffByDefaultOutsideTheWindowsApp(t *testing.T) {
	for name, prepare := range map[string]func(*testRig){
		"command line":     func(rig *testRig) { rig.system.monitors.onByDefault = true },
		"another platform": func(rig *testRig) { rig.options.MenuOnly = true },
	} {
		t.Run(name, func(t *testing.T) {
			rig := newScreenRig(t)
			prepare(rig)
			rig.start(t)
			state := rig.system.tray.await(t, "the host to be ready", isReady)
			rig.visit(t)
			if opened, _ := rig.system.monitors.count(); opened != 0 || state.VirtualMonitor {
				t.Fatalf("opened %d monitors, shows %+v", opened, state)
			}
		})
	}
}

func TestTheCommandLineMatchesTheDisplayWithoutSavingIt(t *testing.T) {
	rig := newScreenRig(t)
	rig.options.Headless, rig.options.MatchDisplay = true, true
	stop := rig.start(t)
	rig.awaitLine(t, "OPENDESK_STATUS=ready")
	rig.visit(t)
	if _, present := rig.system.monitors.count(); present != 1 {
		t.Fatalf("%d monitors", present)
	}
	must(t, stop())
	if _, present := rig.system.monitors.count(); present != 0 {
		t.Fatal("the display stayed matched after the host stopped")
	}
	if enabled, err := rig.vault().VirtualMonitor(false); err != nil || enabled {
		t.Fatalf("saved %v, %v", enabled, err)
	}
}

func TestAskingForTheImpossibleOnTheCommandLineIsAProblem(t *testing.T) {
	rig := newScreenRig(t)
	rig.options.Headless, rig.options.MatchDisplay = true, true
	rig.system.monitors.unsupported = errors.ErrUnsupported
	rig.start(t)
	rig.awaitLine(t, "OPENDESK_PROBLEM=The shared screen can't match the viewer: .+")
}

func TestARefusedVirtualMonitorIsAProblem(t *testing.T) {
	rig := newScreenRig(t)
	must(t, rig.vault().SetVirtualMonitor(true))
	rig.system.monitors.err = errors.New("refused")
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the setting", usesVirtualMonitor)
	rig.visit(t)
	state := menu.await(t, "the problem", func(state tray.State) bool { return state.Problem != "" })
	if state.Problem != sentence(display.ErrUnavailable) || !state.VirtualMonitor {
		t.Fatalf("shows %+v", state)
	}
	if !strings.Contains(rig.log.String(), "refused") {
		t.Error("the reason is not logged")
	}
	menu.actions.SetVirtualMonitor(false)
	menu.await(t, "the problem to clear", func(state tray.State) bool { return state.Problem == "" })
}

func TestTheVirtualMonitorIsHiddenWhereItCannotWork(t *testing.T) {
	for name, prepare := range map[string]func(*testRig){
		"test pattern": func(rig *testRig) { rig.options.Source = SourcePattern },
		"unsupported":  func(rig *testRig) { rig.system.monitors.unsupported = errors.ErrUnsupported },
	} {
		t.Run(name, func(t *testing.T) {
			rig := newScreenRig(t)
			prepare(rig)
			must(t, rig.vault().SetVirtualMonitor(true))
			rig.start(t)
			menu := rig.system.tray
			menu.await(t, "the host to be ready", isReady)
			menu.actions.SetVirtualMonitor(true)
			menu.actions.SetStartAtLogin(true)
			state := menu.await(t, "the next setting", func(state tray.State) bool { return state.StartAtLogin })
			if state.CanUseVirtualMonitor || state.VirtualMonitor || state.Problem != "" {
				t.Fatalf("shows %+v", state)
			}
			rig.visit(t)
			if opened, _ := rig.system.monitors.count(); opened != 0 {
				t.Fatal("created a monitor")
			}
		})
	}
}

func TestAnUnsavedVirtualMonitorSettingStillWorks(t *testing.T) {
	rig := newScreenRig(t)
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	settings := filepath.Join(string(rig.options.Folder), "host.json")
	must(t, os.Remove(settings))
	must(t, os.Mkdir(settings, 0o700))
	menu.actions.SetVirtualMonitor(true)
	menu.await(t, "the problem", func(state tray.State) bool { return state.VirtualMonitor && state.Problem != "" })
	must(t, os.Remove(settings))
	menu.actions.SetVirtualMonitor(false)
	menu.await(t, "the problem to clear", func(state tray.State) bool { return !state.VirtualMonitor && state.Problem == "" })
}

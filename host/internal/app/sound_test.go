package app

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/pairing"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/session"
	"github.com/lucideproxy/opendesk/host/internal/tray"
)

func (r *testRig) offersSound(t *testing.T, machine *pairing.Machine) bool {
	t.Helper()
	answer := r.server.request(t, machine.ID, r.issuer)
	offer, ok := answer.(protocol.SessionOffer)
	if !ok {
		t.Fatalf("answered with %+v", answer)
	}
	return strings.Contains(offer.SDP, "m=audio")
}

func (r *testRig) shareSound(t *testing.T, enabled bool) {
	t.Helper()
	r.system.tray.actions.SetSoundSharing(enabled)
	r.system.tray.await(t, "the setting", func(state tray.State) bool { return state.SoundSharing == enabled })
	r.awaitSaved(t, enabled)
}

func (r *testRig) awaitSaved(t *testing.T, enabled bool) {
	t.Helper()
	r.system.tray.await(t, "the setting to be saved", func(tray.State) bool {
		saved, err := r.vault().SoundSharing()
		return err == nil && saved == enabled
	})
}

type stalledStore struct{ entered, release chan struct{} }

func (r *testRig) stallSoundStore(t *testing.T) stalledStore {
	t.Helper()
	stalled := stalledStore{entered: make(chan struct{}, 8), release: make(chan struct{})}
	r.storeSound = func(vault *pairing.Vault, enabled bool) error {
		stalled.entered <- struct{}{}
		<-stalled.release
		return vault.SetSoundSharing(enabled)
	}
	return stalled
}

func (s stalledStore) awaitSave(t *testing.T) {
	t.Helper()
	select {
	case <-s.entered:
	case <-time.After(waitLimit):
		t.Fatal("nothing was saved")
	}
}

func TestSoundStopsBeforeAStalledSave(t *testing.T) {
	rig := newRig(t)
	machine := rig.pairBefore(t, protocol.IssuerDevice)
	must(t, rig.vault().SetSoundSharing(true))
	stalled := rig.stallSoundStore(t)
	stop := rig.start(t)
	release := sync.OnceFunc(func() { close(stalled.release) })
	t.Cleanup(release)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	if !rig.offersSound(t, machine) {
		t.Fatal("no sound is offered")
	}
	shared := rig.host.sound.current()
	menu.actions.SetSoundSharing(false)
	if !shared.Stopped() {
		t.Fatal("the sound goes on after opting out")
	}
	stalled.awaitSave(t)
	if state := menu.await(t, "the setting", func(tray.State) bool { return true }); state.SoundSharing || rig.offersSound(t, machine) {
		t.Fatalf("shows %+v while the save is stalled", state)
	}
	if saved, err := rig.vault().SoundSharing(); err != nil || !saved {
		t.Fatalf("saved %v, %v before the save went on", saved, err)
	}
	release()
	must(t, stop())
	if saved, err := rig.vault().SoundSharing(); err != nil || saved {
		t.Fatalf("saved %v, %v", saved, err)
	}
}

func TestOptingOutDoesNotWaitForAnEarlierSave(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	stalled := rig.stallSoundStore(t)
	stop := rig.start(t)
	release := sync.OnceFunc(func() { close(stalled.release) })
	t.Cleanup(release)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	menu.actions.SetSoundSharing(true)
	shared := rig.host.sound.current()
	stalled.awaitSave(t)
	for range 2 * commandQueueSize {
		menu.actions.SetStartAtLogin(true)
	}
	menu.actions.SetSoundSharing(false)
	if !shared.Stopped() || rig.host.sound.current() != nil {
		t.Fatal("opting out waits for the save of opting in")
	}
	release()
	must(t, stop())
	if saved, err := rig.vault().SoundSharing(); err != nil || saved {
		t.Fatalf("saved %v, %v", saved, err)
	}
}

func TestTheCommandLineDecidesAboutSoundWithoutTheSetting(t *testing.T) {
	for kind, want := range map[SoundKind]bool{SoundOff: false, SoundTone: true, SoundSystem: true} {
		t.Run("sound "+string(kind), func(t *testing.T) {
			rig := newRig(t)
			rig.options.Sound = kind
			machine := rig.pairBefore(t, protocol.IssuerDevice)
			must(t, rig.vault().SetSoundSharing(!want))
			rig.start(t)
			menu := rig.system.tray
			menu.await(t, "the host to be ready", isReady)
			menu.actions.SetSoundSharing(!want)
			menu.actions.SetStartAtLogin(true)
			state := menu.await(t, "the next setting", func(state tray.State) bool { return state.StartAtLogin })
			if state.CanShareSound || state.SoundSharing || rig.offersSound(t, machine) != want {
				t.Fatalf("shows %+v", state)
			}
			if saved, err := rig.vault().SoundSharing(); err != nil || saved == want {
				t.Fatalf("saved %v, %v", saved, err)
			}
		})
	}
}

func TestSoundSharingIsOffUntilChosenAndThenRemembered(t *testing.T) {
	rig := newRig(t)
	machine := rig.pairBefore(t, protocol.IssuerDevice)
	stop := rig.start(t)
	state := rig.system.tray.await(t, "the host to be ready", isReady)
	if !state.CanShareSound || state.SoundSharing || state.Problem != "" || rig.offersSound(t, machine) {
		t.Fatalf("shows %+v", state)
	}
	rig.shareSound(t, true)
	if !rig.offersSound(t, machine) {
		t.Fatal("no sound is offered after opting in")
	}
	must(t, stop())
	if end, ended := rig.server.next(t).(protocol.SessionEnd); !ended {
		t.Fatalf("stopped with %+v", end)
	}

	stop = rig.start(t)
	rig.system.tray.await(t, "the setting to return", func(state tray.State) bool { return isReady(state) && state.SoundSharing })
	if !rig.offersSound(t, machine) {
		t.Fatal("no sound is offered after a restart")
	}
	rig.shareSound(t, false)
	if rig.offersSound(t, machine) {
		t.Fatal("sound is still offered after opting out")
	}
	must(t, stop())
	if saved, err := rig.vault().SoundSharing(); err != nil || saved {
		t.Fatalf("saved %v, %v", saved, err)
	}
}

func TestSoundSharingIsHiddenWhereItCannotWork(t *testing.T) {
	rig := newRig(t)
	rig.system.soundErr = errors.ErrUnsupported
	machine := rig.pairBefore(t, protocol.IssuerDevice)
	must(t, rig.vault().SetSoundSharing(true))
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	menu.actions.SetSoundSharing(true)
	menu.actions.SetStartAtLogin(true)
	state := menu.await(t, "the next setting", func(state tray.State) bool { return state.StartAtLogin })
	if state.CanShareSound || state.SoundSharing || state.Problem != "" || rig.offersSound(t, machine) {
		t.Fatalf("shows %+v", state)
	}
}

func TestSoundStopsEvenWhenTheSettingCannotBeSaved(t *testing.T) {
	rig := newRig(t)
	machine := rig.pairBefore(t, protocol.IssuerDevice)
	must(t, rig.vault().SetSoundSharing(true))
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	settings := filepath.Join(string(rig.options.Folder), "host.json")
	must(t, os.Remove(settings))
	must(t, os.Mkdir(settings, 0o700))
	menu.actions.SetSoundSharing(false)
	state := menu.await(t, "the problem", func(state tray.State) bool { return state.Problem != "" })
	if !strings.HasPrefix(state.Problem, "The sound setting isn't saved: ") || rig.offersSound(t, machine) {
		t.Fatalf("shows %+v", state)
	}
	must(t, os.Remove(settings))
	rig.shareSound(t, true)
	menu.await(t, "the problem to clear", func(state tray.State) bool { return state.Problem == "" })
}

func TestAnUnsavedSoundSettingStaysVisibleUntilItIsSaved(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(strconv.FormatBool(enabled), func(t *testing.T) {
			rig := newRig(t)
			rig.pairBefore(t, protocol.IssuerDevice)
			must(t, rig.vault().SetSoundSharing(!enabled))
			var writable atomic.Bool
			var tries atomic.Int32
			rig.storeSound = func(vault *pairing.Vault, enabled bool) error {
				defer tries.Add(1)
				if !writable.Load() {
					return errors.New("disk full")
				}
				return vault.SetSoundSharing(enabled)
			}
			rig.start(t)
			menu := rig.system.tray
			if state := menu.await(t, "the host to be ready", isReady); state.SoundUnsaved != "" {
				t.Fatalf("warns about %q before any change", state.SoundUnsaved)
			}
			rig.host.board.report(topicScreen, errors.New("no screen"))
			menu.actions.SetSoundSharing(enabled)
			warns := func(state tray.State) bool {
				return state.SoundUnsaved == "The sound setting isn't saved: disk full."
			}
			if state := menu.await(t, "the warning", warns); state.Problem != "No screen." || state.SoundSharing != enabled {
				t.Fatalf("shows %+v", state)
			}
			shared := rig.host.sound.current()
			menu.actions.SaveSoundSharing()
			menu.await(t, "the second try", func(tray.State) bool { return tries.Load() == 2 })
			menu.await(t, "the warning to stay", warns)
			writable.Store(true)
			menu.actions.SaveSoundSharing()
			state := menu.await(t, "the warning to clear", func(state tray.State) bool { return state.SoundUnsaved == "" })
			if state.SoundSharing != enabled || rig.host.sound.current() != shared {
				t.Fatalf("saving again changed the setting: %+v", state)
			}
			rig.awaitSaved(t, enabled)
		})
	}
}

func TestSoundCannotBeTurnedOnWhileSomeoneIsConnected(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	expect := func(want bool) {
		t.Helper()
		state := menu.await(t, "the menu", func(tray.State) bool { return true })
		if state.SoundSharing != want || (rig.host.sound.current() != nil) != want {
			t.Fatalf("shows %+v, want the sound %v", state, want)
		}
	}
	rig.host.showViewer("Chrome")
	menu.actions.SetSoundSharing(true)
	expect(false)
	menu.actions.SaveSoundSharing()
	expect(false)
	if saved, err := rig.vault().SoundSharing(); err != nil || saved {
		t.Fatalf("saved %v, %v", saved, err)
	}

	rig.host.showViewer("")
	menu.actions.SetSoundSharing(true)
	expect(true)
	rig.host.showViewer("Chrome")
	menu.actions.SetSoundSharing(false)
	expect(false)
	menu.actions.SetSoundSharing(true)
	expect(false)
	rig.awaitSaved(t, false)
}

func TestAnUnreadableSoundSettingMeansNoSound(t *testing.T) {
	rig := newRig(t)
	must(t, os.WriteFile(filepath.Join(string(rig.options.Folder), "host.json"), []byte("{"), 0o600))
	rig.start(t)
	state := rig.system.tray.await(t, "the setting", func(state tray.State) bool { return state.CanShareSound })
	if state.SoundSharing || !strings.HasPrefix(state.SoundUnsaved, "The sound setting can't be read: ") {
		t.Fatalf("shows %+v", state)
	}
}

func TestSoundProblemsAreShownWhileTheyLast(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	rig.host.showSessionProblem(session.ProblemSound, errors.New("no speakers"))
	menu.await(t, "the problem", func(state tray.State) bool {
		return state.Problem == "The sound can't be shared: no speakers."
	})
	rig.host.showSessionProblem(session.ProblemSound, nil)
	menu.await(t, "the problem to clear", func(state tray.State) bool { return state.Problem == "" })
	rig.host.showSessionProblem(session.ProblemSound, audio.ErrPermission)
	if state := menu.await(t, "the host to be ready", isReady); state.Problem != "" {
		t.Fatalf("the permission the window already asks for is also a problem: %q", state.Problem)
	}
}

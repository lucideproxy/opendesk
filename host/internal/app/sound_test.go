package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	rig.shareSound(t, false)
	state := menu.await(t, "the problem", func(state tray.State) bool { return state.Problem != "" })
	if !strings.HasPrefix(state.Problem, "The sound setting isn't saved: ") || rig.offersSound(t, machine) {
		t.Fatalf("shows %+v", state)
	}
	must(t, os.Remove(settings))
	rig.shareSound(t, true)
	menu.await(t, "the problem to clear", func(state tray.State) bool { return state.Problem == "" })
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

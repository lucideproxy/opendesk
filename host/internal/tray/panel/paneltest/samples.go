package paneltest

import (
	"fmt"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

const (
	Server    = "https://desk.example.com"
	SignInURL = Server + "/add#login=FIRST.secret"
	AppCode   = "ABCDE-FGHJK-MNPQR-STVWX"
)

type Sample struct {
	Name     string
	Settings bool
	State    tray.State
	Form     panel.ServerForm
}

func (s Sample) Page(words panel.Words) panel.Page {
	if s.Settings {
		return panel.SettingsPage(words, s.State)
	}
	return panel.HomePage(words, s.State, nil, s.Form)
}

func Samples() []Sample { return append(homes(), settings()...) }

func homes() []Sample {
	unpaired := tray.State{MachineName: "Studio PC", Server: Server, CanChangeServer: true}
	asking := tray.State{MachineName: "Studio PC", NeedsServer: true, CanChangeServer: true}
	ready := tray.State{Status: tray.StatusReady, MachineName: "Studio PC", Server: Server}
	const name = "Chrome on Android"
	home := func(name string, state tray.State, change func(*tray.State)) Sample {
		change(&state)
		return Sample{Name: name, State: state}
	}
	form := func(name string, state tray.State, form panel.ServerForm) Sample {
		return Sample{Name: name, State: state, Form: form}
	}
	return []Sample{
		{Name: "starting", State: tray.State{MachineName: "Studio PC"}},
		{Name: "cannot-start", State: tray.State{MachineName: "Studio PC", Problem: "The settings folder can't be opened."}},
		{Name: "start-over", State: tray.State{MachineName: "Studio PC", CanStartOver: true, Problem: "x"}},
		form("needs-server", asking, panel.ServerForm{}),
		form("checking", asking, panel.ServerForm{Checking: true}),
		form("refused", asking, panel.ServerForm{Failure: "Plain http works only for this computer."}),
		form("changing", unpaired, panel.ServerForm{Editing: true}),
		form("waiting-code", unpaired, panel.ServerForm{}),
		home("pairing", unpaired, func(s *tray.State) { s.SignInURL = SignInURL }),
		home("pairing-failed", unpaired, func(s *tray.State) { s.Problem = "The server didn't answer." }),
		home("app-waiting", unpaired, func(s *tray.State) { s.PairingWithApp = true }),
		home("app-code", unpaired, func(s *tray.State) {
			s.PairingWithApp, s.PairingCode = true, AppCode
			s.CodeExpiresAt = time.Date(2026, time.December, 22, 12, 34, 0, 0, time.Local)
		}),
		home("app-expired", unpaired, func(s *tray.State) { s.PairingWithApp, s.Problem = true, "Pairing code expired." }),
		home("ready", ready, func(*tray.State) {}),
		home("offline", ready, func(s *tray.State) { s.Status = tray.StatusOffline }),
		home("connected", ready, func(s *tray.State) { s.Status, s.ViewerName = tray.StatusConnected, name }),
		home("connected-notice", ready, func(s *tray.State) {
			s.Status, s.ViewerName, s.SignInURL = tray.StatusConnected, name, SignInURL
			s.Notice = name + " got access by signing in to your account. Its key is AB12 CD34. If this wasn't you, " +
				"remove it and change your password."
		}),
		home("notice", ready, func(s *tray.State) {
			s.Notice = name + " got access by pairing. Its key is AB12 CD34. If this wasn't you, remove its access."
		}),
		home("long-names", ready, func(s *tray.State) {
			s.Status, s.MachineName = tray.StatusConnected, "Reception desktop computer, second floor, left"
			s.ViewerName = "Firefox on a borrowed Windows laptop computer"
			s.Problem = "The screen can't be captured: access is denied (0x80070005)."
		}),
		home("right-to-left", ready, func(s *tray.State) {
			s.Status, s.MachineName, s.ViewerName = tray.StatusConnected, "המחשב של דנה (משרד)", "هاتف سارة"
			s.Notice = s.ViewerName + " got access by pairing. Its key is AB12 CD34. If this wasn't you, remove its access."
		}),
	}
}

func settings() []Sample {
	added := time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC)
	paired := tray.State{
		Status: tray.StatusReady, MachineName: "Studio PC", Server: Server, CanStartAtLogin: true, StartAtLogin: true,
		Access: []tray.Access{
			{ID: "1", Name: "Sam's laptop", Fingerprint: "AB12 CD34 EF56 7890", AddedAt: added},
			{ID: "2", Name: "Paired device", Fingerprint: "EF56 7890 AB12 CD34", AddedAt: added, IsService: true},
		},
	}
	crowded := paired
	crowded.CanUseVirtualMonitor, crowded.CanShareSound, crowded.Access = true, true, nil
	for index := range 12 {
		crowded.Access = append(crowded.Access, tray.Access{
			ID: fmt.Sprint(index), Name: fmt.Sprintf("Browser %d", index+1), Fingerprint: "AB12 CD34 EF56 7890", AddedAt: added,
		})
	}
	unsaved := paired
	unsaved.CanShareSound, unsaved.SoundUnsaved = true, "The sound setting isn't saved: access is denied (0x80070005)."
	locked := unsaved
	locked.Status = tray.StatusConnected
	return append([]Sample{
		{Name: "settings-sound-locked", Settings: true, State: locked},
		{Name: "settings-sound-unsaved", Settings: true, State: unsaved},
		{Name: "settings", Settings: true, State: paired},
		{Name: "settings-crowded", Settings: true, State: crowded},
		{Name: "settings-empty", Settings: true, State: tray.State{Server: Server, CanChangeServer: true, CanStartAtLogin: true}},
		{Name: "settings-unset", Settings: true, State: tray.State{NeedsServer: true, CanChangeServer: true}},
	}, updates(paired)...)
}

func updates(paired tray.State) []Sample {
	paired.Version = "1.2.3"
	sample := func(name string, status tray.Status, update tray.Update) Sample {
		state := paired
		state.Status, state.Update = status, update
		return Sample{Name: name, Settings: true, State: state}
	}
	const next = "1.3.0"
	return []Sample{
		sample("settings-version", tray.StatusReady, tray.Update{}),
		sample("settings-updates", tray.StatusReady, tray.Update{Offered: true}),
		sample("settings-update-check", tray.StatusReady, tray.Update{Offered: true, Automatic: true, Stage: tray.UpdateChecking}),
		sample("settings-update-ready", tray.StatusReady, tray.Update{Offered: true, Stage: tray.UpdateAvailable, Version: next}),
		sample("settings-update-waiting", tray.StatusConnected, tray.Update{
			Offered: true, Automatic: true, Stage: tray.UpdateWaiting, Version: next,
		}),
		sample("settings-update-download", tray.StatusReady, tray.Update{Offered: true, Stage: tray.UpdateDownloading, Version: next}),
		sample("settings-update-failed", tray.StatusReady, tray.Update{
			Offered: true, Problem: "The update couldn't be installed: the file does not match its signed SHA-256.",
		}),
	}
}

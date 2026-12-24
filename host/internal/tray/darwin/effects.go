//go:build darwin

package darwin

import (
	"slices"
	"strconv"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

const (
	privacySettings         = "x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension"
	screenRecordingSettings = privacySettings + "?Privacy_ScreenCapture"
	accessibilitySettings   = privacySettings + "?Privacy_Accessibility"
)

type confirmation struct{ question, detail, action string }

type effects struct {
	actions                tray.Actions
	copy                   func(text string)
	openURL                func(url string)
	confirm                func(confirmation) bool
	editServer             func()
	keepServer             func()
	submitServer           func(address string)
	showHome               func()
	showSettings           func()
	requestScreenRecording func()
	requestAccessibility   func()
}

func systemEffects() effects {
	return effects{
		copy:                   func(text string) { copyText(generalPasteboard, text) },
		openURL:                openURL,
		confirm:                confirmWithUser,
		requestScreenRecording: systemPermission(screenRecordingService, requestScreenRecording).request,
		requestAccessibility:   systemPermission(accessibilityService, requestAccessibility).request,
	}
}

func (e effects) perform(chosen command, payload string, state tray.State) {
	switch chosen {
	case commandPair:
		start(e.actions.Pair)
	case commandStartOver:
		e.startOver()
	case commandUnpair:
		e.unpair()
	case commandDisconnect:
		start(e.actions.Disconnect)
	case commandRemoveAccess:
		e.removeAccess(payload, state.Access)
	case commandDismissNotice:
		start(e.actions.DismissNotice)
	case commandAllowScreenRecording:
		e.requestScreenRecording()
		e.openURL(screenRecordingSettings)
	case commandAllowAccessibility:
		e.requestAccessibility()
		e.openURL(accessibilitySettings)
	case commandSetStartAtLogin:
		startWith(e.actions.SetStartAtLogin, payload == strconv.FormatBool(true))
	case commandSetVirtualMonitor:
		startWith(e.actions.SetVirtualMonitor, payload == strconv.FormatBool(true))
	case commandCopy:
		e.copy(payload)
	case commandAskServer:
		e.editServer()
	case commandCancelServer:
		e.keepServer()
	case commandSubmitServer:
		e.submitServer(payload)
	case commandOpenPage:
		e.openURL(payload)
	case commandShowHome:
		e.showHome()
	case commandShowSettings:
		e.showSettings()
	case commandQuit:
		start(e.actions.Quit)
	}
}

func (e effects) startOver() {
	if e.confirm(confirmation{
		question: "Start over on this Mac?",
		detail:   "The old pairing is erased. You enter your server and a new pairing code again.",
		action:   "Start Over",
	}) {
		start(e.actions.StartOver)
	}
}

func (e effects) unpair() {
	if e.confirm(confirmation{
		question: "Unpair this Mac?",
		detail:   "Nobody can connect until you pair it again. Remove the old entry in your dashboard too.",
		action:   "Unpair",
	}) {
		start(e.actions.Unpair)
	}
}

func (e effects) removeAccess(id string, list []tray.Access) {
	index := slices.IndexFunc(list, func(entry tray.Access) bool { return entry.ID == id })
	if index < 0 {
		return
	}
	entry, consequence := list[index], "It can't connect until it signs in again."
	if entry.IsService {
		consequence = "It can't connect until you pair this Mac again."
	}
	if e.confirm(confirmation{
		question: "Remove access for “" + displayName(entry.Name) + "”?",
		detail:   "Fingerprint " + printable(entry.Fingerprint) + ". " + consequence,
		action:   "Remove Access",
	}) {
		startWith(e.actions.RemoveAccess, id)
	}
}

func start(action func()) {
	if action != nil {
		go action()
	}
}

func startWith[T any](action func(T), value T) {
	if action != nil {
		go action(value)
	}
}

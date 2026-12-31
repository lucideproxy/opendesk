package panel

import (
	"slices"
	"strconv"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type Confirmation struct{ Question, Detail, Action string }

type Effects struct {
	Words        Words
	Actions      tray.Actions
	Copy         func(text string)
	OpenURL      func(url string)
	Confirm      func(Confirmation) bool
	EditServer   func()
	KeepServer   func()
	SubmitServer func(address string)
	ShowHome     func()
	ShowSettings func()
	AskSystem    func(Command)
}

func (e Effects) Perform(chosen Command, payload string, state tray.State) {
	switch chosen {
	case CommandNone:
	case CommandPair:
		start(e.Actions.Pair)
	case CommandPairWithApp:
		e.pairWithApp(state)
	case CommandStartOver:
		e.startOver()
	case CommandUnpair:
		e.unpair(state.Access)
	case CommandDisconnect:
		start(e.Actions.Disconnect)
	case CommandRemoveAccess:
		e.removeAccess(payload, state.Access)
	case CommandDismissNotice:
		startWith(e.Actions.DismissNotice, payload)
	case CommandSetStartAtLogin:
		startWith(e.Actions.SetStartAtLogin, payload == strconv.FormatBool(true))
	case CommandSetVirtualMonitor:
		startWith(e.Actions.SetVirtualMonitor, payload == strconv.FormatBool(true))
	case CommandSetSoundSharing:
		startWith(e.Actions.SetSoundSharing, payload == strconv.FormatBool(true))
	case CommandSaveSoundSharing:
		start(e.Actions.SaveSoundSharing)
	case CommandSetAutomaticUpdates:
		startWith(e.Actions.SetAutomaticUpdates, payload == strconv.FormatBool(true))
	case CommandCheckForUpdates:
		start(e.Actions.CheckForUpdates)
	case CommandInstallUpdate:
		start(e.Actions.InstallUpdate)
	case CommandCopy:
		e.Copy(payload)
	case CommandAskServer:
		e.EditServer()
	case CommandCancelServer:
		e.KeepServer()
	case CommandSubmitServer:
		e.SubmitServer(payload)
	case CommandOpenPage:
		e.OpenURL(payload)
	case CommandShowHome:
		e.ShowHome()
	case CommandShowSettings:
		e.ShowSettings()
	case CommandQuit:
		start(e.Actions.Quit)
	default:
		if e.AskSystem != nil {
			e.AskSystem(chosen)
		}
	}
}

func (e Effects) startOver() {
	if e.Confirm(Confirmation{
		Question: "Start over on " + e.Words.ThisMachine + "?",
		Detail:   "The saved access keys will be erased. You will need to sign in again.",
		Action:   "Start Over",
	}) {
		start(e.Actions.StartOver)
	}
}

func (e Effects) pairWithApp(state tray.State) {
	if state.PairingWithApp || e.Confirm(Confirmation{
		Question: "Pair with another app?",
		Detail: "The app you enter the code in can see and control " + e.Words.ThisMachine +
			" until you remove it. Only use an app you trust, and don't share the code with anyone.",
		Action: "Show Code",
	}) {
		start(e.Actions.PairWithApp)
	}
}

func (e Effects) unpair(list []tray.Access) {
	consequence := "OpenDesk also tries to remove " + e.Words.ThisMachine +
		" from your account. If the old entry stays in your dashboard, remove it there."
	if addedByService(list) {
		consequence = "The service that added " + e.Words.ThisMachine + " may still list it."
	}
	if e.Confirm(Confirmation{
		Question: "Unpair " + e.Words.ThisMachine + "?",
		Detail:   untilPairedAgain(list) + " " + consequence,
		Action:   "Unpair",
	}) {
		start(e.Actions.Unpair)
	}
}

func (e Effects) removeAccess(id string, list []tray.Access) {
	index := slices.IndexFunc(list, func(entry tray.Access) bool { return entry.ID == id })
	if index < 0 {
		return
	}
	entry, consequence := list[index], "It can't connect until it signs in again."
	if entry.IsService {
		consequence = "It can't connect until you pair " + e.Words.ThisMachine + " again."
	}
	if e.Confirm(Confirmation{
		Question: "Remove access for “" + DisplayName(entry.Name) + "”?",
		Detail:   "Fingerprint " + Printable(entry.Fingerprint) + ". " + consequence,
		Action:   "Remove Access",
	}) {
		startWith(e.Actions.RemoveAccess, id)
	}
}

func addedByService(list []tray.Access) bool {
	return slices.ContainsFunc(list, func(entry tray.Access) bool { return entry.IsService })
}

func untilPairedAgain(list []tray.Access) string {
	if addedByService(list) {
		return "Nobody can connect until you pair it again."
	}
	return "Nobody can connect until you sign in again."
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

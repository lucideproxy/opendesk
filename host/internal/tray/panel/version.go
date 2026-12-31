package panel

import (
	"strconv"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

func versionCard(state tray.State) Card {
	version := Printable(state.Version)
	if version == "" {
		return nil
	}
	installed := Block{Kind: KindRow, Text: "Version " + version}
	if !state.Update.Offered {
		return Card{installed}
	}
	button := updateButton(state)
	installed.Detail, installed.Buttons = updateStatus(state), []Button{button}
	content := Card{installed}
	if text := Printable(state.Update.Problem); text != "" {
		content = append(content, Block{Kind: KindProblem, Text: text})
	}
	title, detail := "Automatic updates", "Checks opendesk.rip and installs GitHub downloads when idle."
	if state.Update.ConfirmInstall {
		title, detail = "Automatic update checks", "Checks opendesk.rip. You choose when to install."
		if state.Update.Stage == tray.UpdateAvailable {
			content = append(content, Block{Kind: KindNote, Text: "Install while at this Mac. You may need to sign in again and grant Screen Recording and Accessibility."})
		}
	}
	return append(content, Block{
		Kind: KindSwitch, Text: title,
		Detail:  detail,
		On:      state.Update.Automatic,
		Buttons: []Button{{Command: CommandSetAutomaticUpdates, Payload: strconv.FormatBool(!state.Update.Automatic)}},
	})
}

func updateButton(state tray.State) Button {
	connected := state.Status == tray.StatusConnected
	check := Button{Title: "Check for Updates", Command: CommandCheckForUpdates, Style: StylePlain}
	install := Button{Title: "Install Update", Command: CommandInstallUpdate, Style: StylePlain, Disabled: connected}
	switch state.Update.Stage {
	case tray.UpdateChecking:
		check.Disabled = true
		return check
	case tray.UpdateAvailable, tray.UpdateWaiting:
		return install
	case tray.UpdateDownloading, tray.UpdateInstalling:
		install.Disabled = true
		return install
	default:
		return check
	}
}

func updateStatus(state tray.State) string {
	next, connected := Printable(state.Update.Version), state.Status == tray.StatusConnected
	switch state.Update.Stage {
	case tray.UpdateChecking:
		return "Checking for updates…"
	case tray.UpdateCurrent:
		return "Up to date."
	case tray.UpdateAvailable:
		if connected {
			return "Version " + next + " is available. You can install it when nobody is connected."
		}
		return "Version " + next + " is available. OpenDesk reopens after installing it."
	case tray.UpdateWaiting:
		if connected {
			return "Version " + next + " will be installed when nobody is connected."
		}
		return "Version " + next + " will be installed in a moment."
	case tray.UpdateDownloading:
		return "Downloading version " + next + "…"
	case tray.UpdateInstalling:
		return "Installing version " + next + ". OpenDesk will reopen."
	default:
		return ""
	}
}

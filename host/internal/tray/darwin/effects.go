//go:build darwin

package darwin

import "github.com/lucideproxy/opendesk/host/internal/tray/panel"

func systemEffects() panel.Effects {
	return panel.Effects{
		Words:   words,
		Copy:    func(text string) { copyText(generalPasteboard, text) },
		OpenURL: openURL,
		Confirm: confirmWithUser,
		AskSystem: accessRequests{
			screenRecording: systemPermission(screenRecordingService, requestScreenRecording).request,
			accessibility:   systemPermission(accessibilityService, requestAccessibility).request,
			openURL:         openURL,
		}.ask,
	}
}

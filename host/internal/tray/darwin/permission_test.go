//go:build darwin

package darwin

import (
	"slices"
	"testing"
)

func TestTheFirstRequestClearsWhatAnotherBuildWasAllowed(t *testing.T) {
	var events []string
	asked := &permission{
		service: screenRecordingService, bundle: "dev.dididesk.test",
		reset: func(service, bundle string) { events = append(events, "reset "+service+" "+bundle) },
		ask:   func() { events = append(events, "ask") },
	}
	asked.request()
	asked.request()
	if want := []string{"reset ScreenCapture dev.dididesk.test", "ask", "ask"}; !slices.Equal(events, want) {
		t.Errorf("events %q, want %q", events, want)
	}
}

func TestOutsideAnAppNoOtherAppsPermissionsAreCleared(t *testing.T) {
	asks := 0
	asked := systemPermission(accessibilityService, func() { asks++ })
	if asked.bundle != "" {
		t.Fatalf("the test binary claims to be the app %q", asked.bundle)
	}
	asked.reset = func(service, bundle string) { t.Errorf("reset %q for %q", service, bundle) }
	asked.request()
	if asks != 1 {
		t.Errorf("asked %d times", asks)
	}
}

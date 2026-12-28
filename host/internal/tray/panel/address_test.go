package panel

import "testing"

func TestAddressesAreShortened(t *testing.T) {
	for address, want := range map[string]string{
		"https://desk.example.com":     "desk.example.com/pair",
		"https://desk.example.com/":    "desk.example.com/pair",
		"http://localhost:8787":        "localhost:8787/pair",
		"https://example.com/opendesk": "example.com/opendesk/pair",
	} {
		if got := withoutScheme(dashboardPage(address, "pair")); got != want {
			t.Errorf("%s: %s", address, got)
		}
	}
	if got := hostName("https://desk.example.com:8443/x"); got != "desk.example.com" {
		t.Errorf("host %q", got)
	}
}

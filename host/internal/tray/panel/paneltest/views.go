package paneltest

import (
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

type Views struct {
	Home  panel.Page
	calls []string
}

func (v *Views) record(call string) { v.calls = append(v.calls, call) }

func (v *Views) Fill(home, _ panel.Page) { v.Home = home }

func (v *Views) ShowHome(takeFocus bool) {
	if takeFocus {
		v.record("show home")
		return
	}
	v.record("show home quietly")
}

func (v *Views) ShowSettings() { v.record("show settings") }

func (v *Views) Release() { v.record("release") }

func (v *Views) Expect(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(v.calls, want) {
		t.Errorf("window calls %q, want %q", v.calls, want)
	}
	v.calls = nil
}

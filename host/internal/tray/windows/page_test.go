//go:build windows

package windows

import (
	"runtime"
	"slices"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel/paneltest"
)

func newTestPage(t *testing.T, shared *appearance) *pageWindow {
	t.Helper()
	page, err := newPageWindow(shared, mainTitle, true, func(panel.Command, string) {})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestAPageLooksTheSameWhateverCameBefore(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	shared, err := newAppearance()
	if err != nil {
		t.Fatal(err)
	}
	defer shared.release()
	reused, samples := newTestPage(t, shared), paneltest.Samples()
	defer reused.destroy()
	back := slices.Clone(samples)
	slices.Reverse(back)
	for _, sample := range slices.Concat(samples, back) {
		fresh, content := newTestPage(t, shared), inSentenceCase(sample.Page(words))
		fresh.fill(content)
		reused.fill(content)
		if field := reused.field(); field != nil {
			setText(field.handle, textOf(fresh.field().handle))
		}
		if got, want := contentOf(reused.handle), contentOf(fresh.handle); !slices.Equal(got, want) {
			t.Errorf("%s has %q, want %q", sample.Name, got, want)
		}
		if !slices.Equal(pictureOf(t, reused.window).Pixels, pictureOf(t, fresh.window).Pixels) {
			t.Errorf("%s looks different", sample.Name)
		}
		fresh.destroy()
	}
}

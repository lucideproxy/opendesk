//go:build darwin

package darwin

import (
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

func receive[T any](t *testing.T, channel <-chan T) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("nothing arrived")
		panic("unreachable")
	}
}

func TestChoosingMenuItemsRunsTheirEffects(t *testing.T) {
	r := newRecorder()
	target := New()
	target.effects = r.effects()
	state := tray.State{Status: tray.StatusConnected, ViewerName: "Zoë’s “Mac” \xff"}
	target.Update(state)
	items := menu(state, access{})

	var shown []string
	onMain(func() {
		view := newMenuView(target.handle)
		defer view.release()
		view.render(items, icon{symbol: "display"})
		shown = titlesOf(view.root())
		for index := range items {
			chooseIn(view.root(), index)
		}
	})
	if len(shown) != len(items) || shown[0] != "Zoë’s “Mac” \uFFFD is connected" {
		t.Errorf("shown %q", shown)
	}
	r.expectAnyOrder(t, "disconnect", "quit", "show home", "show home", "show settings")
}

func TestRenderingReplacesTheMenu(t *testing.T) {
	target := New()
	var first, second []string
	onMain(func() {
		view := newMenuView(target.handle)
		defer view.release()
		view.render(menu(tray.State{Status: tray.StatusConnected}, allGranted), icon{symbol: "display"})
		first = titlesOf(view.root())
		view.render(menu(tray.State{Status: tray.StatusReady}, allGranted), icon{symbol: "display"})
		second = titlesOf(view.root())
	})
	if !slices.Contains(first, "Disconnect") || slices.Contains(second, "Disconnect") || len(second) >= len(first) {
		t.Errorf("first %q, second %q", first, second)
	}
}

func TestOpeningTheMenuReadsPermissionsAgain(t *testing.T) {
	target := New()
	granted := access{}
	target.access = func() access { return granted }
	target.guide = newGuide(&recordingWindows{})
	pretendRunning(t, target)
	var before, after []string
	onMain(func() {
		view := newMenuView(target.handle)
		defer view.release()
		target.surface = view
		view.open()
		before = titlesOf(view.root())
		granted = allGranted
		view.open()
		after = titlesOf(view.root())
	})
	if !slices.Contains(before, "Screen Recording is off…") || slices.Contains(after, "Screen Recording is off…") {
		t.Errorf("before %q, after %q", before, after)
	}
}

func TestReturnDoesNotConfirmADestructiveChange(t *testing.T) {
	var got string
	onMain(func() {
		got = describeConfirmation(confirmation{question: "Remove?", detail: "Gone.", action: "Remove Access"})
	})
	if want := "Remove?\nGone.\nRemove Access []\nCancel [escape]"; got != want {
		t.Errorf("confirmation %q, want %q", got, want)
	}
}

func TestEveryIconSymbolExists(t *testing.T) {
	target := New()
	onMain(func() {
		view := newMenuView(target.handle)
		defer view.release()
		for _, state := range []tray.State{
			{Status: tray.StatusUnpaired}, {Status: tray.StatusOffline}, {Status: tray.StatusReady},
			{Status: tray.StatusConnected}, {Problem: "x"}, {Notice: "x"},
		} {
			if image := iconFor(state, allGranted); !view.setIcon(image) {
				t.Errorf("no system symbol named %q", image.symbol)
			}
		}
	})
}

const bundledIconProbe = "DIDIDESK_TRAY_ICON_PROBE"

func printBundledIcons() {
	view := newMenuView(New().handle)
	defer view.release()
	for _, status := range []tray.Status{tray.StatusReady, tray.StatusConnected} {
		view.setIcon(iconFor(tray.State{Status: status}, access{screenRecording: true, accessibility: true}))
		width, scales := view.iconSize()
		fmt.Printf("%dpt@%d ", width, scales)
	}
	for _, state := range []tray.State{{Status: tray.StatusReady}, {Status: tray.StatusOffline}} {
		if name := homePage(state, allGranted, serverForm{}).Picture; hasPicture(name) {
			fmt.Printf("%s ", name)
		}
	}
}

func TestAnAppBundleHoldsTheBrandPictures(t *testing.T) {
	contents := filepath.Join(t.TempDir(), "Probe.app", "Contents")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	executables := filepath.Join(contents, "MacOS")
	if err := os.MkdirAll(executables, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(self, filepath.Join(executables, "probe")); err != nil {
		t.Fatal(err)
	}
	brand := os.DirFS(filepath.Join("..", "..", "..", "..", "brand"))
	if err := os.CopyFS(filepath.Join(contents, "Resources"), brand); err != nil {
		t.Fatal(err)
	}
	info := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>dev.dididesk.test.tray</string>
<key>CFBundleExecutable</key><string>probe</string></dict></plist>`
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(info), 0o600); err != nil {
		t.Fatal(err)
	}

	command := exec.CommandContext(t.Context(), "./probe")
	command.Dir = executables
	command.Env = append(os.Environ(), bundledIconProbe+"=1")
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(output); got != "16pt@2 24pt@2 desk deskAsleep " {
		t.Errorf("bundled pictures %q", got)
	}
}

func TestACopiedCodeIsMarkedConcealed(t *testing.T) {
	pasteboard := "dev.dididesk.test." + rand.Text()
	var got string
	onMain(func() {
		copyText(pasteboard, "ABCDE-FGHJK")
		got = takePasteboardText(pasteboard)
	})
	if got != "concealed:ABCDE-FGHJK" {
		t.Errorf("pasteboard holds %q", got)
	}
}

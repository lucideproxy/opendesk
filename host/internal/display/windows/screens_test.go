//go:build windows

package windows

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/display"
	"github.com/lucideproxy/opendesk/host/internal/display/matching"
)

const liveVariable = "OPENDESK_LIVE_DISPLAY"

func sharedScreen(t *testing.T) (matching.Screen, matching.Mode) {
	t.Helper()
	if err := UsePhysicalPixels(); err != nil {
		t.Fatal(err)
	}
	screen, scale, err := Screens{}.Shared()
	if errors.Is(err, matching.ErrAway) {
		t.Skip("the tests don't run where the display is")
	}
	if err != nil {
		t.Fatal(err)
	}
	mode, err := Screens{}.Current(screen)
	if err != nil {
		t.Fatal(err)
	}
	if scale < 1 {
		t.Fatalf("scale %v", scale)
	}
	return screen, mode
}

func TestDisplayStructsAreLaidOutLikeInWindows(t *testing.T) {
	var mode deviceMode
	for name, sizes := range map[string][2]uintptr{
		"DEVMODEW":                    {unsafe.Sizeof(mode), 220},
		"DEVMODEW.dmFields":           {unsafe.Offsetof(mode.fields), 72},
		"DEVMODEW.dmPosition":         {unsafe.Offsetof(mode.x), 76},
		"DEVMODEW.dmFormName":         {unsafe.Offsetof(mode.formName), 102},
		"DEVMODEW.dmBitsPerPel":       {unsafe.Offsetof(mode.depth), 168},
		"DEVMODEW.dmPelsWidth":        {unsafe.Offsetof(mode.width), 172},
		"DEVMODEW.dmDisplayFrequency": {unsafe.Offsetof(mode.hertz), 184},
		"DISPLAY_DEVICEW":             {unsafe.Sizeof(displayDevice{}), 840},
		"DISPLAY_DEVICEW.StateFlags":  {unsafe.Offsetof(displayDevice{}.flags), 324},
	} {
		if sizes[0] != sizes[1] {
			t.Errorf("%s is %d, want %d", name, sizes[0], sizes[1])
		}
	}
}

func TestTheCurrentModeIsWhatTheMainDisplayShows(t *testing.T) {
	screen, mode := sharedScreen(t)
	shown, err := Primary()
	if err != nil {
		t.Fatal(err)
	}
	if mode.Width != shown.Width || mode.Height != shown.Height || mode.Depth == 0 {
		t.Fatalf("read %+v, the display shows %+v", mode, shown)
	}
	modes, err := Screens{}.Modes(screen)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(modes, mode.LooksLike) {
		t.Errorf("%v isn't among %d modes", mode, len(modes))
	}
	if err := (Screens{}).Check(screen, mode); err != nil {
		t.Errorf("Windows refuses the mode it already shows: %v", err)
	}
}

func TestAnotherMonitorOnTheSameConnectorIsLeftAlone(t *testing.T) {
	screen, _ := sharedScreen(t)
	screen.Monitor += "x"
	if mode, err := (Screens{}).Current(screen); !errors.Is(err, matching.ErrAway) {
		t.Fatalf("read %v, %v", mode, err)
	}
}

func TestImpossibleModesAreRefusedWithoutShowingThem(t *testing.T) {
	screen, mode := sharedScreen(t)
	impossible := mode
	impossible.Width, impossible.Height = 1237, 701
	if err := (Screens{}).Check(screen, impossible); err == nil {
		t.Skip("this display takes any size")
	}
	if now, err := (Screens{}).Current(screen); err != nil || !now.LooksLike(mode) {
		t.Fatalf("shows %v, %v", now, err)
	}
}

func TestLiveMatching(t *testing.T) {
	if os.Getenv(liveVariable) == "" {
		t.Skipf("set %s=1 to change the resolution of the main display for a few seconds", liveVariable)
	}
	screen, before := sharedScreen(t)
	matcher := matching.New(Screens{}, filepath.Join(t.TempDir(), "display.json"), slog.Default())
	opened, err := matcher.Open(display.Size{Width: 1024, Height: 768})
	if err != nil {
		t.Fatal(err)
	}
	during, readErr := Screens{}.Current(screen)
	if err := opened.Close(); err != nil {
		t.Fatal(err)
	}
	if readErr != nil {
		t.Fatal(readErr)
	}
	t.Logf("showed %v", during)
	if after, err := (Screens{}).Current(screen); err != nil || !after.LooksLike(before) {
		t.Fatalf("shows %v, %v afterwards, want %v", after, err, before)
	}
}

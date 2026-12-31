//go:build windows

package windows

import (
	"errors"
	"log/slog"
	"math"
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
	if os.Getenv(liveVariable) != "1" {
		t.Skipf("set %s=1 to change the main display's resolution and scale for a few seconds", liveVariable)
	}
	screen, before := sharedScreen(t)
	scale, _, scaleErr := Screens{}.ScalePercent(screen)
	matcher := matching.New(Screens{}, filepath.Join(t.TempDir(), "display.json"), slog.Default())
	size := alternateSize(t, screen, before)
	opened, err := matcher.Open(size)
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
	expected := before
	expected.Width, expected.Height = during.Width, during.Height
	if during.LooksLike(before) || !during.Matches(expected) {
		t.Errorf("switched from %v to %v, expected a different resolution at the original refresh rate", before, during)
	}
	if after, err := (Screens{}).Current(screen); err != nil || !after.Matches(before) {
		t.Fatalf("shows %v, %v afterwards, want %v", after, err, before)
	}
	if scaleErr == nil {
		if after, _, err := (Screens{}).ScalePercent(screen); err != nil || after != scale {
			t.Errorf("scale afterwards is %d%%, %v, want %d%%", after, err, scale)
		}
	}
}

type fixedResolution struct {
	Screens
	fixed bool
}

func (s *fixedResolution) Modes(screen matching.Screen) ([]matching.Mode, error) {
	if s.fixed {
		return nil, nil
	}
	return s.Screens.Modes(screen)
}

func TestLiveScaling(t *testing.T) {
	if os.Getenv(liveVariable) != "1" {
		t.Skipf("set %s=1 to change the main display's scale for a few seconds", liveVariable)
	}
	screen, mode := sharedScreen(t)
	t.Run("scale only", func(t *testing.T) {
		checkLiveScale(t, screen, mode, display.Size{})
	})
	t.Run("scale then change resolution", func(t *testing.T) {
		checkLiveScale(t, screen, mode, alternateSize(t, screen, mode))
	})
}

func checkLiveScale(t *testing.T, screen matching.Screen, mode matching.Mode, resize display.Size) {
	t.Helper()
	system := &fixedResolution{fixed: true}
	before, maximum, err := system.ScalePercent(screen)
	if err != nil || maximum < 125 {
		t.Skipf("no alternate scale available, maximum %d%%, %v", maximum, err)
	}
	want := 100
	if before == 100 {
		want = 125
	}
	view := display.Size{Width: mode.Width * 100 / want, Height: mode.Height * 100 / want}
	if min(view.Width, view.Height) < 800 || max(view.Width, view.Height) < 1024 {
		t.Skip("the display is too small for this check")
	}
	matcher := matching.New(system, filepath.Join(t.TempDir(), "display.json"), slog.Default())
	opened, err := matcher.Open(view)
	if err != nil {
		t.Fatal(err)
	}
	during, _, readErr := system.ScalePercent(screen)
	if resize != (display.Size{}) {
		system.fixed = false
		if err := opened.Resize(resize); err != nil {
			t.Errorf("resize after scaling: %v", err)
		}
		if now, err := system.Current(screen); err != nil || now.LooksLike(mode) {
			t.Errorf("expected a different resolution, got %v, %v", now, err)
		}
	}
	if err := opened.Close(); err != nil {
		t.Fatal(err)
	}
	if readErr != nil || during != want {
		t.Errorf("during the session got %d%%, %v, want %d%%", during, readErr, want)
	}
	if after, _, err := system.ScalePercent(screen); err != nil || after != before {
		t.Errorf("scale afterwards is %d%%, %v, want %d%%", after, err, before)
	}
	if after, err := system.Current(screen); err != nil || !after.Matches(mode) {
		t.Errorf("resolution afterwards is %v, %v, want %v", after, err, mode)
	}
}

func alternateSize(t *testing.T, screen matching.Screen, before matching.Mode) display.Size {
	t.Helper()
	system := Screens{}
	_, scale, err := system.Shared()
	if err != nil {
		t.Fatal(err)
	}
	modes, err := system.Modes(screen)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range modes {
		expected := before
		expected.Width, expected.Height = m.Width, m.Height
		if m.Width < 1024 || m.Height < 720 || !m.Matches(expected) || m.LooksLike(before) {
			continue
		}
		if math.Abs(math.Log(float64(before.Width)/float64(m.Width))) < 0.2 && math.Abs(math.Log(float64(before.Height)/float64(m.Height))) < 0.2 {
			continue
		}
		if system.Check(screen, m) == nil {
			return display.Size{Width: int(math.Round(float64(m.Width) / scale)), Height: int(math.Round(float64(m.Height) / scale))}
		}
	}
	t.Skip("no suitable alternative resolution at the original refresh rate")
	return display.Size{}
}

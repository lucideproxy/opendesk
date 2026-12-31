package windows

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestStandardCursorsMadeForALargerScaleAreFitted(t *testing.T) {
	for _, test := range []struct {
		side     int
		display  float64
		standard bool
		want     float64
	}{
		{48, 1, true, 1.5}, {64, 1, true, 2}, {64, 1.5, true, 2}, {128, 2, true, 4},
		{64, 2, true, 2}, {48, 1.75, true, 1.75}, {64, 3, true, 3}, {32, 1, true, 1},
		{40, 1, true, 1}, {80, 1, true, 1}, {256, 1, true, 1},
		{48, 1, false, 1}, {64, 1, false, 1}, {128, 2, false, 2},
	} {
		if got := fittingScale(test.side, test.display, func() bool { return test.standard }); got != test.want {
			t.Errorf("%d pixels at %v, standard %t: %v, want %v", test.side, test.display, test.standard, got, test.want)
		}
	}
}

func TestOnlyDefaultArtworkAtTheDefaultSizeLooksDefault(t *testing.T) {
	resize := standardCursor{setting: "SizeNS", file: "aero_ns.cur"}
	beam := standardCursor{setting: "IBeam"}
	for name, test := range map[string]struct {
		cursor standardCursor
		base   uint64
		path   string
		want   bool
	}{
		"default file":       {resize, 32, `C:\WINDOWS\cursors\aero_ns.cur`, true},
		"built in":           {resize, 32, "", true},
		"built-in beam":      {beam, 32, "", true},
		"larger pointer":     {resize, 64, `C:\Windows\Cursors\aero_ns.cur`, false},
		"extra large scheme": {resize, 32, `C:\Windows\Cursors\aero_ns_xl.cur`, false},
		"another folder":     {resize, 32, `D:\Cursors\aero_ns.cur`, false},
		"custom beam":        {beam, 32, `C:\Windows\Cursors\beam_rl.cur`, false},
		"folder as a beam":   {beam, 32, `C:\Windows\Cursors\`, false},
	} {
		if got := test.cursor.looksDefault(test.base, test.path, `C:\Windows`); got != test.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}

func TestCursorSettingsAreNotReadOnEveryFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var check cursorCheck
		reads := 0
		lookup := func(handle uintptr) bool { reads++; return handle == 1 && reads == 1 }
		for range 30 {
			if !check.check(1, lookup) {
				t.Fatal("missed the cached standard cursor")
			}
			time.Sleep(time.Second / 60)
		}
		time.Sleep(time.Second)
		if check.check(1, lookup) || check.check(2, lookup) || reads != 3 {
			t.Fatalf("expected a fresh check on expiry and a new handle, got %d reads", reads)
		}
	})
}

func TestResizeCursorScalesTheHotspotWithItsImage(t *testing.T) {
	for _, side := range []int{48, 64, 96} {
		square := pixels{width: side, height: side, bgra: make([]byte, side*side*4)}
		square.bgra[3] = 255
		img := cursorImage{mask: square, color: square, hotspotX: side / 2, hotspotY: side / 2}
		look := lookOf(t, img, fittingScale(img.side(), 1, func() bool { return true }))
		if look.Width != 32 || look.Height != 32 || look.Pixels.Width != side || look.Hotspot.X != 16 || look.Hotspot.Y != 16 {
			t.Fatalf("for a %d pixel resize cursor got %vx%v, hotspot %+v", side, look.Width, look.Height, look.Hotspot)
		}
	}
}

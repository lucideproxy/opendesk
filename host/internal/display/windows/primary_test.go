//go:build windows

package windows

import "testing"

func TestTheMainDisplayHasASizeAndAName(t *testing.T) {
	if err := UsePhysicalPixels(); err != nil {
		t.Fatal(err)
	}
	if err := UsePhysicalPixels(); err != nil {
		t.Fatalf("asking twice failed: %v", err)
	}
	shown, err := Primary()
	if err != nil {
		t.Fatal(err)
	}
	if shown.Width <= 0 || shown.Height <= 0 || shown.Scale < 1 || shown.Device == "" {
		t.Fatalf("got %+v", shown)
	}
	if shown.X != 0 || shown.Y != 0 {
		t.Fatalf("the main display starts at %d,%d", shown.X, shown.Y)
	}
}

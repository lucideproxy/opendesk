//go:build darwin

package darwin

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/display"
)

const (
	liveVariable  = "OPENDESK_LIVE_DISPLAY"
	probeVariable = "OPENDESK_DISPLAY_PROBE"
)

func TestMain(m *testing.M) {
	if id, err := strconv.ParseUint(os.Getenv(probeVariable), 10, 32); err == nil {
		shown := modeOf(uint32(id))
		fmt.Print(shown.points, " ", shown.pixels, " ", shown.hertz)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func modeSeenByOthers(t *testing.T, id uint32) (seen mode) {
	t.Helper()
	itself, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	probe := exec.CommandContext(t.Context(), "./darwin.test")
	probe.Dir = filepath.Dir(itself)
	probe.Env = append(os.Environ(), probeVariable+"="+strconv.FormatUint(uint64(id), 10))
	output, err := probe.Output()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Sscan(string(output), &seen.points, &seen.pixels, &seen.hertz); err != nil {
		t.Fatalf("probe printed %q: %v", output, err)
	}
	return seen
}

func expectVirtual(t *testing.T, shared *Shared, size display.Size, main Display) {
	t.Helper()
	shown := current(t, shared)
	if !shown.IsVirtual || shown.ID == main.ID || shown.Scale != 2 ||
		shown.Width != float64(size.Width) || shown.Height != float64(size.Height) {
		t.Fatalf("shares %+v, want %v", shown, size)
	}
	if seen := modeSeenByOthers(t, shown.ID); seen != (mode{points: size.Width, pixels: 2 * size.Width, hertz: 120}) {
		t.Fatalf("other apps see %+v, want %v at 2x and 120 Hz", seen, size)
	}
	if area := boundsOf(main.ID); macScreens().main() != main.ID || area.width != main.Width || area.height != main.Height {
		t.Fatalf("the main display became %+v", area)
	}
}

func TestLiveVirtualMonitor(t *testing.T) {
	if os.Getenv(liveVariable) == "" {
		t.Skipf("set %s=1 to add a real virtual display for a few seconds", liveVariable)
	}
	shared := NewShared()
	main := current(t, shared)
	for _, sizes := range [][]display.Size{
		{display.DefaultSize, {Width: 800, Height: 1732}, {Width: 1732, Height: 800}},
		{{Width: 2560, Height: 1440}, {Width: 2560, Height: 2560}},
	} {
		opened, err := shared.OpenMonitor(sizes[0])
		if err != nil {
			t.Fatal(err)
		}
		remove := sync.OnceValue(opened.Close)
		t.Cleanup(func() {
			if err := remove(); err != nil {
				t.Error(err)
			}
		})
		expectVirtual(t, shared, sizes[0], main)
		time.Sleep(300 * time.Millisecond)
		expectVirtual(t, shared, sizes[0], main)
		for _, size := range sizes[1:] {
			if err := opened.Resize(size); err != nil {
				t.Fatal(err)
			}
			expectVirtual(t, shared, size, main)
		}
		id := current(t, shared).ID
		if err := remove(); err != nil {
			t.Fatal(err)
		}
		after := current(t, shared)
		if after.Revision = main.Revision; after != main || !boundsOf(id).isEmpty() {
			t.Fatalf("shares %+v afterwards, want %+v", after, main)
		}
	}
}

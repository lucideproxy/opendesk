package platform_test

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/jezek/xgb/xproto"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/platform"
)

func TestXvfbScreen(t *testing.T) {
	display := privateDesktop(t)
	root := xproto.Drawable(display.Root)
	gc, err := xproto.NewGcontextId(display.Conn)
	if err != nil {
		t.Fatal(err)
	}
	if err := xproto.CreateGCChecked(display.Conn, gc, root, xproto.GcForeground, []uint32{0xffffff}).Check(); err != nil {
		t.Fatal(err)
	}
	draw := func(box xproto.Rectangle) {
		t.Helper()
		if err := xproto.PolyFillRectangleChecked(display.Conn, root, gc, []xproto.Rectangle{box}).Check(); err != nil {
			t.Fatal(err)
		}
	}
	draw(xproto.Rectangle{Width: 200, Height: 200})
	source, err := platform.New().ScreenSource()
	if err != nil {
		t.Fatal(err)
	}
	cfg := media.Config{MaxSize: media.Size{Width: 800, Height: 600}, FPS: 30, BitrateKbps: 3000, HideCursor: true}
	recorded := mediatest.Start(t, source, cfg)
	defer mediatest.MustClose(t, source)
	recorded.WaitForCount(t, 1)
	first := recorded.Since(0)[0]
	if first.Size != cfg.MaxSize {
		t.Fatalf("wrong screen size: %v", first.Size)
	}
	pixels := decode(t, first)
	if pixels[50*800+50] < 220 || pixels[50*800+700] > 32 {
		t.Fatal("the picture does not show the test desktop")
	}
	if cursorVisible(pixels) {
		t.Fatal("the pointer was not hidden")
	}
	draw(xproto.Rectangle{X: 600, Width: 200, Height: 200})
	resized := media.Size{Width: 400, Height: 300}
	source.SetMaxSize(resized, true)
	changed := waitForSize(t, source, recorded, resized)
	if decode(t, changed)[25*400+350] < 220 {
		t.Fatal("the resized screen missed a change on the desktop")
	}
	mediatest.MustClose(t, source)
	mediatest.AssertNoFailure(t, source)

	cfg.HideCursor = false
	again := mediatest.Start(t, source, cfg)
	again.WaitForCount(t, 1)
	if !cursorVisible(decode(t, again.Since(0)[0])) {
		t.Fatal("the pointer was missing from the fallback video")
	}
}

func waitForSize(t *testing.T, source media.Source, recorded *mediatest.Recorder, size media.Size) media.Frame {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		for _, frame := range recorded.Since(0) {
			if frame.Size == size {
				return frame
			}
		}
		select {
		case err := <-source.Failed():
			t.Fatal(err)
		case <-deadline:
			t.Fatal("timed out resizing the stream")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func cursorVisible(pixels []byte) bool {
	for y := 280; y < 320; y++ {
		for _, level := range pixels[y*800+380 : y*800+420] {
			if level > 100 {
				return true
			}
		}
	}
	return false
}

func decode(t *testing.T, frame media.Frame) []byte {
	t.Helper()
	if mediatest.AssertKeyframe(t, frame).Size != frame.Size {
		t.Fatal("size in H.264 data differs from display announcement")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-loglevel", "error", "-f", "h264", "-i", "pipe:0", "-frames:v", "1", "-pix_fmt", "gray", "-f", "rawvideo", "pipe:1")
	cmd.Stdin = bytes.NewReader(frame.Data)
	raw, err := cmd.Output()
	if err != nil || len(raw) != frame.Size.Width*frame.Size.Height {
		t.Fatalf("decode returned %d bytes: %v", len(raw), err)
	}
	return raw
}

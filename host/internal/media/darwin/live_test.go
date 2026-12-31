//go:build darwin && screencapture

package darwin

import (
	"testing"
	"time"

	displaydarwin "github.com/lucideproxy/opendesk/host/internal/display/darwin"
	"github.com/lucideproxy/opendesk/host/internal/media/darwin/decoder"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

func TestLiveScreenCapture(t *testing.T) {
	mediatest.RequireLiveScreen(t)
	if !screenCapturePermitted() {
		t.Fatal("grant Screen Recording to this terminal before running the live test")
	}
	source := NewScreenSource(displaydarwin.NewShared())
	recorded := mediatest.Start(t, source, hd)
	recorded.WaitForCount(t, 1)
	source.RequestKeyframe()
	recorded.WaitForCount(t, 2)
	time.Sleep(time.Second)
	mediatest.MustClose(t, source)
	mediatest.AssertNoFailure(t, source)
	decoding := decoder.New()
	defer decoding.Close()
	for _, frame := range recorded.Since(0) {
		picture, err := decoding.Decode(frame.Data)
		if err != nil {
			t.Fatal(err)
		}
		if picture.Width != frame.Size.Width || picture.Height != frame.Size.Height {
			t.Fatalf("decoded %dx%d, want %v", picture.Width, picture.Height, frame.Size)
		}
	}
}

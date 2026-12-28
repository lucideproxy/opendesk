//go:build windows

package windows

import (
	"testing"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

func runsUnderWine() bool {
	return windows.NewLazySystemDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil
}

func requireEncoder(t *testing.T, config media.Config) {
	t.Helper()
	leave, err := mediaFoundation{}.EnterThread()
	if err != nil {
		t.Fatal(err)
	}
	defer leave()
	codecs, err := mediaFoundation{}.Codecs(nil)
	if err != nil {
		t.Fatal(err)
	}
	settings := pipeline.EncoderSettings{
		Size: hd.MaxSize, FPS: config.FPS, Kbps: config.BitrateKbps, Profile: config.Profile,
	}
	failures := map[string]error{}
	for _, codec := range codecs {
		defer codec.Release()
		session, err := codec.Open(settings)
		if err == nil {
			defer session.Close()
			_, err = session.Encode(surface.Blank(hd.MaxSize))
		}
		if err == nil {
			return
		}
		failures[codec.Name()] = err
	}
	if runsUnderWine() {
		t.Skipf("this copy of Wine cannot encode H.264: %v", failures)
	}
	t.Fatalf("no video encoder works: %v", failures)
}

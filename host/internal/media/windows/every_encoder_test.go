//go:build windows

package windows

import (
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

func TestEveryEncoderOfThisComputerAnswersEachPicture(t *testing.T) {
	if runsUnderWine() {
		t.Skip("Wine has encoders of its own")
	}
	leave, err := mediaFoundation{}.EnterThread()
	if err != nil {
		t.Fatal(err)
	}
	defer leave()
	codecs, err := mediaFoundation{}.Codecs(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, codec := range codecs {
		t.Run(codec.Name(), func(t *testing.T) {
			defer codec.Release()
			session, err := codec.Open(fullHD)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			mediatest.AssertKeyframe(t, mustEncode(t, session, surface.Blank(fullHD.Size)))
			began := time.Now()
			const pictures = 60
			for index := range pictures {
				if len(mustEncode(t, session, surface.Blank(fullHD.Size)).Data) == 0 {
					t.Fatalf("picture %d got no answer", index)
				}
			}
			t.Logf("%v for each picture", time.Since(began)/pictures)
		})
	}
}

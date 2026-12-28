package pipeline

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

const encodingTime = 6 * time.Millisecond

type modelEncoder struct {
	bytes func(shown *fakeSurface, repeats int) int

	mutex    sync.Mutex
	encoded  []modelEncode
	repeated int
}

type modelEncode struct {
	picture *fakeSurface
	started time.Time
}

func (m *modelEncoder) history() []modelEncode {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return slices.Clone(m.encoded)
}

func (m *modelEncoder) count() int { return len(m.history()) }

func (m *modelEncoder) remember(shown *fakeSurface) int {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if len(m.encoded) > 0 && m.encoded[len(m.encoded)-1].picture == shown {
		m.repeated++
	} else {
		m.repeated = 0
	}
	m.encoded = append(m.encoded, modelEncode{picture: shown, started: time.Now()})
	return m.repeated
}

func (m *modelEncoder) Encode(shown *fakeSurface, forced bool) (AccessUnit, error) {
	repeats := m.remember(shown)
	time.Sleep(encodingTime)
	return AccessUnit{Data: make([]byte, m.bytes(shown, repeats)), Keyframe: forced}, nil
}

func (m *modelEncoder) SetRate(int, int) error { return nil }

func (m *modelEncoder) Close() {}

func startModel(
	t *testing.T, bytes func(shown *fakeSurface, repeats int) int,
) (*fakeScreen, media.Source, *modelEncoder) {
	t.Helper()
	screen, model := newFakeScreen(), &modelEncoder{bytes: bytes}
	started := NewSource(screen.open, func(EncoderSettings) (Encoder[*fakeSurface], error) { return model, nil })
	mediatest.Start(t, started, hd)
	return screen, started, model
}

func neverConverging(*fakeSurface, int) int { return 20_000 }

func TestStillScreenIsRefinedForABoundedTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen, source, model := startModel(t, neverConverging)
		defer mediatest.MustClose(t, source)
		screen.show()
		time.Sleep(4 * time.Second)
		refined := model.count()
		if refined < 30 {
			t.Fatalf("a changed picture was encoded only %d times", refined)
		}
		time.Sleep(time.Minute)
		if model.count() != refined {
			t.Fatal("a still screen keeps the encoder busy")
		}
	})
}

func TestRefiningStopsOnceThePictureHasSettled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const refining = 10
		screen, source, model := startModel(t, func(_ *fakeSurface, repeats int) int {
			if repeats < refining {
				return 5_000
			}
			return 100
		})
		defer mediatest.MustClose(t, source)
		screen.show()
		time.Sleep(10 * time.Second)
		settling := int(settledFor/FrameInterval(hd.FPS)) + 2
		if got := model.count(); got < refining || got > refining+settling {
			t.Fatalf("encoded %d times for a picture that settles after %d", got, refining)
		}
	})
}

func TestSkippedRepeatsWhileRepayingAKeyframeAreNotTakenAsSettled(t *testing.T) {
	now, speed := time.Now(), rate{kbps: 6000, fps: 60}
	var refining refinement
	refining.changed(500_000, speed, now)
	for range 36 {
		now = now.Add(FrameInterval(60))
		refining.repeated(85, speed, now)
	}
	if !refining.wanted(now) {
		t.Fatal("gave up while the encoder was still paying for the keyframe")
	}
	for range 60 {
		now = now.Add(FrameInterval(60))
		refining.repeated(85, speed, now)
	}
	if refining.wanted(now) {
		t.Fatal("kept refining a settled picture")
	}
}

func TestBlinkingCaretKeepsTheEncoderMostlyIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pictures := 0
		var latest *fakeSurface
		screen, source, model := startModel(t, func(shown *fakeSurface, _ int) int {
			if shown != latest {
				latest = shown
				pictures++
			}
			if pictures == 1 {
				return 20_000
			}
			return 300
		})
		defer mediatest.MustClose(t, source)
		blink := func(times int) {
			for range times {
				screen.show()
				time.Sleep(500 * time.Millisecond)
			}
		}
		blink(10)
		before := model.count()
		blink(20)
		if perBlink := (model.count() - before) / 20; perBlink > 1+touchUpIntervals {
			t.Fatalf("each blink costs %d encodes", perBlink)
		}
	})
}

func TestRefiningYieldsToNewPictures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen, source, model := startModel(t, neverConverging)
		defer mediatest.MustClose(t, source)
		screen.show()
		for offset := range 60 {
			time.Sleep(200*time.Millisecond + time.Duration(offset)*time.Millisecond)
			shownAt := time.Now()
			screen.show()
			time.Sleep(2 * encodingTime)
			encoded := model.history()
			first := len(encoded) - 1
			for first > 0 && encoded[first-1].picture == encoded[first].picture {
				first--
			}
			if waited := encoded[first].started.Sub(shownAt); waited < 0 || waited > encodingTime {
				t.Fatalf("a new picture waited %v", waited)
			}
		}
	})
}

func TestRefiningStaysOutOfTheWayOfVideo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen, source, model := startModel(t, neverConverging)
		defer mediatest.MustClose(t, source)
		const shown = 90
		for range shown {
			screen.show()
			time.Sleep(time.Second / 15)
		}
		if model.count() != shown {
			t.Fatalf("%d pictures were encoded %d times", shown, model.count())
		}
	})
}

package encoding

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

func TestTheFirstCodecThatWorksIsUsed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bench := newBench()
		refusing, working, spare := bench.add("refusing"), bench.add("working"), bench.add("spare")
		refusing.refuses = func(pipeline.EncoderSettings) bool { return true }
		encoder := bench.encoder(t)
		for picture := range 3 {
			if unit := mustShow(t, encoder, shown(), false); unit.Keyframe != (picture == 0) {
				t.Fatalf("picture %d has keyframe %v", picture, unit.Keyframe)
			}
		}
		encoder.Close()
		if len(working.chips) != 1 || working.latest().pictures != 3 || len(spare.chips) != 0 {
			t.Fatalf("got %d and %d sessions", len(working.chips), len(spare.chips))
		}
		if bench.ceiling.Area() != pipeline.LargestArea {
			t.Fatal("a working encoder lowered the picture size")
		}
		bench.assertTidy(t)
	})
}

func TestCodecsThatHoldPicturesBackAreReplacedForGood(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bench := newBench()
		lazy, working := bench.add("lazy"), bench.add("working")
		lazy.prepare = func(c *chip) { c.heldBack = 1 }
		first := bench.encoder(t)
		if _, err := first.Encode(shown(), false); !errors.Is(err, errHeldBack) {
			t.Fatalf("got %v", err)
		}
		first.Close()
		for range 2 {
			next := bench.encoder(t)
			mustShow(t, next, shown(), false)
			next.Close()
		}
		if len(lazy.chips) != 1 || len(working.chips) != 2 {
			t.Fatalf("got %d and %d sessions", len(lazy.chips), len(working.chips))
		}
		time.Sleep(forgivenAfter)
		lazy.prepare = nil
		later := bench.encoder(t)
		mustShow(t, later, shown(), false)
		later.Close()
		if len(lazy.chips) != 2 {
			t.Fatal("the codec never got a second chance")
		}
		bench.assertTidy(t)
	})
}

func TestStreamsMustBeginWithAKeyframe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bench := newBench()
		bench.add("odd").prepare = func(c *chip) { c.keyframe = false }
		encoder := bench.encoder(t)
		if _, err := encoder.Encode(shown(), false); !errors.Is(err, errNoAnchor) {
			t.Fatalf("got %v", err)
		}
		encoder.Close()
		if bench.history.trusts("odd") {
			t.Fatal("the codec is still trusted")
		}
		bench.assertTidy(t)
	})
}

func TestEveryCodecGetsAnotherChanceWhenNoneIsLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bench := newBench()
		only := bench.add("only")
		only.prepare = func(c *chip) { c.heldBack = 1 }
		for _, wanted := range []error{errHeldBack, ErrNoEncoder} {
			encoder := bench.encoder(t)
			if _, err := encoder.Encode(shown(), false); !errors.Is(err, wanted) {
				t.Fatalf("got %v, want %v", err, wanted)
			}
			encoder.Close()
		}
		only.prepare = nil
		encoder := bench.encoder(t)
		mustShow(t, encoder, shown(), false)
		encoder.Close()
		if bench.ceiling.Area() != pipeline.LargestArea {
			t.Fatal("the picture shrank although its size was fine")
		}
		bench.assertTidy(t)
	})
}

func TestAWorkingCodecMayStumbleAFewTimes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bench := newBench()
		shaky, spare := bench.add("shaky"), bench.add("spare")
		shaky.prepare = func(c *chip) { c.failsAt = 2 }
		for range mostStrikes {
			encoder := bench.encoder(t)
			mustShow(t, encoder, shown(), false)
			if _, err := encoder.Encode(shown(), false); !errors.Is(err, errChip) {
				t.Fatalf("got %v", err)
			}
			encoder.Close()
		}
		if len(shaky.chips) != mostStrikes || len(spare.chips) != 0 {
			t.Fatalf("got %d and %d sessions", len(shaky.chips), len(spare.chips))
		}
		encoder := bench.encoder(t)
		mustShow(t, encoder, shown(), false)
		encoder.Close()
		if len(spare.chips) != 1 {
			t.Fatal("the shaky codec was not replaced")
		}
		bench.assertTidy(t)
	})
}

func TestRareStumblesAreForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		history := NewHistory()
		for range 3 * mostStrikes {
			history.strike("codec", 1)
			time.Sleep(strikesFadeAfter)
		}
		if !history.trusts("codec") {
			t.Fatal("stumbles a minute apart added up")
		}
	})
}

func TestAnEncoderThatNeverReturnsDoesNotBlockTheStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bench := newBench()
		stuck, working := bench.add("stuck"), bench.add("working")
		release := make(chan struct{})
		hang := true
		stuck.prepare = func(*chip) {
			if hang {
				hang = false
				<-release
			}
		}
		encoder := bench.encoder(t)
		started := time.Now()
		if _, err := encoder.Encode(shown(), false); !errors.Is(err, errStuck) {
			t.Fatalf("got %v", err)
		}
		encoder.Close()
		if took := time.Since(started); took > longestCall+time.Second {
			t.Fatalf("blocked for %v", took)
		}
		next := bench.encoder(t)
		mustShow(t, next, shown(), false)
		next.Close()
		if len(working.chips) != 1 {
			t.Fatal("the stuck codec was tried again")
		}
		close(release)
		bench.assertTidy(t)
	})
}

func TestTheCodecIsNotBlamedForTheGraphicsAdapter(t *testing.T) {
	cases := map[string]struct {
		hardware *fakeHardware
		prepare  func(*chip)
	}{
		"lost adapter":       {&fakeHardware{lost: true}, func(c *chip) { c.heldBack = 1 }},
		"unreadable picture": {&fakeHardware{broken: errors.New("no memory")}, func(c *chip) { c.reads = true }},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				bench := newBench()
				bench.add("codec").prepare = test.prepare
				encoder := bench.encoder(t)
				_, err := encoder.Encode(surface.OnDevice(full, test.hardware, func() {}), false)
				if err == nil {
					t.Fatal("a broken picture was encoded")
				}
				if errors.Is(err, pipeline.ErrPictureLost) != test.hardware.lost {
					t.Errorf("reported as %v", err)
				}
				encoder.Close()
				if !bench.history.trusts("codec") {
					t.Fatal("the codec was blamed")
				}
				bench.assertTidy(t)
			})
		})
	}
}

func TestANewStreamStartsWhen(t *testing.T) {
	cases := map[string]struct {
		prepare func(*chip)
		act     func(*testing.T, *encoder) *surface.Surface
	}{
		"the graphics adapter changes": {act: func(*testing.T, *encoder) *surface.Surface { return onDevice("another") }},
		"the frame rate changes": {act: func(t *testing.T, e *encoder) *surface.Surface {
			mustSetRate(t, e, 6000, 30)
			return onDevice("gpu")
		}},
		"the encoder cannot insert a keyframe": {
			prepare: func(c *chip) { c.forceFail = errRefused },
			act:     func(*testing.T, *encoder) *surface.Surface { return onDevice("gpu") },
		},
		"the encoder cannot follow the bitrate": {
			prepare: func(c *chip) { c.rateFail = errRefused },
			act: func(t *testing.T, e *encoder) *surface.Surface {
				mustSetRate(t, e, 3000, 60)
				return onDevice("gpu")
			},
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				bench := newBench()
				codec := bench.add("codec")
				codec.prepare = test.prepare
				encoder := bench.encoder(t)
				mustShow(t, encoder, onDevice("gpu"), false)
				mustShow(t, encoder, onDevice("gpu"), false)
				if unit := mustShow(t, encoder, test.act(t, encoder), true); !unit.Keyframe {
					t.Fatal("the new stream does not start with a keyframe")
				}
				if len(codec.chips) != 2 {
					t.Fatalf("got %d sessions, want 2", len(codec.chips))
				}
				latest := codec.settings[1]
				if latest.FPS != encoder.settings.FPS || latest.Kbps != encoder.settings.Kbps {
					t.Fatalf("the new stream uses %+v, want %+v", latest, encoder.settings)
				}
				encoder.Close()
				bench.assertTidy(t)
			})
		})
	}
}

func mustSetRate(t *testing.T, encoder *encoder, kbps, fps int) {
	t.Helper()
	if err := encoder.SetRate(kbps, fps); err != nil {
		t.Fatal(err)
	}
}

func TestTheStreamContinuesWhen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bench := newBench()
		codec := bench.add("codec")
		encoder := bench.encoder(t)
		mustShow(t, encoder, onDevice("gpu"), false)
		if unit := mustShow(t, encoder, onDevice("gpu"), true); !unit.Keyframe {
			t.Fatal("no keyframe on request")
		}
		mustSetRate(t, encoder, 2000, 60)
		mustSetRate(t, encoder, 9000, 60)
		mustShow(t, encoder, onDevice("gpu"), false)
		codec.latest().rateFail = errRefused
		mustSetRate(t, encoder, 9500, 60)
		mustShow(t, encoder, onDevice("gpu"), false)
		if got := codec.latest().bitrates; !slices.Equal(got, []int{2000, 9000, 9500}) || len(codec.chips) != 1 {
			t.Fatalf("got bitrates %v in %d sessions", got, len(codec.chips))
		}
		encoder.Close()
		bench.assertTidy(t)
	})
}

func TestIgnoredKeyframeRequestsStartANewStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bench := newBench()
		codec := bench.add("codec")
		encoder := bench.encoder(t)
		mustShow(t, encoder, shown(), false)
		requests := 0
		for range 10 {
			codec.latest().keyframe = false
			deaf := &deafSession{Session: encoder.active.Session}
			encoder.active.Session = deaf
			requests++
			if mustShow(t, encoder, shown(), true).Keyframe {
				break
			}
			encoder.active.Session = deaf.Session
		}
		if requests != mostIgnoredKeyframes+1 || len(codec.chips) != 2 {
			t.Fatalf("got a keyframe after %d requests in %d sessions", requests, len(codec.chips))
		}
		encoder.Close()
	})
}

type deafSession struct{ Session }

func (d *deafSession) ForceKeyframe() error { return nil }

func TestPicturesShrinkWhenNoCodecTakesTheirSize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bench := newBench()
		codec := bench.add("codec")
		codec.refuses = func(s pipeline.EncoderSettings) bool { return s.Size.Width*s.Size.Height > 1_100_000 }
		encoder := bench.encoder(t)
		if _, err := encoder.Encode(shown(), false); !errors.Is(err, ErrNoEncoder) || !errors.Is(err, errRefused) {
			t.Fatalf("got %v", err)
		}
		encoder.Close()
		if got := bench.ceiling.Area(); got != full.Width*full.Height/2 {
			t.Fatalf("pictures may have %d pixels", got)
		}
		settings := usualSettings()
		settings.Size = pipeline.Fit(full, media.Size{}, bench.ceiling.Area())
		smaller, err := bench.create(settings)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := smaller.Encode(shown(), false); err != nil {
			t.Fatal(err)
		}
		smaller.Close()
		if got := names(codec.settings); len(got) != 1 || got[0] != settings.Size {
			t.Fatalf("encoded %v", got)
		}
		bench.assertTidy(t)
	})
}

func TestStartingFailsWithoutAnyCodec(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bench := newBench()
		if _, err := bench.create(usualSettings()); !errors.Is(err, ErrNoEncoder) {
			t.Fatalf("got %v", err)
		}
		bench.assertTidy(t)
		bench.refusal = errChip
		if _, err := bench.create(usualSettings()); !errors.Is(err, errChip) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestTheBitrateFitsThePicture(t *testing.T) {
	tiny := pipeline.EncoderSettings{Size: media.Size{Width: 160, Height: 100}, FPS: 60, Kbps: 50000}
	if got := affordable(tiny).Kbps; got != 160*100*60*3/1000 {
		t.Fatalf("got %d kbps", got)
	}
	if got := affordable(usualSettings()); got != usualSettings() {
		t.Fatalf("ordinary settings became %+v", got)
	}
}

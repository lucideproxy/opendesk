package encoding

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

func TestEveryPictureReturnsItsOwnAccessUnit(t *testing.T) {
	kinds := map[string]func(*chip) Session{
		"asynchronous": func(c *chip) Session { return c.begin(3).hardware() },
		"synchronous":  func(c *chip) Session { return NewSession(c, usualSettings()) },
	}
	for name, start := range kinds {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				chip := newChip()
				session := start(chip)
				for picture := 1; picture <= 10; picture++ {
					unit := mustEncode(t, session)
					if unit.Keyframe != (picture == 1) {
						t.Fatalf("picture %d has keyframe %v", picture, unit.Keyframe)
					}
					if chip.pictures != picture || len(chip.outputs) != 0 {
						t.Fatalf("after %d calls the encoder saw %d pictures and keeps %d", picture, chip.pictures, len(chip.outputs))
					}
				}
			})
		})
	}
}

func TestKeyframesAlwaysCarryTheStreamDescription(t *testing.T) {
	cases := map[string]func(*chip){
		"from the media type":     func(c *chip) { c.bareKeyframes = true },
		"in a sample of its own":  func(c *chip) { c.splitHeader = true },
		"together with a picture": func(*chip) {},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				chip := newChip()
				prepare(chip)
				session := chip.begin(1).hardware()
				unit := mustEncode(t, session)
				mediatest.AssertKeyframe(t, media.Frame{Data: unit.Data, Keyframe: unit.Keyframe})
				if next := mustEncode(t, session); next.Keyframe || len(mediatest.SplitUnits(next.Data)) != 1 {
					t.Fatal("the second picture is not a plain delta picture")
				}
			})
		})
	}
}

func TestPicturesWaitUntilTheEncoderAsksForThem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		chip := newChip()
		chip.schedule(NeedsInput, 30*time.Millisecond)
		chip.refusals = 2
		started := time.Now()
		mustEncode(t, chip.hardware())
		if took := time.Since(started); took < 30*time.Millisecond+2*ordinary || took > 60*time.Millisecond {
			t.Fatalf("encoding took %v", took)
		}
		if chip.pictures != 1 {
			t.Fatalf("the encoder got %d pictures", chip.pictures)
		}
	})
}

func TestEncodersThatHoldPicturesBackAreNoticed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		chip := newChip()
		chip.heldBack = 1
		started := time.Now()
		_, err := chip.begin(4).hardware().Encode(shown())
		if !errors.Is(err, errHeldBack) {
			t.Fatalf("got %v", err)
		}
		if took := time.Since(started); took > firstPatience+10*time.Millisecond {
			t.Fatalf("noticed after %v", took)
		}
	})
}

func TestAPictureTheEncoderDropsDoesNotStopTheStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		chip := newChip()
		chip.delays[3] = dropped
		session := chip.begin(2).hardware()
		mustEncode(t, session)
		mustEncode(t, session)
		started := time.Now()
		unit, err := session.Encode(shown())
		if err != nil || !unit.Dropped() {
			t.Fatalf("got %d bytes and %v for a dropped picture", len(unit.Data), err)
		}
		if took := time.Since(started); took > usualPatience+10*time.Millisecond {
			t.Fatalf("waited %v for a dropped picture", took)
		}
		mustEncode(t, session)
	})
}

func TestOccasionalDropsDoNotAddUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		chip := newChip()
		session := chip.begin(2).hardware()
		mustEncode(t, session)
		time.Sleep(33 * time.Nanosecond)
		for picture := 2; picture < 20; picture += 2 {
			chip.delays[picture] = dropped
			if unit, err := session.Encode(shown()); err != nil || !unit.Dropped() {
				t.Fatalf("picture %d: got %d bytes and %v", picture, len(unit.Data), err)
			}
			mustEncode(t, session)
		}
	})
}

func TestAnEncoderThatStopsAnsweringIsGivenUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		chip := newChip()
		for picture := 2; picture < 10; picture++ {
			chip.delays[picture] = dropped
		}
		session := chip.begin(2).hardware()
		mustEncode(t, session)
		for range mostUnanswered {
			if _, err := session.Encode(shown()); err != nil {
				t.Fatalf("gave up too early: %v", err)
			}
		}
		if _, err := session.Encode(shown()); !errors.Is(err, errHeldBack) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestLatePicturesAreNeverMistakenForNewOnes(t *testing.T) {
	cases := map[string]struct {
		delay time.Duration
		pause time.Duration
	}{
		"ready before the next picture": {usualPatience + 50*time.Millisecond, 100 * time.Millisecond},
		"ready after the next picture":  {usualPatience + 3*time.Millisecond, 0},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				chip := newChip()
				chip.delays[2] = test.delay
				session := chip.begin(3).hardware()
				mustEncode(t, session)
				if unit, err := session.Encode(shown()); err != nil || !unit.Dropped() {
					t.Fatalf("got %d bytes and %v for a late picture", len(unit.Data), err)
				}
				time.Sleep(test.pause)
				if _, err := session.Encode(shown()); !errors.Is(err, errLate) {
					t.Fatalf("got %v", err)
				}
			})
		})
	}
}

func TestSynchronousEncodersMayAnswerLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow := &slowChip{chip: newChip(), delay: 100 * time.Millisecond}
		slow.stampless = true
		session := NewSession(slow, usualSettings())
		for range 3 {
			mustEncode(t, session)
		}
		slow.delay = usualPatience + 100*time.Millisecond
		if unit, err := session.Encode(shown()); err != nil || !unit.Dropped() {
			t.Fatalf("got %d bytes and %v for a late picture", len(unit.Data), err)
		}
		time.Sleep(200 * time.Millisecond)
		if _, err := session.Encode(shown()); !errors.Is(err, errLate) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestASynchronousEncoderThatKeepsAPictureDelaysNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		buffering := &bufferingChip{chip: newChip()}
		session := NewSession(buffering, usualSettings())
		for range 3 {
			mustEncode(t, session)
		}
		buffering.kept = 1
		started := time.Now()
		if unit, err := session.Encode(shown()); err != nil || !unit.Dropped() {
			t.Fatalf("got %d bytes and %v for a picture the encoder keeps", len(unit.Data), err)
		}
		if _, err := session.Encode(shown()); !errors.Is(err, errLate) {
			t.Fatalf("got %v", err)
		}
		if took := time.Since(started); took > time.Millisecond {
			t.Fatalf("waited %v for a picture that cannot come", took)
		}
	})
}

func TestASynchronousEncoderMaySkipManyPicturesInAShortTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		chip := newChip()
		session := NewSession(chip, usualSettings())
		mustEncode(t, session)
		interval := pipeline.FrameInterval(60)
		skipped := int(usualPatience/interval) - 1
		for picture := range skipped {
			chip.delays[2+picture] = dropped
			if unit, err := session.Encode(shown()); err != nil || !unit.Dropped() {
				t.Fatalf("picture %d: got %d bytes and %v", picture, len(unit.Data), err)
			}
			time.Sleep(interval)
		}
		mustEncode(t, session)
	})
}

func TestASynchronousEncoderThatStopsAnsweringIsGivenUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		chip := newChip()
		session := NewSession(chip, usualSettings())
		mustEncode(t, session)
		started := time.Now()
		for picture := 2; ; picture++ {
			chip.delays[picture] = dropped
			if _, err := session.Encode(shown()); errors.Is(err, errHeldBack) {
				break
			} else if err != nil {
				t.Fatal(err)
			}
			time.Sleep(pipeline.FrameInterval(60))
		}
		if took := time.Since(started); took < usualPatience || took > usualPatience+100*time.Millisecond {
			t.Fatalf("gave up after %v", took)
		}
	})
}

func TestAnotherFormatIsNoReasonToDoubtTheEncoder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		changing := &changingChip{chip: newChip(), changes: 1}
		session := NewSession(changing, usualSettings())
		mustEncode(t, session)
		changing.delays[2] = dropped
		started := time.Now()
		if unit, err := session.Encode(shown()); err != nil || !unit.Dropped() {
			t.Fatalf("got %d bytes and %v for a dropped picture", len(unit.Data), err)
		}
		if took := time.Since(started); took > time.Millisecond {
			t.Fatalf("waited %v for a picture that cannot come", took)
		}
	})
}

func TestLeftoversNeverBlockTheNextPicture(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		session := NewSession(&strictChip{newChip()}, usualSettings())
		started := time.Now()
		for range 3 {
			mustEncode(t, session)
		}
		if took := time.Since(started); took > 10*time.Millisecond {
			t.Fatalf("encoding took %v", took)
		}
	})
}

func TestABrokenEncoderIsReportedAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		chip := newChip()
		chip.failsAt = 2
		session := chip.begin(2).hardware()
		mustEncode(t, session)
		started := time.Now()
		if _, err := session.Encode(shown()); !errors.Is(err, errChip) {
			t.Fatalf("got %v", err)
		}
		if took := time.Since(started); took > 10*time.Millisecond {
			t.Fatalf("reported after %v", took)
		}
	})
}

func TestPictureTimesFollowTheClockAndAlwaysGrow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		chip := newChip()
		session := chip.begin(1).hardware()
		mustEncode(t, session)
		time.Sleep(3 * time.Second)
		mustEncode(t, session)
		for picture := 3; picture < 6; picture++ {
			chip.delays[picture] = 0
			mustEncode(t, session)
		}
		if gap := chip.stamps[1] - chip.stamps[0]; gap < 3*time.Second || gap > 3*time.Second+50*time.Millisecond {
			t.Fatalf("a pause of 3s appears as %v", gap)
		}
		for index := 1; index < len(chip.stamps); index++ {
			if chip.stamps[index]-chip.stamps[index-1] < pipeline.FrameInterval(60)/4 {
				t.Fatalf("picture times do not grow: %v", chip.stamps)
			}
		}
	})
}

type slowChip struct {
	*chip
	delay   time.Duration
	readyAt time.Time
}

func (s *slowChip) Put(picture *surface.Surface, at, duration time.Duration) error {
	s.readyAt = time.Now().Add(s.delay)
	return s.chip.Put(picture, at, duration)
}

func (s *slowChip) Take() (Encoded, error) {
	if time.Now().Before(s.readyAt) {
		return Encoded{}, ErrNeedsPicture
	}
	return s.chip.Take()
}

type bufferingChip struct {
	*chip
	kept int
}

func (b *bufferingChip) Take() (Encoded, error) {
	if len(b.outputs) <= b.kept {
		return Encoded{}, ErrNeedsPicture
	}
	return b.chip.Take()
}

type changingChip struct {
	*chip
	changes int
}

func (c *changingChip) Take() (Encoded, error) {
	if c.changes > 0 {
		c.changes--
		return Encoded{}, ErrNothingYet
	}
	return c.chip.Take()
}

type strictChip struct{ *chip }

func (s *strictChip) Put(picture *surface.Surface, at, duration time.Duration) error {
	if len(s.outputs) > 0 {
		return ErrNotAccepting
	}
	if err := s.chip.Put(picture, at, duration); err != nil {
		return err
	}
	header, err := s.Header()
	s.outputs = append(s.outputs, Encoded{Data: header, At: at})
	return err
}

package pipeline

import (
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
)

type scriptedEncoder struct {
	fakeEncoder
	forced  []bool
	respond func(call int) (AccessUnit, error)
}

func (s *scriptedEncoder) Encode(_ *fakeSurface, forced bool) (AccessUnit, error) {
	s.forced = append(s.forced, forced)
	return s.respond(len(s.forced) - 1)
}

func brokenEncoder() Encoder[*fakeSurface] {
	return &scriptedEncoder{respond: func(int) (AccessUnit, error) { return AccessUnit{}, errTemporary }}
}

func TestKeyframeRequestWorksOnAStillScreen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, source, recorded := startStillScreen(t, workingEncoder)
		defer mediatest.MustClose(t, source)
		time.Sleep(5 * time.Second)
		before := recorded.Count()
		time.Sleep(5 * time.Second)
		if recorded.Count() != before {
			t.Fatalf("a settled screen produced %d more frames", recorded.Count()-before)
		}
		source.RequestKeyframe()
		time.Sleep(50 * time.Millisecond)
		frames := recorded.Since(before)
		if len(frames) != 1 || !frames[0].Keyframe {
			t.Fatalf("a keyframe request produced %d frames", len(frames))
		}
	})
}

func TestKeyframeRequestIsNotPassedOverWhenPicturesWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		source, _ := newPattern(workingEncoder)
		wanted, frames := false, 0
		err := source.Start(t.Context(), hd, func(frame media.Frame) {
			frames++
			if wanted && !frame.Keyframe {
				t.Errorf("frame %d ignored a waiting keyframe request", frames)
			}
			wanted = frames%2 == 0
			if wanted {
				source.RequestKeyframe()
			}
			time.Sleep(3 * FrameInterval(hd.FPS))
		})
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		mediatest.MustClose(t, source)
		if frames < 30 {
			t.Fatalf("only %d frames arrived", frames)
		}
	})
}

type slowEncoder struct {
	fakeEncoder
	seen []*fakeSurface
}

func (s *slowEncoder) Encode(shown *fakeSurface, _ bool) (AccessUnit, error) {
	s.seen = append(s.seen, shown)
	time.Sleep(3 * FrameInterval(hd.FPS))
	return AccessUnit{Data: []byte{1}}, nil
}

func TestWaitingPictureIsPreferredOverRepeatingTheOldOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		encoder := &slowEncoder{}
		source, _ := newPattern(func(EncoderSettings) (Encoder[*fakeSurface], error) { return encoder, nil })
		mediatest.Start(t, source, hd)
		for range 30 {
			source.RequestKeyframe()
			time.Sleep(100 * time.Millisecond)
		}
		mediatest.MustClose(t, source)
		for index := 1; index < len(encoder.seen); index++ {
			if encoder.seen[index] == encoder.seen[index-1] {
				t.Fatalf("picture %d was encoded again while a newer one waited", index)
			}
		}
	})
}

func TestPictureDroppedByTheEncoderIsSentAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		encoder := &scriptedEncoder{respond: func(call int) (AccessUnit, error) {
			if call < 3 {
				return AccessUnit{}, nil
			}
			return AccessUnit{Data: []byte{1}, Keyframe: true}, nil
		}}
		_, source, recorded := startStillScreen(t, func(EncoderSettings) (Encoder[*fakeSurface], error) { return encoder, nil })
		time.Sleep(4 * 2 * FrameInterval(hd.FPS))
		mediatest.MustClose(t, source)
		if recorded.Count() != 1 || len(encoder.forced) != 4 {
			t.Fatalf("delivered %d frames in %d tries", recorded.Count(), len(encoder.forced))
		}
	})
}

func TestBrokenEncoderIsReplaced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		created := 0
		_, source, recorded := startStillScreen(t, func(EncoderSettings) (Encoder[*fakeSurface], error) {
			created++
			if created == 1 {
				return brokenEncoder(), nil
			}
			return fakeEncoder{}, nil
		})
		time.Sleep(RetryDelay + 50*time.Millisecond)
		mediatest.MustClose(t, source)
		if frames := recorded.Since(0); created != 2 || len(frames) != 1 || !frames[0].Keyframe {
			t.Fatalf("created %d encoders and delivered %d frames", created, len(frames))
		}
		mediatest.AssertNoFailure(t, source)
	})
}

func TestKeyframeRequestDoesNotCancelTheRestartOfTheEncoder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		created := 0
		_, source, recorded := startStillScreen(t, func(EncoderSettings) (Encoder[*fakeSurface], error) {
			created++
			if created == 1 {
				return brokenEncoder(), nil
			}
			return fakeEncoder{}, nil
		})
		time.Sleep(50 * time.Millisecond)
		source.RequestKeyframe()
		time.Sleep(RetryDelay)
		mediatest.MustClose(t, source)
		if frames := recorded.Since(0); created != 2 || len(frames) != 1 || !frames[0].Keyframe {
			t.Fatalf("created %d encoders and delivered %d frames", created, len(frames))
		}
	})
}

func TestIgnoredKeyframeRequestIsRepeatedOnAStillScreen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		encoder := &scriptedEncoder{}
		ignored := 0
		encoder.respond = func(call int) (AccessUnit, error) {
			forced := encoder.forced[call]
			if forced && call > 0 && ignored < 2 {
				ignored++
				forced = false
			}
			return AccessUnit{Data: []byte{1}, Keyframe: forced}, nil
		}
		_, source, recorded := startStillScreen(t, func(EncoderSettings) (Encoder[*fakeSurface], error) { return encoder, nil })
		time.Sleep(5 * time.Second)
		before := recorded.Count()
		source.RequestKeyframe()
		time.Sleep(100 * time.Millisecond)
		mediatest.MustClose(t, source)
		if frames := recorded.Since(before); len(frames) != 3 || !frames[2].Keyframe {
			t.Fatalf("answered with %d frames", len(frames))
		}
	})
}

func TestEncoderThatCannotBeRecreatedFailsTheSource(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		broken := false
		screen, source, _ := startStillScreen(t, func(EncoderSettings) (Encoder[*fakeSurface], error) {
			if broken {
				return nil, errTemporary
			}
			broken = true
			return brokenEncoder(), nil
		})
		time.Sleep(RecoveryWindow / 2)
		mediatest.AssertNoFailure(t, source)
		time.Sleep(RecoveryWindow)
		mediatest.AssertFailure(t, source, errTemporary)
		if screen.closed != 1 {
			t.Fatal("the screen is still captured after the encoder gave up")
		}
		mediatest.MustClose(t, source)
	})
}

func TestAPictureLostWithItsAdapterIsNotRetried(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lost := false
		screen, source, recorded := startStillScreen(t, func(EncoderSettings) (Encoder[*fakeSurface], error) {
			return &scriptedEncoder{respond: func(int) (AccessUnit, error) {
				if lost {
					return AccessUnit{}, ErrPictureLost
				}
				return AccessUnit{Data: []byte{1}, Keyframe: true}, nil
			}}, nil
		})
		time.Sleep(5 * time.Second)
		synctest.Wait()
		before := recorded.Count()
		lost = true
		for range 3 {
			source.RequestKeyframe()
			time.Sleep(RecoveryWindow)
		}
		synctest.Wait()
		mediatest.AssertNoFailure(t, source)
		lost = false
		screen.show()
		synctest.Wait()
		if frames := recorded.Since(before); len(frames) != 1 || !frames[0].Keyframe {
			t.Fatalf("a new picture produced %d frames", len(frames))
		}
		mediatest.MustClose(t, source)
		assertReleasedOnce(t, screen.pictures())
	})
}

func TestStartReportsAnEncoderThatCannotBeCreated(t *testing.T) {
	screen := newFakeScreen()
	source := NewSource(screen.open, func(EncoderSettings) (Encoder[*fakeSurface], error) { return nil, errTemporary })
	if err := source.Start(t.Context(), hd, func(media.Frame) {}); !errors.Is(err, errTemporary) {
		t.Fatalf("got %v", err)
	}
	if screen.closed != 1 {
		t.Fatal("the screen is still captured although nothing can encode it")
	}
	mediatest.AssertNoFailure(t, source)
}

func TestFailureOfTheFeedEndsTheSourceOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen, source, _ := startStillScreen(t, workingEncoder)
		screen.ended <- errTemporary
		synctest.Wait()
		mediatest.AssertFailure(t, source, errTemporary)
		mediatest.MustClose(t, source)
		if screen.closed != 1 {
			t.Fatalf("the feed was closed %d times", screen.closed)
		}
	})
}

func TestStoppingOutranksCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stopped := fmt.Errorf("the feed ended: %w", media.ErrStoppedByUser)
		for last, want := range map[error]error{stopped: media.ErrStoppedByUser, errTemporary: nil} {
			screen, source, _ := startStillScreen(t, workingEncoder)
			screen.last = last
			mediatest.MustClose(t, source)
			if want != nil {
				mediatest.AssertFailure(t, source, want)
			}
			mediatest.AssertNoFailure(t, source)
		}
	})
}

func TestStoppingOutranksAnEncoderThatCannotBeCreated(t *testing.T) {
	screen := newFakeScreen()
	screen.last = media.ErrStoppedByUser
	source := NewSource(screen.open, func(EncoderSettings) (Encoder[*fakeSurface], error) { return nil, errTemporary })
	if err := source.Start(t.Context(), hd, func(media.Frame) {}); !errors.Is(err, media.ErrStoppedByUser) {
		t.Fatalf("got %v", err)
	}
}

func TestEveryPictureIsReleasedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen, source, _ := startStillScreen(t, workingEncoder)
		for range 50 {
			screen.show()
			screen.show()
			time.Sleep(FrameInterval(hd.FPS))
		}
		screen.show()
		mediatest.MustClose(t, source)
		assertReleasedOnce(t, screen.pictures())
	})
}

func TestSourceIsSilentAfterCloseAndCancellation(t *testing.T) {
	mediatest.CheckSilenceAfterTheEnd(t, func() media.Source {
		source, _ := newPattern(workingEncoder)
		return source
	}, hd)
}

func TestSourceCanBeClosedAndStartedRepeatedly(t *testing.T) {
	source, _ := newPattern(workingEncoder)
	mediatest.CheckRepeatedStarts(t, source, hd, 3)
}

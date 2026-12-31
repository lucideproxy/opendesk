package audio_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/audio/tone"
)

var errUnplugged = errors.New("the speakers were unplugged")

type fakeTap struct {
	waiting [][]float32
	endless []float32
	readErr error
	moved   bool
	moveErr error
}

func (f *fakeTap) Read() ([]float32, error) {
	if len(f.waiting) == 0 {
		return f.endless, f.readErr
	}
	next := f.waiting[0]
	f.waiting = f.waiting[1:]
	return next, nil
}

func (f *fakeTap) HasMoved() (bool, error) { return f.moved, f.moveErr }

func pollFor(t *testing.T, tap *fakeTap, duration time.Duration) ([]audio.Block, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), duration)
	defer cancel()
	var blocks []audio.Block
	err := audio.Poll(ctx, tap, func(block audio.Block) { blocks = append(blocks, block) })
	return blocks, err
}

func TestASoundThatStopsIsRoundedOffWithSilence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		played := tone.Samples(0, 100)
		blocks, err := pollFor(t, &fakeTap{waiting: [][]float32{played, played}}, time.Second/2)
		if err != nil || len(blocks) != 3 {
			t.Fatalf("%d blocks, %v", len(blocks), err)
		}
		ending := blocks[2]
		idle := ending.EndedAt.Sub(blocks[1].EndedAt)
		if len(ending.Samples)/audio.Channels != audio.MomentsIn(idle) || idle < 40*time.Millisecond {
			t.Fatalf("%d samples of silence cover %v", len(ending.Samples), idle)
		}
		for _, sample := range ending.Samples {
			if sample != 0 {
				t.Fatal("the sound was not rounded off with silence")
			}
		}
	})
}

func TestAnIdleComputerDeliversNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		if blocks, err := pollFor(t, &fakeTap{}, time.Minute); len(blocks) != 0 || err != nil {
			t.Fatalf("%d blocks, %v", len(blocks), err)
		}
	})
}

func TestABacklogNeverHoldsUpCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		delivered := 0
		err := audio.Poll(ctx, &fakeTap{endless: tone.Samples(0, 480)}, func(audio.Block) {
			if delivered++; delivered == 100 {
				cancel()
			}
		})
		if err != nil || delivered != 100 {
			t.Fatalf("%d blocks, %v", delivered, err)
		}
	})
}

func TestPollingEndsWhenTheDeviceChanges(t *testing.T) {
	for name, scenario := range map[string]struct {
		tap  *fakeTap
		want error
	}{
		"another device":      {&fakeTap{moved: true}, audio.ErrMoved},
		"no device":           {&fakeTap{moveErr: errUnplugged}, errUnplugged},
		"unplugged mid-sound": {&fakeTap{readErr: errUnplugged}, errUnplugged},
		"behind a backlog":    {&fakeTap{moved: true, endless: tone.Samples(0, 480)}, audio.ErrMoved},
	} {
		synctest.Test(t, func(t *testing.T) {
			startedAt := time.Now()
			_, err := pollFor(t, scenario.tap, time.Minute)
			if !errors.Is(err, scenario.want) || time.Since(startedAt) > 2*time.Second {
				t.Errorf("%s: %v after %v", name, err, time.Since(startedAt))
			}
		})
	}
}

func TestLongPollStallOnlyFlushesTheLastAudioPacket(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var blocks []audio.Block
		tap := &fakeTap{waiting: [][]float32{tone.Samples(0, 100)}}
		err := audio.Poll(ctx, tap, func(block audio.Block) {
			blocks = append(blocks, block)
			if len(blocks) == 1 {
				time.Sleep(time.Hour)
			} else {
				cancel()
			}
		})
		if err != nil || len(blocks) != 2 {
			t.Fatalf("%d blocks, %v", len(blocks), err)
		}
		const tail = 40 * time.Millisecond
		if blocks[1].EndedAt.Sub(blocks[0].EndedAt) != tail || len(blocks[1].Samples) != audio.MomentsIn(tail)*audio.Channels {
			t.Fatalf("unexpected end of sound after a long stall: %v, %d samples", blocks[1].EndedAt, len(blocks[1].Samples))
		}
	})
}

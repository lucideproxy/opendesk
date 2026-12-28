package performance

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

var (
	errBroken = errors.New("broken")
	size      = media.Size{Width: 640, Height: 360}
	usual     = media.Config{FPS: 60, BitrateKbps: 6000}
)

type fakeFeed struct {
	pictures chan pipeline.Picture[*surface.Surface]
	failures chan error
}

func (f *fakeFeed) Size() media.Size { return size }

func (f *fakeFeed) Pictures() <-chan pipeline.Picture[*surface.Surface] { return f.pictures }

func (f *fakeFeed) Failed() <-chan error { return f.failures }

func (f *fakeFeed) Adjust(pipeline.Demand) {}

func (f *fakeFeed) Close() {}

type fakeEncoder struct{ failure error }

func (f *fakeEncoder) Encode(*surface.Surface, bool) (pipeline.AccessUnit, error) {
	return pipeline.AccessUnit{Data: []byte{1}, Keyframe: true}, f.failure
}

func (f *fakeEncoder) SetRate(int, int) error { return nil }

func (f *fakeEncoder) Close() {}

type computer struct {
	lock        sync.Mutex
	history     []string
	begun       int
	feed        *fakeFeed
	openFailure error
	noEncoder   error
	encoding    error
	slowStart   bool
}

func (c *computer) note(event string, change int) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.history, c.begun = append(c.history, event), c.begun+change
}

func (c *computer) active() int {
	c.lock.Lock()
	defer c.lock.Unlock()
	return c.begun
}

func (c *computer) log() []string {
	c.lock.Lock()
	defer c.lock.Unlock()
	return slices.Clone(c.history)
}

func (c *computer) step(name string, beginFailure, endFailure error) Step {
	return Step{Name: name, Begin: func() (func() error, error) {
		if beginFailure != nil {
			c.note("fail "+name, 0)
			return nil, beginFailure
		}
		c.note("begin "+name, 1)
		return func() error {
			c.note("end "+name, -1)
			return endFailure
		}, nil
	}}
}

func (c *computer) source(boost *Boost) media.Source {
	open := func(ctx context.Context, _ media.Config, _ pipeline.Demand) (pipeline.Feed[*surface.Surface], error) {
		if c.active() == 0 {
			return nil, errors.New("the feed opened before the computer was prepared")
		}
		if c.slowStart {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		c.feed = &fakeFeed{
			pictures: make(chan pipeline.Picture[*surface.Surface], 1),
			failures: make(chan error, 1),
		}
		c.feed.pictures <- pipeline.Picture[*surface.Surface]{Surface: surface.Blank(size), CapturedAt: time.Now()}
		return c.feed, c.openFailure
	}
	return pipeline.NewSource(WhileOpen(boost, open),
		func(pipeline.EncoderSettings) (pipeline.Encoder[*surface.Surface], error) {
			return &fakeEncoder{failure: c.encoding}, c.noEncoder
		})
}

func TestEverythingIsUndoneHoweverASourceEnds(t *testing.T) {
	cases := map[string]struct {
		prepare  func(*computer)
		startErr error
		end      func(*computer, media.Source, context.CancelFunc)
	}{
		"closed":                    {end: func(_ *computer, s media.Source, _ context.CancelFunc) { _ = s.Close() }},
		"cancelled":                 {end: func(_ *computer, _ media.Source, cancel context.CancelFunc) { cancel() }},
		"the screen fails":          {end: func(c *computer, _ media.Source, _ context.CancelFunc) { c.feed.failures <- errBroken }},
		"the screen cannot open":    {prepare: func(c *computer) { c.openFailure = errBroken }, startErr: errBroken},
		"no encoder can be created": {prepare: func(c *computer) { c.noEncoder = errBroken }, startErr: errBroken},
		"cancelled while starting":  {prepare: func(c *computer) { c.slowStart = true }, startErr: context.DeadlineExceeded},
		"the encoder never recovers": {
			prepare: func(c *computer) { c.encoding = errBroken },
			end:     func(*computer, media.Source, context.CancelFunc) { time.Sleep(2 * pipeline.RecoveryWindow) },
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				computer := &computer{}
				if test.prepare != nil {
					test.prepare(computer)
				}
				boost := NewBoost(computer.step("speed", nil, nil), computer.step("priority", nil, nil))
				source := computer.source(boost)
				ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
				defer cancel()
				if err := source.Start(ctx, usual, func(media.Frame) {}); !errors.Is(err, test.startErr) {
					t.Fatalf("starting returned %v, want %v", err, test.startErr)
				}
				if test.end != nil {
					synctest.Wait()
					if computer.active() != 2 {
						t.Fatalf("%d of 2 settings are active while the source runs", computer.active())
					}
					test.end(computer, source, cancel)
					synctest.Wait()
				}
				if computer.active() != 0 {
					t.Fatalf("%d settings are still active", computer.active())
				}
				if err := source.Close(); err != nil {
					t.Fatal(err)
				}
				if want := []string{"begin speed", "begin priority", "end priority", "end speed"}; !slices.Equal(computer.log(), want) {
					t.Fatalf("got %v", computer.log())
				}
			})
		})
	}
}

func TestTheLastSourceUndoesTheSettings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		computer := &computer{}
		boost := NewBoost(computer.step("speed", nil, nil))
		first, second := computer.source(boost), computer.source(boost)
		for _, source := range []media.Source{first, second} {
			if err := source.Start(t.Context(), usual, func(media.Frame) {}); err != nil {
				t.Fatal(err)
			}
		}
		for index, source := range []media.Source{second, first} {
			if computer.active() != 1 {
				t.Fatalf("the settings were undone with %d sources left", 2-index)
			}
			if err := source.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if want := []string{"begin speed", "end speed"}; !slices.Equal(computer.log(), want) {
			t.Fatalf("got %v", computer.log())
		}
	})
}

func TestSettingsThatFailDoNotStopTheOthers(t *testing.T) {
	computer := &computer{}
	boost := NewBoost(
		computer.step("missing", errBroken, nil),
		computer.step("stubborn", nil, errBroken),
		computer.step("speed", nil, nil),
	)
	release := boost.Acquire()
	release()
	release()
	want := []string{"fail missing", "begin stubborn", "begin speed", "end speed", "end stubborn"}
	if !slices.Equal(computer.log(), want) {
		t.Fatalf("got %v, want %v", computer.log(), want)
	}
	boost.Acquire()()
	if computer.active() != 0 || len(computer.log()) != 2*len(want) {
		t.Fatalf("a second source got %v", computer.log()[len(want):])
	}
}

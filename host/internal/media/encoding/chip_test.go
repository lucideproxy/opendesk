package encoding

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/mediatest"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

const (
	ordinary = 5 * time.Millisecond
	dropped  = -1
)

var full = media.Size{Width: 1920, Height: 1080}

var errChip = errors.New("the chip is broken")

type pendingEvent struct {
	kind Event
	due  time.Time
}

type chip struct {
	delays        map[int]time.Duration
	refusals      int
	heldBack      int
	failsAt       int
	bareKeyframes bool
	splitHeader   bool
	stampless     bool
	reads         bool

	events    []pendingEvent
	outputs   []Encoded
	pictures  int
	keyframe  bool
	forcedAt  []int
	stamps    []time.Duration
	bitrates  []int
	closed    int
	headers   int
	forceFail error
	rateFail  error
}

func newChip() *chip {
	return &chip{delays: map[int]time.Duration{}, keyframe: true}
}

func (c *chip) begin(credits int) *chip {
	for range credits {
		c.schedule(NeedsInput, 0)
	}
	return c
}

func (c *chip) schedule(kind Event, after time.Duration) {
	c.events = append(c.events, pendingEvent{kind: kind, due: time.Now().Add(after)})
}

func (c *chip) next() (Event, error) {
	if c.failsAt > 0 && c.pictures >= c.failsAt {
		return NoEvent, errChip
	}
	for index, event := range c.events {
		if !time.Now().Before(event.due) {
			c.events = slices.Delete(c.events, index, index+1)
			return event.kind, nil
		}
	}
	return NoEvent, nil
}

func (c *chip) Ready() (input, output bool, err error) { return true, true, nil }

func (c *chip) Put(shown *surface.Surface, at, _ time.Duration) error {
	if c.reads {
		if _, err := shown.Image(); err != nil {
			return err
		}
	}
	if c.refusals > 0 {
		c.refusals--
		c.schedule(NeedsInput, ordinary)
		return ErrNotAccepting
	}
	c.pictures++
	c.stamps = append(c.stamps, at)
	delay, special := c.delays[c.pictures]
	if !special {
		delay = ordinary
	}
	if delay >= 0 {
		c.outputs = append(c.outputs, Encoded{Data: c.picture(), At: at})
		if c.heldBack > 0 {
			c.heldBack--
		} else {
			c.schedule(HasOutput, delay)
		}
	}
	c.schedule(NeedsInput, ordinary)
	return nil
}

func (c *chip) picture() []byte {
	if !c.keyframe {
		return mediatest.DeltaPicture()
	}
	c.keyframe = false
	c.forcedAt = append(c.forcedAt, c.pictures)
	if c.bareKeyframes {
		return mediatest.BareKeyframe()
	}
	return mediatest.FullHDKeyframe()
}

func (c *chip) Take() (Encoded, error) {
	if len(c.outputs) == 0 {
		return Encoded{}, ErrNeedsPicture
	}
	if c.splitHeader {
		c.splitHeader = false
		c.schedule(HasOutput, 0)
		return Encoded{Data: mediatest.FullHDHeader()}, nil
	}
	taken := c.outputs[0]
	c.outputs = c.outputs[1:]
	if c.stampless {
		taken.At += 1000 * time.Hour
	}
	taken.At = taken.At.Truncate(100 * time.Nanosecond)
	return taken, nil
}

func (c *chip) Header() ([]byte, error) {
	c.headers++
	return mediatest.FullHDHeader(), nil
}

func (c *chip) ForceKeyframe() error {
	c.keyframe = c.forceFail == nil
	return c.forceFail
}

func (c *chip) SetBitrate(kbps int) error {
	c.bitrates = append(c.bitrates, kbps)
	return c.rateFail
}

func (c *chip) Close() { c.closed++ }

func usualSettings() pipeline.EncoderSettings {
	return pipeline.EncoderSettings{Size: full, FPS: 60, Kbps: 6000, Profile: media.ProfileHigh}
}

func (c *chip) hardware() Session {
	return NewSession(Asynchronous(c, c.next), usualSettings())
}

func shown() *surface.Surface { return surface.Blank(full) }

func mustEncode(t *testing.T, session Session) pipeline.AccessUnit {
	t.Helper()
	unit, err := session.Encode(shown())
	if err != nil {
		t.Fatal(err)
	}
	if unit.Dropped() {
		t.Fatal("the picture was dropped")
	}
	return unit
}

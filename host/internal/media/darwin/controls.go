//go:build darwin

package darwin

import (
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

type rate struct {
	kbps int
	fps  int
}

type sizeLimit struct {
	size media.Size
	keep bool
}

type controls struct {
	mutex    sync.Mutex
	rate     rate
	limit    sizeLimit
	keyframe bool
	changed  chan struct{}
}

func newControls(initial rate, limit sizeLimit) *controls {
	return &controls{rate: initial, limit: limit, changed: make(chan struct{}, 1)}
}

func (c *controls) requestKeyframe() { c.update(func() { c.keyframe = true }) }

func (c *controls) setBitrate(kbps int) { c.update(func() { c.rate.kbps = max(1, kbps) }) }

func (c *controls) setFrameRate(fps int) { c.update(func() { c.rate.fps = max(1, fps) }) }

func (c *controls) setLimit(limit sizeLimit) { c.update(func() { c.limit = limit }) }

func (c *controls) update(change func()) {
	c.mutex.Lock()
	change()
	c.mutex.Unlock()
	select {
	case c.changed <- struct{}{}:
	default:
	}
}

func (c *controls) take() (rate, sizeLimit, bool) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	keyframe := c.keyframe
	c.keyframe = false
	return c.rate, c.limit, keyframe
}

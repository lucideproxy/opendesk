package session

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

type capture struct {
	closing sync.Mutex
	lock    sync.Mutex
	config  media.Config
	source  media.Source
	stopped bool
}

func newCapture(config media.Config) *capture { return &capture{config: config} }

func (c *capture) hideCursor(hide bool) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.config.HideCursor = hide
}

func (c *capture) onLateStop(report func(error)) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.config.OnLateStop = report
}

func (c *capture) start(
	ctx context.Context, open func() (media.Source, error), deliver func(media.Frame),
) (<-chan error, error) {
	source, err := open()
	if err != nil {
		return nil, fmt.Errorf("open the screen source: %w", err)
	}
	c.lock.Lock()
	config := c.config
	c.lock.Unlock()
	if err := source.Start(ctx, config, deliver); err != nil {
		return nil, errors.Join(fmt.Errorf("start the screen source: %w", err), source.Close())
	}
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.stopped {
		err := source.Close()
		return source.Failed(), err
	}
	c.source = source
	if c.config.BitrateKbps != config.BitrateKbps {
		source.SetBitrate(c.config.BitrateKbps)
	}
	if c.config.FPS != config.FPS {
		source.SetFrameRate(c.config.FPS)
	}
	if c.config.MaxSize != config.MaxSize || c.config.KeepSize != config.KeepSize {
		source.SetMaxSize(c.config.MaxSize, c.config.KeepSize)
	}
	return source.Failed(), nil
}

func (c *capture) requestKeyframe() {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.source != nil {
		c.source.RequestKeyframe()
	}
}

func (c *capture) setBitrate(kbps int) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.config.BitrateKbps = kbps
	if c.source != nil {
		c.source.SetBitrate(kbps)
	}
}

func (c *capture) setFrameRate(fps int) {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.config.FPS == fps {
		return
	}
	c.config.FPS = fps
	if c.source != nil {
		c.source.SetFrameRate(fps)
	}
}

func (c *capture) setMaxSize(size media.Size, keep bool) {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.config.MaxSize == size && c.config.KeepSize == keep {
		return
	}
	c.config.MaxSize, c.config.KeepSize = size, keep
	if c.source != nil {
		c.source.SetMaxSize(size, keep)
	}
}

func (c *capture) stop() error {
	c.lock.Lock()
	c.stopped = true
	c.lock.Unlock()
	return c.closeSource()
}

func (c *capture) closeSource() error {
	c.closing.Lock()
	defer c.closing.Unlock()
	c.lock.Lock()
	source := c.source
	c.source = nil
	c.lock.Unlock()
	if source == nil {
		return nil
	}
	return source.Close()
}

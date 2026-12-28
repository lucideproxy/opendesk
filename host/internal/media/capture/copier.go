package capture

import (
	"bytes"
	"errors"
	"log/slog"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

const (
	copyInterval         = time.Second / 30
	desktopCheckInterval = 250 * time.Millisecond
)

type Canvas interface {
	Content() bgra.Bitmap
	CopyScreen(left, top int) error
	DrawPointer(left, top int) error
	Close()
}

type copier struct {
	shown          Display
	followDesktop  func() error
	checkAt        time.Time
	copyAt         time.Time
	current, next  Canvas
	copied         bool
	withPointer    bool
	missingPointer bool
	converter      *nv12.Converter
	images         *surface.Images
}

func NewCopier(
	shown Display, hideCursor bool, newCanvas func(media.Size) (Canvas, error), followDesktop func() error,
) (Grabber, error) {
	current, err := newCanvas(shown.Size)
	if err != nil {
		return nil, err
	}
	next, err := newCanvas(shown.Size)
	if err != nil {
		current.Close()
		return nil, err
	}
	return &copier{
		shown: shown, followDesktop: followDesktop, checkAt: time.Now().Add(desktopCheckInterval),
		current: current, next: next, withPointer: !hideCursor, images: &surface.Images{},
	}, nil
}

func (c *copier) Size() media.Size { return c.shown.Size }

func (c *copier) Next(wait time.Duration) (shownAt time.Time, changed bool, err error) {
	delay := time.Until(c.copyAt)
	time.Sleep(min(delay, wait))
	if delay > wait {
		return time.Time{}, false, nil
	}
	now := time.Now()
	c.copyAt = now.Add(copyInterval)
	if err := c.checkDesktop(now); err != nil {
		return time.Time{}, false, err
	}
	if err := c.next.CopyScreen(c.shown.X, c.shown.Y); err != nil {
		return time.Time{}, false, errors.Join(c.followDesktop(), err)
	}
	c.drawPointer()
	if c.copied && bytes.Equal(c.current.Content().Pixels, c.next.Content().Pixels) {
		return time.Time{}, false, nil
	}
	c.current, c.next, c.copied = c.next, c.current, true
	return now, true, nil
}

func (c *copier) checkDesktop(now time.Time) error {
	if now.Before(c.checkAt) {
		return nil
	}
	c.checkAt = now.Add(desktopCheckInterval)
	return c.followDesktop()
}

func (c *copier) drawPointer() {
	if !c.withPointer {
		return
	}
	err := c.next.DrawPointer(c.shown.X, c.shown.Y)
	if err != nil && !c.missingPointer {
		slog.Debug("copying the screen without the pointer", "error", err)
	}
	c.missingPointer = err != nil
}

func (c *copier) Picture(size media.Size) (*surface.Surface, error) {
	if !c.converter.Fits(c.shown.Size, size) {
		c.converter = nv12.NewConverter(c.shown.Size, size)
	}
	image := c.images.Take(size)
	c.converter.Convert(image, c.current.Content())
	return surface.InMemory(image, func() { c.images.Return(image) }), nil
}

func (c *copier) Close() {
	c.current.Close()
	c.next.Close()
}

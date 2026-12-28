package pipeline

import (
	"context"
	"fmt"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pattern"
)

var PatternSize = media.Size{Width: 1920, Height: 1080}

type Canvas interface {
	Surface
	Paint(draw func(pixels []byte, stride int)) error
}

type CanvasPool[C Canvas] interface {
	Take() (C, error)
	Release()
}

type patternFeed[C Canvas] struct {
	initial  media.Size
	newPool  func(media.Size) (CanvasPool[C], error)
	painter  *pattern.Painter
	pool     CanvasPool[C]
	waiting  Mailbox[C]
	demands  Latest[Demand]
	failures chan error
	painting *Task
}

func patternSizeFor(wanted Demand) media.Size { return Fit(PatternSize, wanted.Limit, LargestArea) }

func OpenPattern[C Canvas](newPool func(media.Size) (CanvasPool[C], error)) FeedOpener[C] {
	return func(ctx context.Context, _ media.Config, wanted Demand) (Feed[C], error) {
		size := patternSizeFor(wanted)
		pool, err := newPool(size)
		if err != nil {
			return nil, err
		}
		opened := &patternFeed[C]{
			initial:  size,
			newPool:  newPool,
			painter:  pattern.New(size),
			pool:     pool,
			demands:  NewLatest[Demand](),
			waiting:  NewMailbox[C](),
			failures: make(chan error, 1),
		}
		opened.painting = Launch(ctx, func(ctx context.Context) { opened.paintUntilStopped(ctx, wanted.FPS) })
		return opened, nil
	}
}

func (p *patternFeed[C]) paintUntilStopped(ctx context.Context, fps int) {
	schedule := newPacer(time.Now(), fps)
	next := time.NewTimer(0)
	defer next.Stop()
	var frame uint32
	for {
		select {
		case <-ctx.Done():
			return
		case wanted := <-p.demands:
			schedule.changeRate(wanted.FPS, frame)
			if err := p.resize(patternSizeFor(wanted)); err != nil {
				p.failures <- fmt.Errorf("resize test pattern: %w", err)
				return
			}
		case <-next.C:
			now := time.Now()
			frame = schedule.frameAt(now)
			if err := p.paint(frame, now); err != nil {
				p.failures <- fmt.Errorf("paint test pattern: %w", err)
				return
			}
		}
		next.Reset(time.Until(schedule.deadline(frame + 1)))
	}
}

func (p *patternFeed[C]) resize(size media.Size) error {
	if size == p.painter.Size() {
		return nil
	}
	pool, err := p.newPool(size)
	if err != nil {
		return err
	}
	p.pool.Release()
	p.pool, p.painter = pool, pattern.New(size)
	return nil
}

func (p *patternFeed[C]) paint(frame uint32, capturedAt time.Time) error {
	target, err := p.pool.Take()
	if err != nil {
		return err
	}
	err = target.Paint(func(pixels []byte, stride int) {
		p.painter.Paint(pixels, stride, frame, capturedAt)
	})
	if err != nil {
		target.Release()
		return err
	}
	p.waiting.Put(Picture[C]{Surface: target, CapturedAt: capturedAt})
	return nil
}

func (p *patternFeed[C]) Size() media.Size { return p.initial }

func (p *patternFeed[C]) Pictures() <-chan Picture[C] { return p.waiting }

func (p *patternFeed[C]) Failed() <-chan error { return p.failures }

func (p *patternFeed[C]) Adjust(wanted Demand) { p.demands.Set(wanted) }

func (p *patternFeed[C]) Close() {
	p.painting.Stop()
	p.waiting.Discard()
	p.pool.Release()
}

package pipeline

import "time"

type pacer struct {
	start      time.Time
	firstFrame uint32
	interval   time.Duration
}

func newPacer(start time.Time, fps int) *pacer {
	return &pacer{start: start, interval: FrameInterval(fps)}
}

func (p *pacer) frameAt(now time.Time) uint32 {
	return p.firstFrame + uint32(now.Sub(p.start)/p.interval)
}

func (p *pacer) deadline(frame uint32) time.Time {
	return p.start.Add(time.Duration(frame-p.firstFrame) * p.interval)
}

func (p *pacer) changeRate(fps int, latest uint32) {
	p.start, p.firstFrame = p.deadline(latest), latest
	p.interval = FrameInterval(fps)
}

func FrameInterval(fps int) time.Duration { return time.Second / time.Duration(fps) }

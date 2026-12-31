package audio

import (
	"context"
	"errors"
	"time"
)

const (
	SampleRate = 48_000
	Channels   = 2
)

var (
	ErrPermission = errors.New("permission to record the computer's sound is missing")
	ErrStopped    = errors.New("sharing was stopped on the computer")
)

type Block struct {
	Samples []float32
	EndedAt time.Time
}

type Source interface {
	Capture(ctx context.Context, deliver func(Block)) error
}

func (b Block) startedAt() time.Time {
	return b.EndedAt.Add(-DurationOf(len(b.Samples) / Channels))
}

func DurationOf(moments int) time.Duration {
	return time.Duration(moments) * time.Second / SampleRate
}

func MomentsIn(duration time.Duration) int {
	return int(duration * SampleRate / time.Second)
}

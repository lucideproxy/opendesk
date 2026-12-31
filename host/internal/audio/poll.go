package audio

import (
	"context"
	"errors"
	"time"
)

const (
	readInterval = 5 * time.Millisecond
	idleLimit    = 40 * time.Millisecond
	moveInterval = time.Second
)

var ErrMoved = errors.New("the computer plays its sound on another device now")

type Tap interface {
	Read(deliver func(samples []float32)) error
	HasMoved() (bool, error)
}

func Poll(ctx context.Context, tap Tap, deliver func(Block)) error {
	ticker := time.NewTicker(readInterval)
	defer ticker.Stop()
	lastHeard, lastChecked, isPlaying := time.Now(), time.Now(), false
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		err := tap.Read(func(samples []float32) {
			lastHeard, isPlaying = time.Now(), true
			deliver(Block{Samples: samples, EndedAt: lastHeard})
		})
		if err != nil {
			return err
		}
		now := time.Now()
		if isPlaying && now.Sub(lastHeard) >= idleLimit {
			deliver(Block{Samples: make([]float32, MomentsIn(now.Sub(lastHeard))*Channels), EndedAt: now})
			isPlaying = false
		}
		if now.Sub(lastChecked) < moveInterval {
			continue
		}
		lastChecked = now
		moved, err := tap.HasMoved()
		if err != nil {
			return err
		}
		if moved {
			return ErrMoved
		}
	}
}

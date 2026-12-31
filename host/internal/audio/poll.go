package audio

import (
	"context"
	"errors"
	"time"
)

const (
	readInterval = 5 * time.Millisecond
	mostPerRead  = 8
	idleLimit    = 40 * time.Millisecond
	moveInterval = time.Second
)

var ErrMoved = errors.New("the computer plays its sound on another device now")

type Tap interface {
	Read() (samples []float32, err error)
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
		for range mostPerRead {
			if ctx.Err() != nil {
				return nil
			}
			samples, err := tap.Read()
			if err != nil {
				return err
			}
			if len(samples) == 0 {
				break
			}
			lastHeard, isPlaying = time.Now(), true
			deliver(Block{Samples: samples, EndedAt: lastHeard})
		}
		now := time.Now()
		if isPlaying && now.Sub(lastHeard) >= idleLimit {
			deliver(Block{Samples: make([]float32, MomentsIn(idleLimit)*Channels), EndedAt: lastHeard.Add(idleLimit)})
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

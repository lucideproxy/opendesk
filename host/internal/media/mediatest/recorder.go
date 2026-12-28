package mediatest

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const patience = 30 * time.Second

type Recorder struct {
	mutex  sync.Mutex
	frames []media.Frame
}

func (r *Recorder) Deliver(frame media.Frame) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.frames = append(r.frames, frame)
}

func (r *Recorder) Count() int {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return len(r.frames)
}

func (r *Recorder) Since(index int) []media.Frame {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return slices.Clone(r.frames[index:])
}

func (r *Recorder) WaitForCount(t *testing.T, count int) {
	t.Helper()
	deadline := time.Now().Add(patience)
	for r.Count() < count {
		if time.Now().After(deadline) {
			t.Fatalf("got %d frames, want %d", r.Count(), count)
		}
		time.Sleep(time.Millisecond)
	}
}

func Keyframes(frames []media.Frame) int {
	total := 0
	for _, frame := range frames {
		if frame.Keyframe {
			total++
		}
	}
	return total
}

func AverageBytes(frames []media.Frame) int {
	total := 0
	for _, frame := range frames {
		total += len(frame.Data)
	}
	return total / max(1, len(frames))
}

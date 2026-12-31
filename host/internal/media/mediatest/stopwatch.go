package mediatest

import (
	"sync"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

type Delivery struct {
	CapturedAt time.Time
	ArrivedAt  time.Time
	EncodeTime time.Duration
	Size       media.Size
}

type Update struct {
	At     time.Time
	Missed int
}

type Stopwatch struct {
	lock       sync.Mutex
	updates    []Update
	deliveries []Delivery
}

func (s *Stopwatch) Show(update Update) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.updates = append(s.updates, update)
}

func (s *Stopwatch) Deliver(frame media.Frame) {
	arrived := time.Now()
	s.lock.Lock()
	defer s.lock.Unlock()
	s.deliveries = append(s.deliveries, Delivery{
		CapturedAt: frame.CapturedAt, ArrivedAt: arrived, EncodeTime: frame.EncodeTime, Size: frame.Size,
	})
}

func (s *Stopwatch) Between(from, to time.Time) Recording {
	s.lock.Lock()
	defer s.lock.Unlock()
	return Recording{From: from, To: to, Updates: s.updates, Deliveries: s.deliveries}
}

package performance

import (
	"sync"
	"time"
)

const (
	pauseBetweenTurns = time.Millisecond / 2
	shortTurn         = 5 * time.Millisecond
	longTurn          = 20 * time.Millisecond
	calmAfter         = 250 * time.Millisecond
)

type Precedence struct {
	lock    sync.Mutex
	claims  int
	endedAt time.Time
}

func (p *Precedence) Claim() (end func()) {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.claims++
	return sync.OnceFunc(p.end)
}

func (p *Precedence) end() {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.claims--
	p.endedAt = time.Now()
}

func (p *Precedence) Yield(longest time.Duration, take func(turn time.Duration) (done bool)) {
	for deadline := time.Now().Add(longest); ; {
		if take(min(p.turn(), max(time.Until(deadline), 0))) {
			return
		}
		time.Sleep(pauseBetweenTurns)
		if !time.Now().Before(deadline) {
			return
		}
	}
}

func (p *Precedence) turn() time.Duration {
	p.lock.Lock()
	defer p.lock.Unlock()
	switch {
	case p.claims > 0:
		return 0
	case time.Since(p.endedAt) < calmAfter:
		return shortTurn
	}
	return longTurn
}

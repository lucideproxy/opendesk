package encoding

import (
	"sync"
	"time"
)

const (
	mostStrikes      = 3
	strikesFadeAfter = time.Minute
	forgivenAfter    = 10 * time.Minute
)

type History struct {
	lock    sync.Mutex
	records map[string]record
}

type record struct {
	strikes int
	latest  time.Time
}

func NewHistory() *History { return &History{records: map[string]record{}} }

func (h *History) trusts(name string) bool {
	h.lock.Lock()
	defer h.lock.Unlock()
	known := h.records[name]
	return known.strikes < mostStrikes || time.Since(known.latest) >= forgivenAfter
}

func (h *History) strike(name string, count int) {
	h.lock.Lock()
	defer h.lock.Unlock()
	known := h.records[name]
	if time.Since(known.latest) >= strikesFadeAfter {
		known.strikes = 0
	}
	h.records[name] = record{strikes: known.strikes + count, latest: time.Now()}
}

func (h *History) forget() {
	h.lock.Lock()
	defer h.lock.Unlock()
	clear(h.records)
}

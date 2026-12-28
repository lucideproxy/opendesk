package session

import (
	"sync"
	"time"
)

const (
	meterSlot  = 50 * time.Millisecond
	meterSlots = 10
)

type sendMeter struct {
	lock   sync.Mutex
	bytes  [meterSlots]int
	latest int64
}

func (m *sendMeter) add(bytes int, now time.Time) {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.advance(now)
	m.bytes[m.latest%meterSlots] += bytes
}

func (m *sendMeter) rate(now time.Time) int {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.advance(now)
	total := 0
	for _, bytes := range m.bytes {
		total += bytes
	}
	return int(int64(total*bitsPerByte) * int64(time.Second) / int64(meterSlots*meterSlot))
}

func (m *sendMeter) advance(now time.Time) {
	slot := now.UnixNano() / int64(meterSlot)
	for passed := max(m.latest, slot-meterSlots) + 1; passed <= slot; passed++ {
		m.bytes[passed%meterSlots] = 0
	}
	m.latest = max(m.latest, slot)
}

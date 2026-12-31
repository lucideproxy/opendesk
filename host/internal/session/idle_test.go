package session

import (
	"testing"
	"time"
)

func TestStopIfIdleHonorsNegotiationAndClosesAdmission(t *testing.T) {
	m := NewManager(Config{})
	go m.Run(t.Context())
	for _, state := range []string{"admission", "saving", "offer", "connecting", "connected"} {
		m.post(func() {
			m.active, m.pending, m.saves = nil, nil, 0
			clear(m.waiting)
			switch state {
			case "admission":
				m.waiting["session"] = 1
			case "saving":
				m.saves = 1
			case "offer":
				m.pending = []*attempt{{}}
			case "connecting":
				m.active = &attempt{}
			case "connected":
				m.active = &attempt{connected: true}
			}
		})
		if m.StopIfIdle() {
			t.Fatalf("stopped during %s", state)
		}
	}
	m.post(func() { m.active = nil })
	if !m.StopIfIdle() {
		t.Fatal("idle host refused to stop")
	}
	processed := make(chan struct{})
	m.post(func() { close(processed) })
	select {
	case <-m.stopped:
	case <-time.After(time.Second):
		t.Fatal("idle manager did not stop")
	}
	select {
	case <-processed:
		t.Fatal("accepted new work after reserving the idle host")
	default:
	}
}

package session

import (
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

func loseTheFirstCapture(t *testing.T, h *testHost, hangs bool) (*testViewer, *fakeSource) {
	t.Helper()
	h.configure(func(h *testHost) {
		h.prepare = func() *fakeSource {
			source := newFakeSource()
			source.hangs = hangs && len(h.sources) == 0
			return source
		}
	})
	v := h.newViewer(t, "user-1")
	v.connect()
	source := h.source(t, 0)
	v.leave()
	eventually(t, "the capture to be abandoned", source.isClosed)
	return v, source
}

func TestAStopThatArrivesAfterTheViewerLeft(t *testing.T) {
	for name, hangs := range map[string]bool{"while starting": true, "while recovering": false} {
		t.Run(name+" prevents an automatic reconnect", func(t *testing.T) {
			h := startHost(t)
			v, source := loseTheFirstCapture(t, h, hangs)
			source.stopLate()
			v = v.comeBack()
			v.expectEnd(protocol.EndHostStopped)

			v.key = trust.NewSigningKey()
			v.grant.ViewerKey = v.key.PublicKey()
			v = v.comeBack()
			v.answer(v.offered())
			v.awaitVideo()
		})
		t.Run(name+" ends the session the viewer came back to", func(t *testing.T) {
			h := startHost(t)
			v, source := loseTheFirstCapture(t, h, hangs)
			v = v.comeBack()
			v.answer(v.offered())
			v.awaitVideo()
			source.stopLate()
			v.expectEnd(protocol.EndHostStopped)
		})
		t.Run(name+" leaves other viewers alone", func(t *testing.T) {
			h := startHost(t)
			first, source := loseTheFirstCapture(t, h, hangs)
			second := h.newViewer(t, "user-2")
			second.connect()
			second.awaitVideo()
			source.stopLate()
			first.comeBack().expectEnd(protocol.EndHostStopped)
			second.expectStillServed()
		})
	}
}

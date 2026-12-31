package session

import (
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

func TestDirectReflexiveCandidatesMeetShortestRouteTimeout(t *testing.T) {
	const shortestRouteTimeout = 500 * time.Millisecond
	for _, kind := range []webrtc.ICECandidateType{webrtc.ICECandidateTypeSrflx, webrtc.ICECandidateTypePrflx} {
		t.Run(kind.String(), func(t *testing.T) {
			h := startHost(t)
			v := h.newViewer(t, "user-1")
			v.request()
			offer := v.offered()
			v.openPeer()
			if kind == webrtc.ICECandidateTypeSrflx {
				v.peer.OnICECandidate(func(candidate *webrtc.ICECandidate) {
					if candidate == nil {
						return
					}
					mapped := protocol.Candidate(candidate.ToJSON())
					mapped.Candidate = strings.Replace(mapped.Candidate, "typ host", "typ srflx raddr 0.0.0.0 rport 0", 1)
					h.relay.toHost(protocol.SessionCandidate{SessionID: v.session, Attempt: v.attempt, Candidate: &mapped})
				})
			}
			start := time.Now()
			answer := v.answerSilently(offer)
			must(t, v.peer.SetLocalDescription(answer))
			if kind == webrtc.ICECandidateTypePrflx {
				go v.applyCandidates(v.peer, v.attempt)
			}
			v.awaitOpen()
			if elapsed := time.Since(start); elapsed >= shortestRouteTimeout {
				t.Errorf("direct connection took %v", elapsed)
			}
			active := make(chan *attempt, 1)
			h.manager.post(func() { active <- h.manager.active })
			host := await(t, active, "the active session")
			pair, err := host.peer.SCTP().Transport().ICETransport().GetSelectedCandidatePair()
			must(t, err)
			if pair.Remote.Typ != kind || pair.Local.Typ == webrtc.ICECandidateTypeRelay {
				t.Fatalf("selected %s to %s", pair.Local.Typ, pair.Remote.Typ)
			}
		})
	}
}

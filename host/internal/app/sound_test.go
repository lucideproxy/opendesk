package app

import (
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

func TestSoundIsOfferedOnlyAfterOptingIn(t *testing.T) {
	for kind, want := range map[SoundKind]bool{"": false, SoundOff: false, SoundTone: true} {
		t.Run("sound "+string(kind), func(t *testing.T) {
			rig := newRig(t)
			rig.options.Sound = kind
			machine := rig.pairBefore(t, protocol.IssuerDevice)
			rig.start(t)
			rig.system.tray.await(t, "the host to be ready", isReady)
			offer, ok := rig.server.request(t, machine.ID, rig.issuer).(protocol.SessionOffer)
			if !ok || strings.Contains(offer.SDP, "m=audio") != want {
				t.Fatalf("offered %+v", offer)
			}
		})
	}
}

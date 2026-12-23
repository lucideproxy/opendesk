package app

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

func (r *testRig) awaitLine(t *testing.T, pattern string) string {
	t.Helper()
	line := regexp.MustCompile(`(?m)^` + pattern + `$`)
	deadline := time.Now().Add(waitLimit)
	for {
		if found := line.FindStringSubmatch(r.output.String()); found != nil {
			return found[len(found)-1]
		}
		if time.Now().After(deadline) {
			t.Fatalf("no line matches %s in %q", pattern, r.output.String())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestHeadlessHostPrintsItsCodes(t *testing.T) {
	rig := newRig(t)
	rig.options.Headless = true
	stop := rig.start(t)
	code := rig.awaitLine(t, `DIDIDESK_PAIRING_CODE=((?:[0-9A-Z]{5}-){3}[0-9A-Z]{5})`)
	rig.server.claimWith(t, code, rig.trusted(protocol.IssuerDevice))
	recovery := rig.awaitLine(t, `DIDIDESK_RECOVERY_CODE=([0-9A-Z-]+)`)
	if _, err := protocol.DecodeRecoveryCode(recovery); err != nil {
		t.Fatal(err)
	}
	rig.awaitLine(t, `DIDIDESK_NOTICE=.+`)
	rig.awaitLine(t, `DIDIDESK_STATUS=ready`)
	must(t, stop())
	if strings.Count(rig.output.String(), recovery) != 1 {
		t.Fatal("the recovery code was printed twice")
	}

	must(t, Status(rig.options, rig.system))
	machine, err := rig.vault().Load()
	must(t, err)
	if id := rig.awaitLine(t, `DIDIDESK_MACHINE_ID=(.+)`); id != machine.ID {
		t.Fatalf("printed machine %s", id)
	}
	fingerprint, err := trust.Fingerprint(rig.issuer.PublicKey())
	must(t, err)
	rig.awaitLine(t, `DIDIDESK_ACCESS=`+fingerprint+` .+`)
	rig.awaitLine(t, `DIDIDESK_RUNNING=no`)

	must(t, Reset(rig.options, rig.system))
	rig.awaitLine(t, `DIDIDESK_PAIRED=no`)
	if len(rig.system.secrets.snapshot()) != 0 {
		t.Fatal("reset left secrets behind")
	}
}

func TestPairCommandReplacesThePairing(t *testing.T) {
	rig := newRig(t)
	old := rig.pairBefore(t, protocol.IssuerDevice)
	done := make(chan error, 1)
	go func() { done <- Pair(t.Context(), rig.options, rig.system) }()
	code := rig.awaitLine(t, `DIDIDESK_PAIRING_CODE=(.+)`)
	rig.server.claimWith(t, code, rig.trusted(protocol.IssuerProject))
	must(t, <-done)
	if id := rig.awaitLine(t, `DIDIDESK_MACHINE_ID=(.+)`); id == old.ID {
		t.Fatal("kept the old identity")
	}
	if strings.Contains(rig.output.String(), "RECOVERY_CODE") {
		t.Fatal("a project got a recovery code")
	}
}

func TestCodesAreHiddenWhileSomeoneIsConnected(t *testing.T) {
	shown := view{
		connected: true, viewerName: "Laptop", recoveryCode: "secret", pairingCode: "code",
		issuers: []trust.Issuer{{Key: trust.NewSigningKey().PublicKey(), Kind: protocol.IssuerDevice}},
	}
	state := shown.state()
	if state.RecoveryCode != "" || state.PairingCode != "" || state.Status != tray.StatusConnected {
		t.Fatalf("shows %+v", state)
	}
	shown.connected = false
	if state := shown.state(); state.RecoveryCode != "secret" || state.Status != tray.StatusOffline {
		t.Fatalf("shows %+v", state)
	}
}

func TestEveryNewKeyIsAnnounced(t *testing.T) {
	first := trust.Issuer{Key: trust.NewSigningKey().PublicKey(), Kind: protocol.IssuerDevice}
	second := trust.Issuer{
		Key: trust.NewSigningKey().PublicKey(), Kind: protocol.IssuerDevice, Label: "Laptop", EnrolledAt: 1,
	}
	shown := view{issuers: []trust.Issuer{first, second}}
	if text := shown.state().Notice; !strings.Contains(text, fingerprint(first)) {
		t.Fatalf("announces %q", text)
	}
	shown.issuers[0].Acknowledged = true
	if text := shown.state().Notice; !strings.Contains(text, "Laptop got access with the recovery code") {
		t.Fatalf("announces %q", text)
	}
	shown.issuers[1].Acknowledged = true
	if text := shown.state().Notice; text != "" {
		t.Fatalf("announces %q", text)
	}
}

func TestNamesFromHostsAreUsable(t *testing.T) {
	for host, want := range map[string]string{
		"Studio.local": "Studio", "": fallbackName, "\x00\x01": fallbackName, strings.Repeat("a", 90): strings.Repeat("a", 64),
	} {
		if name := nameFromHost(host); name != want {
			t.Errorf("%q became %q", host, name)
		}
	}
}

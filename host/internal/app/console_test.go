package app

import (
	"context"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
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

func TestHeadlessHostPrintsItsPrivateSignInLink(t *testing.T) {
	rig := newRig(t)
	rig.options.Headless = true
	stop := rig.start(t)
	code := rig.awaitLine(t, `OPENDESK_SIGN_IN_URL=(.+)`)
	rig.server.claimWith(t, code, rig.trusted(protocol.IssuerDevice))
	rig.awaitLine(t, `OPENDESK_NOTICE=.+`)
	rig.awaitLine(t, `OPENDESK_STATUS=ready`)
	must(t, stop())

	must(t, Status(rig.options, rig.system))
	machine, err := rig.vault().Load()
	must(t, err)
	if id := rig.awaitLine(t, `OPENDESK_MACHINE_ID=(.+)`); id != machine.ID {
		t.Fatalf("printed machine %s", id)
	}
	fingerprint, err := trust.Fingerprint(rig.issuer.PublicKey())
	must(t, err)
	rig.awaitLine(t, `OPENDESK_ACCESS=`+fingerprint+` .+`)
	rig.awaitLine(t, `OPENDESK_RUNNING=no`)

	must(t, Reset(rig.options, rig.system))
	rig.awaitLine(t, `OPENDESK_PAIRED=no`)
	if len(rig.system.secrets.snapshot()) != 0 {
		t.Fatal("reset left secrets behind")
	}
}

func TestPairCommandReplacesThePairing(t *testing.T) {
	rig := newRig(t)
	old := rig.pairBefore(t, protocol.IssuerDevice)
	done := make(chan error, 1)
	go func() { done <- Pair(t.Context(), rig.options, rig.system) }()
	code := rig.awaitLine(t, `OPENDESK_PAIRING_CODE=(.+)`)
	rig.server.claimWith(t, code, rig.trusted(protocol.IssuerProject))
	must(t, <-done)
	if id := rig.awaitLine(t, `OPENDESK_MACHINE_ID=(.+)`); id == old.ID {
		t.Fatal("kept the old identity")
	}
}

func TestTheCodeIsHiddenWhileSomeoneIsConnected(t *testing.T) {
	shown := view{
		connected: true, viewerName: "Laptop", signInURL: "code", paired: true,
	}
	state := shown.state()
	if state.SignInURL != "" || state.Status != tray.StatusConnected {
		t.Fatalf("shows %+v", state)
	}
	shown.connected = false
	if state := shown.state(); state.SignInURL != "code" || state.Status != tray.StatusOffline {
		t.Fatalf("shows %+v", state)
	}
}

func TestEveryNewKeyIsAnnounced(t *testing.T) {
	first := trust.Issuer{Key: trust.NewSigningKey().PublicKey(), Kind: protocol.IssuerDevice}
	second := trust.Issuer{
		Key: trust.NewSigningKey().PublicKey(), Kind: protocol.IssuerDevice, Label: "Laptop", SignedInAt: 1,
	}
	shown := view{issuers: []trust.Issuer{first, second}}
	if text := shown.state().Notice; text != "Paired device got access by pairing. Its key is "+fingerprint(first)+
		". If this wasn't you, remove its access." {
		t.Fatalf("announces %q", text)
	}
	shown.issuers[0].Acknowledged = true
	if text := shown.state().Notice; text != "Laptop got access by signing in to your account. Its key is "+
		fingerprint(second)+". If this wasn't you, remove it and change your password." {
		t.Fatalf("announces %q", text)
	}
	shown.issuers[1].Acknowledged = true
	if text := shown.state().Notice; text != "" {
		t.Fatalf("announces %q", text)
	}
}

func TestAShownProblemIsOneSentence(t *testing.T) {
	for text, want := range map[string]string{
		"reach the server: refused":      "Reach the server: refused.",
		"the target machine refused it.": "The target machine refused it.",
		"two\n  lines":                   "Two lines.",
	} {
		if shown := sentence(errors.New(text)); shown != want {
			t.Errorf("shows %q as %q", text, shown)
		}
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

func TestHeadlessNoticeRetriesWithDelayAndFollowsTheDisplayedKey(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		c := newConsole(io.Discard)
		var lock sync.Mutex
		var seen []string
		check := func(want ...string) {
			t.Helper()
			lock.Lock()
			defer lock.Unlock()
			if !slices.Equal(seen, want) {
				t.Fatalf("acknowledgments: %v, want %v", seen, want)
			}
		}
		actions := tray.Actions{DismissNotice: func(id string) { lock.Lock(); defer lock.Unlock(); seen = append(seen, id) }}
		go func() {
			if err := c.Run(ctx, actions); err != nil {
				t.Error(err)
			}
		}()
		for range 10 {
			c.Update(tray.State{Notice: "Access", NoticeID: "first"})
		}
		synctest.Wait()
		check("first")
		time.Sleep(storeRetryDelay)
		synctest.Wait()
		c.Update(tray.State{Notice: "Access", NoticeID: "second"})
		c.Update(tray.State{})
		synctest.Wait()
		time.Sleep(2 * storeRetryDelay)
		synctest.Wait()
		check("first", "first", "second")
	})
}

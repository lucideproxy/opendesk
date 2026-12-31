package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"maps"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"

	"github.com/lucideproxy/opendesk/host/internal/autostart"
	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/pairing"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const closeRemoved websocket.StatusCode = 4001

var errLocked = errors.New("the keychain is locked")

type journal struct {
	lock sync.Mutex
	text bytes.Buffer
}

func (j *journal) Write(data []byte) (int, error) {
	j.lock.Lock()
	defer j.lock.Unlock()
	return j.text.Write(data)
}

func (j *journal) String() string {
	j.lock.Lock()
	defer j.lock.Unlock()
	return j.text.String()
}

type testRig struct {
	server  *fakeServer
	system  *fakeSystem
	options Options
	output  *journal
	log     *journal
	issuer  trust.SigningKey
	host    *Host

	retryDelay  time.Duration
	retireLimit time.Duration
	storeSound  func(*pairing.Vault, bool) error
	updates     *fakeUpdates
}

func newRig(t *testing.T) *testRig {
	t.Helper()
	t.Parallel()
	return newSerialRig(t)
}

func newSerialRig(t *testing.T) *testRig {
	t.Helper()
	rig := &testRig{
		server: newFakeServer(t), system: newFakeSystem(), output: &journal{}, log: &journal{}, issuer: trust.NewSigningKey(),
		retryDelay: 20 * time.Millisecond, retireLimit: retireLimit,
	}
	rig.options = Options{
		Folder: config.Folder(t.TempDir()), Server: rig.server.URL, Name: "Desk", Source: SourcePattern, Input: InputNone,
		StartAtLogin: true, Output: rig.output,
		Log: slog.New(slog.NewTextHandler(rig.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	return rig
}

func (r *testRig) trusted(kind protocol.IssuerKind) trust.Issuer {
	return trust.Issuer{Key: r.issuer.PublicKey(), Kind: kind, AddedAt: time.Now().Unix()}
}

func (r *testRig) vault() *pairing.Vault { return pairing.NewVault(r.options.Folder, r.system.secrets) }

func (r *testRig) pairBefore(t *testing.T, kind protocol.IssuerKind) *pairing.Machine {
	t.Helper()
	candidate, err := r.vault().NewCandidate("Desk", protocol.PlatformMacOS)
	must(t, err)
	machine, err := r.vault().Adopt(candidate, r.server.URL, r.trusted(kind))
	must(t, err)
	return machine
}

func (r *testRig) start(t *testing.T) (stop func() error) {
	t.Helper()
	r.system.tray = newFakeTray()
	host := NewHost(r.options, r.system)
	host.retryDelay, r.host, host.systemSound = r.retryDelay, host, r.system.sound
	host.retireLimit = r.retireLimit
	if r.storeSound != nil {
		host.storeSound = r.storeSound
	}
	if r.updates != nil {
		host.updates = r.updates.source()
	}
	host.tuneNetwork = func(settings *webrtc.SettingEngine) {
		settings.SetIncludeLoopbackCandidate(true)
		settings.SetIPFilter(func(ip net.IP) bool { return ip.IsLoopback() })
		settings.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() { finished <- host.Run(ctx) }()
	stop = sync.OnceValue(func() error {
		cancel()
		select {
		case err := <-finished:
			return err
		case <-time.After(waitLimit):
			return errors.New("the host did not stop")
		}
	})
	t.Cleanup(func() { _ = stop() })
	if !r.options.Headless {
		<-r.system.tray.ready
	}
	return stop
}

func isReady(state tray.State) bool { return state.Status == tray.StatusReady }

func hasCode(state tray.State) bool { return state.SignInURL != "" }

func signedIn(key trust.SigningKey, label string) *protocol.SignedInBrowser {
	return &protocol.SignedInBrowser{Key: key.PublicKey(), Label: label, SignedInAt: time.Now().UnixMilli()}
}

func TestFirstRunPairsAndGoesOnline(t *testing.T) {
	rig := newRig(t)
	stop := rig.start(t)
	menu := rig.system.tray
	code := menu.await(t, "a pairing code", hasCode)
	if code.Status != tray.StatusUnpaired || code.MachineName != "Desk" || !code.CanStartAtLogin || code.StartAtLogin {
		t.Fatalf("shows %+v", code)
	}
	rig.server.claimWith(t, code.SignInURL, rig.trusted(protocol.IssuerDevice))
	menu.await(t, "the host to be ready", isReady)
	state := menu.await(t, "start at login", func(state tray.State) bool { return state.StartAtLogin })
	fingerprint, err := trust.Fingerprint(rig.issuer.PublicKey())
	must(t, err)
	if state.SignInURL != "" || state.Problem != "" || !strings.Contains(state.Notice, fingerprint) {
		t.Fatalf("shows %+v", state)
	}
	if len(state.Access) != 1 || state.Access[0].Fingerprint != fingerprint || state.Access[0].Name == "" ||
		time.Since(state.Access[0].AddedAt) > time.Minute {
		t.Fatalf("lists %+v", state.Access)
	}

	menu.actions.DismissNotice(state.NoticeID)
	menu.await(t, "the notice to disappear", func(state tray.State) bool { return state.Notice == "" })

	machine, err := rig.vault().Load()
	must(t, err)
	if offer, ok := rig.server.request(t, machine.ID, rig.issuer).(protocol.SessionOffer); !ok {
		t.Fatalf("answered with %+v", offer)
	}
	must(t, stop())
	if end, ok := rig.server.next(t).(protocol.SessionEnd); !ok || end.Code != protocol.EndHostStopped {
		t.Fatalf("stopped with %+v", end)
	}
	if rig.system.setting.changed() != 1 {
		t.Fatalf("changed start at login %d times", rig.system.setting.changed())
	}
	for _, secret := range []string{code.SignInURL, rig.issuer.PublicKey(), "v=0", "eyJ"} {
		if strings.Contains(rig.log.String(), secret) {
			t.Fatalf("the log contains %.8s", secret)
		}
	}

	rig.start(t)
	again := rig.system.tray.await(t, "the host to be ready again", isReady)
	if again.Notice != "" || len(rig.server.pairings()) != 1 {
		t.Fatalf("restarted with %+v", again)
	}
}

func TestRefusedKeystoreStopsAHeadlessHost(t *testing.T) {
	rig := newRig(t)
	rig.options.Headless = true
	rig.pairBefore(t, protocol.IssuerDevice)
	before := rig.system.secrets.snapshot()
	rig.system.secrets.lockUp(errLocked, nil)
	if err := NewHost(rig.options, rig.system).Run(t.Context()); !errors.Is(err, pairing.ErrKeystore) {
		t.Fatalf("stopped with %v", err)
	}
	rig.expectUntouched(t, before)
}

func (r *testRig) expectUntouched(t *testing.T, before map[string][]byte) {
	t.Helper()
	if len(r.server.pairings()) != 0 {
		t.Fatal("started a new pairing")
	}
	if !maps.EqualFunc(before, r.system.secrets.snapshot(), slices.Equal[[]byte]) {
		t.Fatal("changed the saved identity")
	}
}

func TestHostStartsOnceTheKeychainUnlocks(t *testing.T) {
	for name, item := range map[string]struct {
		retryDelay time.Duration
		nudge      func(tray.Actions)
	}{
		"by itself":          {retryDelay: 20 * time.Millisecond, nudge: func(tray.Actions) {}},
		"with a menu choice": {retryDelay: time.Hour, nudge: func(actions tray.Actions) { actions.Pair() }},
	} {
		t.Run(name, func(t *testing.T) {
			rig := newRig(t)
			rig.retryDelay = item.retryDelay
			rig.pairBefore(t, protocol.IssuerDevice)
			before := rig.system.secrets.snapshot()
			rig.system.secrets.lockUp(errLocked, nil)
			rig.start(t)
			menu := rig.system.tray
			state := menu.await(t, "the problem", func(state tray.State) bool { return state.Problem != "" })
			if !strings.Contains(state.Problem, "host key can't be read") || state.SignInURL != "" || state.NeedsServer {
				t.Fatalf("shows %+v", state)
			}
			for range 3 * commandQueueSize {
				menu.actions.Pair()
			}
			if err := menu.actions.SetServer("https://evil.example.com"); !errors.Is(err, ErrStarting) {
				t.Fatalf("answered %v", err)
			}
			time.Sleep(50 * time.Millisecond)
			rig.system.secrets.lockUp(nil, nil)
			item.nudge(menu.actions)
			state = menu.await(t, "the host to be ready", isReady)
			if state.Problem != "" || len(state.Access) != 1 {
				t.Fatalf("shows %+v", state)
			}
			rig.expectUntouched(t, before)
			menu.actions.RemoveAccess(state.Access[0].ID)
			menu.await(t, "access to go", func(state tray.State) bool { return len(state.Access) == 0 })
		})
	}
}

func TestAPairingOfAnotherBuildIsReplacedOnlyWhenAsked(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	before := rig.system.secrets.snapshot()
	rig.system.secrets.disown()
	rig.start(t)
	menu := rig.system.tray
	state := menu.await(t, "the way out", func(state tray.State) bool { return state.CanStartOver })
	if state.Problem == "" || state.NeedsServer || state.SignInURL != "" {
		t.Fatalf("shows %+v", state)
	}
	menu.actions.Pair()
	time.Sleep(50 * time.Millisecond)
	rig.expectUntouched(t, before)

	menu.actions.StartOver()
	state = menu.await(t, "a new code", hasCode)
	if state.CanStartOver || state.Problem != "" {
		t.Fatalf("shows %+v", state)
	}
}

func TestStartingOverKeepsAPairingThatCanBeRead(t *testing.T) {
	rig := newRig(t)
	rig.retryDelay = time.Hour
	rig.pairBefore(t, protocol.IssuerDevice)
	before := rig.system.secrets.snapshot()
	rig.system.secrets.disown()
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the way out", func(state tray.State) bool { return state.CanStartOver })
	rig.system.secrets.lockUp(nil, nil)
	menu.actions.StartOver()
	menu.await(t, "the host to be ready", isReady)
	menu.actions.StartOver()
	time.Sleep(50 * time.Millisecond)
	rig.expectUntouched(t, before)
}

func TestStoppingWaitsForTheLastSave(t *testing.T) {
	rig := newRig(t)
	rig.retryDelay = time.Hour
	rig.pairBefore(t, protocol.IssuerDevice)
	stop := rig.start(t)
	menu := rig.system.tray
	state := menu.await(t, "the host to be ready", isReady)
	rig.system.secrets.lockUp(nil, errLocked)
	menu.actions.RemoveAccess(state.Access[0].ID)
	menu.await(t, "the warning", func(state tray.State) bool { return state.Problem != "" })
	rig.system.secrets.lockUp(nil, nil)
	menu.actions.Stop()
	if saved, err := rig.vault().Load(); err != nil || len(saved.Access.Issuers()) != 0 {
		t.Fatalf("the removal was lost: %v", err)
	}
	must(t, stop())
}

func TestAnUnsavedRemovalStaysVisibleUntilItIsSaved(t *testing.T) {
	rig := newRig(t)
	machine := rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	menu := rig.system.tray
	state := menu.await(t, "the host to be ready", isReady)
	rig.system.secrets.lockUp(nil, errLocked)
	menu.actions.RemoveAccess(state.Access[0].ID)
	unsaved := func(state tray.State) bool {
		return len(state.Access) == 0 && strings.Contains(state.Problem, "locked")
	}
	menu.await(t, "the warning", unsaved)
	if _, ok := rig.server.request(t, machine.ID, rig.issuer).(protocol.SessionReject); !ok {
		t.Fatal("a removed browser got a session")
	}
	rig.server.send(protocol.ServerReady{
		Role: protocol.RoleHost, MachineID: machine.ID, HostOnline: true,
		Routes: []protocol.Route{protocol.RouteDirect}, RouteTimeoutMs: 4000, Issuers: []string{},
	})
	if _, ok := rig.server.request(t, machine.ID, rig.issuer).(protocol.SessionReject); !ok {
		t.Fatal("a removed browser got a session")
	}
	time.Sleep(50 * time.Millisecond)
	menu.await(t, "the warning to stay", unsaved)
	if saved, err := rig.vault().Load(); err != nil || len(saved.Access.Issuers()) != 1 {
		t.Fatalf("the test does not reproduce a failed save: %v", err)
	}
	rig.system.secrets.lockUp(nil, nil)
	menu.await(t, "the warning to go", func(state tray.State) bool { return state.Problem == "" })
	if saved, err := rig.vault().Load(); err != nil || len(saved.Access.Issuers()) != 0 {
		t.Fatalf("a restart would trust the removed key again: %v", err)
	}
}

func TestARemovedMachineIsForgottenOnceTheKeychainAllowsIt(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	rig.system.secrets.lockUp(nil, errLocked)
	rig.server.change(func(s *fakeServer) { _ = s.conn.Close(closeRemoved, "") })
	menu.await(t, "the warning", func(state tray.State) bool { return strings.Contains(state.Problem, "locked") })
	if len(rig.server.pairings()) != 0 {
		t.Fatal("paired again before the old pairing was forgotten")
	}
	rig.system.secrets.lockUp(nil, nil)
	menu.await(t, "a new code", hasCode)
	if _, err := rig.vault().Load(); !errors.Is(err, pairing.ErrUnpaired) {
		t.Fatalf("the old pairing is still saved: %v", err)
	}
}

func TestADamagedPairingCanBeReplacedFromTheMenu(t *testing.T) {
	rig := newRig(t)
	rig.options.Server = ""
	rig.pairBefore(t, protocol.IssuerDevice)
	for name := range rig.system.secrets.snapshot() {
		must(t, rig.system.secrets.Set(name, []byte("{")))
	}
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the question", func(state tray.State) bool { return state.NeedsServer })
	state := menu.await(t, "the problem", func(state tray.State) bool { return strings.Contains(state.Problem, "damaged") })
	if !state.CanChangeServer {
		t.Fatalf("shows %+v", state)
	}
	must(t, menu.actions.SetServer(rig.server.URL))
	if state := menu.await(t, "a code", hasCode); state.Problem != "" {
		t.Fatalf("shows %+v", state)
	}
}

func TestTheAppNeverPrintsInsteadOfShowingAMenu(t *testing.T) {
	rig := newRig(t)
	rig.options.MenuOnly = true
	rig.system.trayErr = errors.New("no menu bar")
	if err := NewHost(rig.options, rig.system).Run(t.Context()); !errors.Is(err, rig.system.trayErr) {
		t.Fatalf("ran without a menu: %v", err)
	}
	if rig.output.String() != "" || len(rig.server.pairings()) != 0 {
		t.Fatalf("printed %q", rig.output.String())
	}
}

func TestPlantedIssuerGetsNoSession(t *testing.T) {
	rig := newRig(t)
	machine := rig.pairBefore(t, protocol.IssuerDevice)
	planted := trust.NewSigningKey()
	entry := map[string]any{
		"machineId": machine.ID, "server": "https://evil.example.com", "recoveryKey": planted.PublicKey(),
		"issuers": []trust.Issuer{{Key: planted.PublicKey(), Kind: protocol.IssuerDevice}},
	}
	for _, name := range []string{"issuers.json", "host.json"} {
		must(t, config.WriteFile(filepath.Join(string(rig.options.Folder), name), entry))
	}
	rig.start(t)
	if state := rig.system.tray.await(t, "the host to be ready", isReady); len(state.Access) != 1 {
		t.Fatalf("lists %+v", state.Access)
	}
	if reject, ok := rig.server.request(t, machine.ID, planted).(protocol.SessionReject); !ok ||
		reject.Code != protocol.RejectUnauthorized {
		t.Fatalf("answered with %+v", reject)
	}
	if _, ok := rig.server.request(t, machine.ID, rig.issuer).(protocol.SessionOffer); !ok {
		t.Fatal("the real owner was refused")
	}
}

func TestRemovedMachineForgetsEverythingAndPairsAgain(t *testing.T) {
	rig := newRig(t)
	rig.options.Server = ""
	machine := rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	rig.system.tray.await(t, "the host to be ready", isReady)
	rig.server.change(func(s *fakeServer) { _ = s.conn.Close(closeRemoved, "") })
	state := rig.system.tray.await(t, "a new code", hasCode)
	if len(state.Access) != 0 || state.Status != tray.StatusUnpaired ||
		!strings.Contains(state.Problem, "removed") {
		t.Fatalf("shows %+v", state)
	}
	if _, err := rig.vault().Load(); !errors.Is(err, pairing.ErrUnpaired) {
		t.Fatalf("the old pairing is still saved: %v", err)
	}
	if created := rig.server.pairings(); created[0].MachineID == machine.ID {
		t.Fatal("reused the removed identity")
	}
}

func TestUnknownMachineRemovesNothing(t *testing.T) {
	rig := newRig(t)
	rig.server.unknown = true
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	state := rig.system.tray.await(t, "the problem", func(state tray.State) bool { return state.Problem != "" })
	if state.Status != tray.StatusOffline || len(state.Access) != 1 || state.SignInURL != "" {
		t.Fatalf("shows %+v", state)
	}
	if machine, err := rig.vault().Load(); err != nil || len(machine.Access.Issuers()) != 1 {
		t.Fatalf("lost the pairing: %v", err)
	}
	rig.system.tray.actions.RemoveAccess(state.Access[0].ID)
	rig.system.tray.await(t, "the entry to go", func(state tray.State) bool { return len(state.Access) == 0 })
}

func TestAnAccountMachineStaysPairedWithoutBrowsers(t *testing.T) {
	rig := newRig(t)
	rig.server.admitted = []string{}
	machine := rig.pairBefore(t, protocol.IssuerDevice)
	stop := rig.start(t)
	menu := rig.system.tray
	isEmpty := func(state tray.State) bool { return isReady(state) && len(state.Access) == 0 }
	if state := menu.await(t, "access to be removed", isEmpty); state.CanChangeServer || state.Notice != "" {
		t.Fatalf("shows %+v", state)
	}
	if _, ok := rig.server.request(t, machine.ID, rig.issuer).(protocol.SessionReject); !ok {
		t.Fatal("a removed browser got a session")
	}
	menu.actions.Pair()
	must(t, stop())
	rig.start(t)
	menu = rig.system.tray
	menu.await(t, "the host to be ready again", isEmpty)
	if len(rig.server.pairings()) != 0 {
		t.Fatal("paired again without being asked")
	}

	if _, ok := rig.server.requestFrom(t, machine.ID, rig.issuer, signedIn(rig.issuer, "Chrome on Android")).(protocol.SessionOffer); !ok {
		t.Fatal("a signed-in browser was refused")
	}
	state := menu.await(t, "the browser to be listed", func(state tray.State) bool { return len(state.Access) == 1 })
	if state.Access[0].Name != "Chrome on Android" || state.Access[0].IsService ||
		!strings.Contains(state.Notice, "Chrome on Android got access by signing in to your account.") {
		t.Fatalf("shows %+v", state)
	}
	if saved, err := rig.vault().Load(); err != nil || len(saved.Access.Issuers()) != 1 {
		t.Fatalf("the browser was not saved: %v", err)
	}
}

func TestABrowserRemovedInTheAppStaysOutAfterARestart(t *testing.T) {
	rig := newRig(t)
	machine := rig.pairBefore(t, protocol.IssuerDevice)
	before := signedIn(rig.issuer, "Laptop")
	stop := rig.start(t)
	menu := rig.system.tray
	menu.actions.RemoveAccess(menu.await(t, "the host to be ready", isReady).Access[0].ID)
	menu.await(t, "access to go", func(state tray.State) bool { return isReady(state) && len(state.Access) == 0 })
	must(t, stop())

	rig.start(t)
	rig.system.tray.await(t, "the host to be ready again", isReady)
	if _, ok := rig.server.requestFrom(t, machine.ID, rig.issuer, before).(protocol.SessionReject); !ok {
		t.Fatal("a removed browser came back")
	}
	later := signedIn(rig.issuer, "Laptop")
	later.SignedInAt += time.Minute.Milliseconds()
	if _, ok := rig.server.requestFrom(t, machine.ID, rig.issuer, later).(protocol.SessionOffer); !ok {
		t.Fatal("a later sign-in was refused")
	}
}

func TestUnpairingEndsSessionsAndStartsOver(t *testing.T) {
	for _, kind := range []protocol.IssuerKind{protocol.IssuerDevice, protocol.IssuerProject} {
		t.Run(string(kind), func(t *testing.T) {
			rig := newRig(t)
			rig.options.Server = ""
			machine := rig.pairBefore(t, kind)
			rig.start(t)
			menu := rig.system.tray
			menu.await(t, "the host to be ready", isReady)
			if _, ok := rig.server.request(t, machine.ID, rig.issuer).(protocol.SessionOffer); !ok {
				t.Fatal("the owner was refused")
			}
			menu.actions.Unpair()
			if end, ok := rig.server.next(t).(protocol.SessionEnd); !ok || end.Code != protocol.EndHostStopped {
				t.Fatalf("ended with %+v", end)
			}
			state := menu.await(t, "a new code", hasCode)
			if state.Status != tray.StatusUnpaired || len(state.Access) != 0 || state.Problem != "" ||
				!state.CanChangeServer || state.Server != rig.server.URL {
				t.Fatalf("shows %+v", state)
			}
			if _, err := rig.vault().Load(); !errors.Is(err, pairing.ErrUnpaired) {
				t.Fatalf("the old pairing is still saved: %v", err)
			}
			menu.actions.Unpair()
			rig.server.claimWith(t, state.SignInURL, rig.trusted(protocol.IssuerDevice))
			menu.await(t, "the host to be ready again", isReady)
			if again, err := rig.vault().Load(); err != nil || again.ID == machine.ID {
				t.Fatalf("kept the old identity, %v", err)
			}
		})
	}
}

func TestProjectMachineWithoutAccessPairsAgain(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerProject)
	rig.start(t)
	menu := rig.system.tray
	state := menu.await(t, "the host to be ready", isReady)
	if !state.Access[0].IsService {
		t.Fatalf("lists %+v", state.Access)
	}
	menu.actions.RemoveAccess(state.Access[0].ID)
	if again := menu.await(t, "a code", hasCode); len(again.Access) != 0 {
		t.Fatalf("shows %+v", again)
	}
}

func TestStartAtLoginProblemsDoNotBreakPairing(t *testing.T) {
	rig := newRig(t)
	rig.system.setting.err = autostart.ErrRequiresApproval
	rig.start(t)
	menu := rig.system.tray
	rig.server.claimWith(t, menu.await(t, "a code", hasCode).SignInURL, rig.trusted(protocol.IssuerDevice))
	state := menu.await(t, "the host to be ready", func(state tray.State) bool { return isReady(state) && state.Problem != "" })
	if !state.CanStartAtLogin || state.StartAtLogin || !strings.Contains(state.Problem, "approval") {
		t.Fatalf("shows %+v", state)
	}
	rig.system.setting.lock.Lock()
	rig.system.setting.err = nil
	rig.system.setting.lock.Unlock()
	menu.actions.SetStartAtLogin(true)
	menu.await(t, "the setting", func(state tray.State) bool { return state.StartAtLogin && state.Problem == "" })
	menu.actions.SetStartAtLogin(false)
	menu.await(t, "the setting", func(state tray.State) bool { return !state.StartAtLogin })
}

func (f *fakeSetting) become(enabled bool, err error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.enabled, f.err = enabled, err
}

func TestApprovingStartAtLoginInSystemSettingsIsNoticed(t *testing.T) {
	rig := newRig(t)
	rig.system.setting.err = autostart.ErrRequiresApproval
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	menu := rig.system.tray
	if state := menu.await(t, "the host to be ready", isReady); state.Problem != "" || !state.CanStartAtLogin {
		t.Fatalf("nags at launch: %+v", state)
	}
	isWaiting := func(state tray.State) bool { return strings.Contains(state.Problem, "approval") }
	menu.actions.SetStartAtLogin(true)
	menu.await(t, "the problem", isWaiting)
	menu.actions.CheckStartAtLogin()
	menu.actions.DismissNotice(rig.issuer.PublicKey())
	menu.await(t, "the check", func(state tray.State) bool { return state.Notice == "" && isWaiting(state) })

	rig.system.setting.become(true, nil)
	menu.actions.CheckStartAtLogin()
	menu.await(t, "the approval", func(state tray.State) bool { return state.StartAtLogin && state.Problem == "" })

	rig.system.setting.become(false, autostart.ErrRequiresApproval)
	menu.actions.CheckStartAtLogin()
	if state := menu.await(t, "the withdrawal", func(state tray.State) bool { return !state.StartAtLogin }); state.Problem != "" {
		t.Fatalf("complains about a choice: %+v", state)
	}
}

func TestAnotherStartAtLoginFailureSurvivesACheck(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	rig.system.setting.become(false, errors.New("refused"))
	menu.actions.SetStartAtLogin(true)
	menu.await(t, "the problem", func(state tray.State) bool { return state.Problem == "Refused." })
	rig.system.setting.become(false, nil)
	menu.actions.CheckStartAtLogin()
	menu.actions.DismissNotice(rig.issuer.PublicKey())
	if state := menu.await(t, "the check", func(state tray.State) bool { return state.Notice == "" }); state.Problem != "Refused." {
		t.Fatalf("shows %+v", state)
	}
}

func TestAPairingWithoutItsSettingsKeepsAName(t *testing.T) {
	rig := newRig(t)
	rig.options.Server = ""
	rig.pairBefore(t, protocol.IssuerDevice)
	must(t, rig.options.Folder.Clear())
	rig.start(t)
	menu := rig.system.tray
	if state := menu.await(t, "the host to be ready", isReady); state.MachineName != "Desk" {
		t.Fatalf("is called %q", state.MachineName)
	}
	menu.actions.Unpair()
	menu.await(t, "a new code", hasCode)
	if created := rig.server.pairings(); created[0].Name != "Desk" {
		t.Fatalf("pairs as %q", created[0].Name)
	}
}

func TestUnsupportedStartAtLoginIsHidden(t *testing.T) {
	rig := newRig(t)
	rig.system.settingOK = errors.ErrUnsupported
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	if state := rig.system.tray.await(t, "the host to be ready", isReady); state.CanStartAtLogin || state.Problem != "" {
		t.Fatalf("shows %+v", state)
	}
}

func TestOnlyOneHostRunsPerFolder(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	rig.system.tray.await(t, "the host to be ready", isReady)
	second := NewHost(rig.options, newFakeSystem())
	if err := second.Run(t.Context()); !errors.Is(err, config.ErrRunning) {
		t.Fatalf("a second host returned %v", err)
	}
	if err := Reset(rig.options, rig.system); !errors.Is(err, config.ErrRunning) {
		t.Fatalf("reset a running host: %v", err)
	}
}

func TestAnotherServerNeedsAReset(t *testing.T) {
	rig := newRig(t)
	rig.pairBefore(t, protocol.IssuerDevice)
	rig.options.Server = "https://other.example.com"
	rig.start(t)
	rig.system.tray.await(t, "the problem", func(state tray.State) bool {
		return strings.Contains(state.Problem, "another server")
	})
}

func TestPackagedServerIsOnlyASuggestion(t *testing.T) {
	original := defaultServer
	defaultServer = "https://opendesk.example"
	t.Cleanup(func() { defaultServer = original })
	rig := newSerialRig(t)
	address := rig.options.Server
	rig.options.Server = ""
	rig.options.MenuOnly = true
	stop := rig.start(t)
	menu := rig.system.tray
	state := menu.await(t, "the prefilled server", func(state tray.State) bool { return state.NeedsServer })
	if state.Server != defaultServer || !state.CanChangeServer || state.SignInURL != "" {
		t.Fatalf("shows %+v", state)
	}
	if pending, err := rig.vault().PendingServer(); err != nil || pending != "" {
		t.Fatalf("unexpected pending server %q, %v", pending, err)
	}
	must(t, menu.actions.SetServer(address))
	state = menu.await(t, "a sign-in link", hasCode)
	if state.Server != address || state.NeedsServer {
		t.Fatalf("custom server not selected: %+v", state)
	}
	must(t, stop())
}

func TestMissingServerIsAskedFor(t *testing.T) {
	rig := newRig(t)
	address := rig.options.Server
	rig.options.Server = ""
	stop := rig.start(t)
	menu := rig.system.tray
	state := menu.await(t, "the question", func(state tray.State) bool { return state.NeedsServer })
	if !state.CanChangeServer || state.Server != "" || state.Problem != "" {
		t.Fatalf("shows %+v", state)
	}
	if err := menu.actions.SetServer("http://desk.example.com"); !errors.Is(err, config.ErrInsecureServer) {
		t.Fatalf("answered %v", err)
	}
	must(t, menu.actions.SetServer(address))
	state = menu.await(t, "a code", hasCode)
	if state.NeedsServer || !state.CanChangeServer || state.Server != address {
		t.Fatalf("shows %+v", state)
	}
	must(t, stop())
	must(t, config.WriteFile(filepath.Join(string(rig.options.Folder), "host.json"), map[string]string{
		"server": "https://evil.example.com", "pendingServer": "https://evil.example.com",
	}))

	rig.start(t)
	menu = rig.system.tray
	state = menu.await(t, "a code after the restart", hasCode)
	if state.Server != address {
		t.Fatalf("forgot the server: %+v", state)
	}
	rig.server.claimWith(t, state.SignInURL, rig.trusted(protocol.IssuerDevice))
	state = menu.await(t, "the host to be ready", isReady)
	if state.CanChangeServer || state.NeedsServer || state.Server != address {
		t.Fatalf("shows %+v", state)
	}
	if err := menu.actions.SetServer("other.example.com"); !errors.Is(err, ErrServerInUse) {
		t.Fatalf("moved a paired host: %v", err)
	}
	if pending, err := rig.vault().PendingServer(); err != nil || pending != "" {
		t.Fatalf("still remembers %q, %v", pending, err)
	}
}

func TestHeadlessHostNeedsAServer(t *testing.T) {
	rig := newRig(t)
	rig.options.Server, rig.options.Headless = "", true
	if err := NewHost(rig.options, rig.system).Run(t.Context()); !errors.Is(err, ErrNoServer) {
		t.Fatalf("stopped with %v", err)
	}
}

func TestServerCanChangeOnceUnpaired(t *testing.T) {
	rig := newRig(t)
	rig.options.Server = ""
	old := rig.pairBefore(t, protocol.IssuerDevice)
	next := newFakeServer(t)
	stop := rig.start(t)
	menu := rig.system.tray
	menu.await(t, "the host to be ready", isReady)
	if err := menu.actions.SetServer(next.URL); !errors.Is(err, ErrServerInUse) {
		t.Fatalf("moved a paired host: %v", err)
	}
	menu.actions.Unpair()
	first := menu.await(t, "a code", hasCode)
	must(t, menu.actions.SetServer(next.URL))
	menu.await(t, "a code of the next server", func(state tray.State) bool {
		return hasCode(state) && state.SignInURL != first.SignInURL && state.Server == next.URL
	})
	must(t, stop())

	rig.start(t)
	menu = rig.system.tray
	state := menu.await(t, "a code after the restart", hasCode)
	if state.Server != next.URL {
		t.Fatalf("went back to %s", state.Server)
	}
	next.claimWith(t, state.SignInURL, rig.trusted(protocol.IssuerDevice))
	menu.await(t, "the host to be ready", isReady)
	if machine, err := rig.vault().Load(); err != nil || machine.Server != next.URL || machine.ID == old.ID {
		t.Fatalf("kept the old pairing: %v", err)
	}
}

func TestServerIsRememberedAfterARemoval(t *testing.T) {
	rig := newRig(t)
	rig.options.Server = ""
	rig.pairBefore(t, protocol.IssuerDevice)
	stop := rig.start(t)
	rig.system.tray.await(t, "the host to be ready", isReady)
	rig.server.change(func(s *fakeServer) { _ = s.conn.Close(closeRemoved, "") })
	rig.system.tray.await(t, "a code", hasCode)
	must(t, stop())
	rig.start(t)
	if state := rig.system.tray.await(t, "a code after the restart", hasCode); state.Server != rig.server.URL {
		t.Fatalf("shows %+v", state)
	}
}

func TestRemovingAccessBypassesABlockedMenu(t *testing.T) {
	rig := newRig(t)
	machine := rig.pairBefore(t, protocol.IssuerDevice)
	rig.start(t)
	menu := rig.system.tray
	state := menu.await(t, "the host to be ready", isReady)
	blocked, resume := make(chan struct{}), make(chan struct{})
	defer close(resume)
	if !rig.host.queue(func(ctx context.Context) error {
		close(blocked)
		select {
		case <-ctx.Done():
		case <-resume:
		}
		return nil
	}) {
		t.Fatal("could not block the command queue")
	}
	select {
	case <-blocked:
	case <-time.After(waitLimit):
		t.Fatal("the menu worker did not start")
	}
	menu.actions.RemoveAccess(state.Access[0].ID)
	if _, ok := rig.server.request(t, machine.ID, rig.issuer).(protocol.SessionReject); !ok {
		t.Fatal("the removed browser got a session while the menu was blocked")
	}
}

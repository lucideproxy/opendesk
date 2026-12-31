package pairing

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/keystore"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const testServer = "https://desk.example.com"

type fakeSecrets struct {
	values map[string][]byte
	getErr error
}

func (f *fakeSecrets) Get(name string) ([]byte, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	value, ok := f.values[name]
	if !ok {
		return nil, keystore.ErrNotFound
	}
	return value, nil
}

func (f *fakeSecrets) Set(name string, value []byte) error {
	f.values[name] = value
	return nil
}

func (f *fakeSecrets) Delete(name string) error {
	if _, ok := f.values[name]; !ok {
		return keystore.ErrNotFound
	}
	delete(f.values, name)
	return nil
}

func newVault(t *testing.T) (*Vault, *fakeSecrets) {
	t.Helper()
	secrets := &fakeSecrets{values: map[string][]byte{}}
	return NewVault(config.Folder(t.TempDir()), secrets), secrets
}

func pairVault(t *testing.T, vault *Vault, issuer trust.Issuer) *Machine {
	t.Helper()
	candidate, err := vault.NewCandidate("Desk", protocol.PlatformLinux)
	if err != nil {
		t.Fatal(err)
	}
	machine, err := vault.Adopt(candidate, testServer, issuer)
	if err != nil {
		t.Fatal(err)
	}
	return machine
}

func load(t *testing.T, vault *Vault) *Machine {
	t.Helper()
	machine, err := vault.Load()
	if err != nil {
		t.Fatal(err)
	}
	return machine
}

func TestPairingSurvivesARestart(t *testing.T) {
	vault, _ := newVault(t)
	if _, err := vault.Load(); !errors.Is(err, ErrUnpaired) {
		t.Fatalf("an empty folder loaded with %v", err)
	}
	issuer := newIssuer()
	machine := pairVault(t, vault, issuer)
	reloaded := load(t, vault)
	if reloaded.ID != machine.ID || reloaded.Key.PublicKey() != machine.Key.PublicKey() ||
		reloaded.Server != testServer || reloaded.Name != "Desk" {
		t.Fatalf("reloaded %+v", reloaded)
	}
	if _, trusted := reloaded.Access.Find(issuer.Key); !trusted {
		t.Fatal("the issuer was forgotten")
	}
	if !reloaded.Access.BelongsToAccount() {
		t.Fatal("the machine no longer belongs to an account")
	}
}

func TestSecretsStayOutOfFiles(t *testing.T) {
	vault, _ := newVault(t)
	issuer := newIssuer()
	machine := pairVault(t, vault, issuer)
	paths, err := filepath.Glob(filepath.Join(string(vault.folder), "*"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("found %v, %v", paths, err)
	}
	var files strings.Builder
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files.Write(data)
	}
	for _, secret := range []string{machine.ID, machine.Server, machine.Key.PublicKey(), issuer.Key} {
		if strings.Contains(files.String(), secret) {
			t.Fatal("something that decides who gets in was written to a file")
		}
	}
}

func TestUnreadableKeystoreKeepsThePairing(t *testing.T) {
	vault, secrets := newVault(t)
	machine := pairVault(t, vault, newIssuer())
	before := maps.Clone(secrets.values)
	for _, failure := range []error{errors.New("keychain is locked"), errors.New("access denied after a rebuild")} {
		secrets.getErr = failure
		if _, err := vault.Load(); !errors.Is(err, ErrKeystore) || errors.Is(err, ErrUnpaired) {
			t.Fatalf("%v loaded with %v", failure, err)
		}
		if _, err := vault.NewCandidate("Desk", protocol.PlatformLinux); !errors.Is(err, ErrKeystore) {
			t.Fatalf("%v made a new identity, %v", failure, err)
		}
	}
	secrets.getErr = nil
	if !maps.EqualFunc(before, secrets.values, slices.Equal[[]byte]) || load(t, vault).ID != machine.ID {
		t.Fatal("the pairing was changed")
	}
}

func TestLostKeyMeansUnpaired(t *testing.T) {
	vault, secrets := newVault(t)
	pairVault(t, vault, newIssuer())
	clear(secrets.values)
	if _, err := vault.Load(); !errors.Is(err, ErrUnpaired) {
		t.Fatalf("loaded without a key: %v", err)
	}
}

func TestPairingAgainReplacesTheMachine(t *testing.T) {
	vault, secrets := newVault(t)
	oldIssuer, newOwner := newIssuer(), newIssuer()
	first := pairVault(t, vault, oldIssuer)
	second := pairVault(t, vault, newOwner)
	if first.ID == second.ID || first.Key.PublicKey() == second.Key.PublicKey() {
		t.Fatal("the identity was reused")
	}
	reloaded := load(t, vault)
	if _, trusted := reloaded.Access.Find(oldIssuer.Key); trusted || reloaded.ID != second.ID {
		t.Fatal("the previous owner is still trusted")
	}
	if len(secrets.values) != 1 {
		t.Fatalf("%d secrets are left", len(secrets.values))
	}
}

func TestResetRemovesEverything(t *testing.T) {
	vault, secrets := newVault(t)
	pairVault(t, vault, newIssuer())
	if err := vault.Reset(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(string(vault.folder))
	if err != nil || len(entries) != 0 || len(secrets.values) != 0 {
		t.Fatalf("left %v and %d secrets, %v", entries, len(secrets.values), err)
	}
	if err := vault.Reset(); err != nil {
		t.Fatalf("resetting twice: %v", err)
	}
}

func TestStartAtLoginIsAskedOnce(t *testing.T) {
	vault, _ := newVault(t)
	pairVault(t, vault, newIssuer())
	for index, want := range []bool{true, false} {
		if first, err := vault.AskOnceAboutStartAtLogin(); err != nil || first != want {
			t.Fatalf("answer %d is %v, %v", index, first, err)
		}
	}
	pairVault(t, vault, newIssuer())
	if first, err := vault.AskOnceAboutStartAtLogin(); err != nil || first {
		t.Fatalf("pairing again asked once more, %v", err)
	}
}

func TestSettingsAreOffUntilChosenAndThenRemembered(t *testing.T) {
	for name, setting := range map[string]struct {
		read func(*Vault) (bool, error)
		save func(*Vault, bool) error
	}{
		"virtual monitor": {
			func(vault *Vault) (bool, error) { return vault.VirtualMonitor(false) }, (*Vault).SetVirtualMonitor,
		},
		"sound sharing": {(*Vault).SoundSharing, (*Vault).SetSoundSharing},
	} {
		vault, _ := newVault(t)
		if enabled, err := setting.read(vault); err != nil || enabled {
			t.Fatalf("%s starts as %v, %v", name, enabled, err)
		}
		if err := setting.save(vault, true); err != nil {
			t.Fatal(err)
		}
		pairVault(t, vault, newIssuer())
		if first, err := vault.AskOnceAboutStartAtLogin(); err != nil || !first {
			t.Fatalf("start at login is %v, %v", first, err)
		}
		if enabled, err := setting.read(vault); err != nil || !enabled {
			t.Fatalf("%s became %v, %v", name, enabled, err)
		}
		if settings, err := vault.folder.Load(); err != nil || settings.VirtualMonitor && settings.SoundSharing {
			t.Fatalf("%s also changed another setting: %+v, %v", name, settings, err)
		}
	}
}

func TestADamagedSettingDoesNotTurnOnTheDefault(t *testing.T) {
	vault, _ := newVault(t)
	if enabled, err := vault.VirtualMonitor(true); err != nil || !enabled {
		t.Fatalf("starts as %v, %v", enabled, err)
	}
	if err := os.WriteFile(filepath.Join(string(vault.folder), "host.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if enabled, err := vault.VirtualMonitor(true); err == nil || enabled {
		t.Fatalf("became %v, %v", enabled, err)
	}
}

func TestSettingsChangedAtOnceAreAllKept(t *testing.T) {
	vault, _ := newVault(t)
	for range 50 {
		var group sync.WaitGroup
		group.Go(func() {
			if err := vault.SetVirtualMonitor(true); err != nil {
				t.Error(err)
			}
		})
		group.Go(func() {
			if err := vault.SetSoundSharing(true); err != nil {
				t.Error(err)
			}
		})
		group.Go(func() {
			if _, err := vault.AskOnceAboutStartAtLogin(); err != nil {
				t.Error(err)
			}
		})
		group.Wait()
		if settings, err := vault.folder.Load(); err != nil || !settings.VirtualMonitor || !settings.SoundSharing || !settings.StartAtLoginAsked {
			t.Fatalf("kept %+v, %v", settings, err)
		}
		if err := vault.Reset(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPlantedFilesGrantNothing(t *testing.T) {
	vault, _ := newVault(t)
	planted := newIssuer()
	plant := func(machineID string) {
		t.Helper()
		access := map[string]any{"machineId": machineID, "issuers": []trust.Issuer{planted}}
		host := map[string]any{
			"machineId": machineID, "server": "https://evil.example.com", "recoveryKey": planted.Key,
			"issuers": []trust.Issuer{planted}, "access": access,
		}
		for name, content := range map[string]any{
			"issuers.json": access, "issuers-" + machineID + ".json": access, "host.json": host,
		} {
			if err := config.WriteFile(filepath.Join(string(vault.folder), name), content); err != nil {
				t.Fatal(err)
			}
		}
	}
	plant("machine_0123456789AB")
	if _, err := vault.Load(); !errors.Is(err, ErrUnpaired) {
		t.Fatalf("planted files paired the machine: %v", err)
	}
	machine := pairVault(t, vault, newIssuer())
	plant(machine.ID)
	reloaded := load(t, vault)
	if _, trusted := reloaded.Access.Find(planted.Key); trusted || len(reloaded.Access.Issuers()) != 1 {
		t.Fatal("a planted key is trusted")
	}
	if reloaded.Server != testServer {
		t.Fatal("a planted file changed the server")
	}
}

func TestAnAccountMachineStaysPairedWithoutBrowsers(t *testing.T) {
	for kind, abandoned := range map[protocol.IssuerKind]bool{protocol.IssuerDevice: false, protocol.IssuerProject: true} {
		vault, _ := newVault(t)
		machine := pairVault(t, vault, trust.Issuer{Key: trust.NewSigningKey().PublicKey(), Kind: kind})
		if machine.IsAbandoned() {
			t.Fatalf("a %s machine with access counts as abandoned", kind)
		}
		if err := machine.Access.KeepOnly(nil); err != nil || load(t, vault).IsAbandoned() != abandoned {
			t.Fatalf("a %s machine nobody can reach is abandoned: %v, %v", kind, !abandoned, err)
		}
	}
}

func TestARemovalSurvivesARestart(t *testing.T) {
	vault, _ := newVault(t)
	issuer := newIssuer()
	if err := pairVault(t, vault, issuer).Access.Remove(issuer.Key, time.Now()); err != nil {
		t.Fatal(err)
	}
	issuer.SignedInAt = time.Now().Add(-time.Hour).UnixMilli()
	if err := load(t, vault).Access.Add(issuer); !errors.Is(err, trust.ErrRemoved) {
		t.Fatalf("a removed browser came back: %v", err)
	}
	issuer.SignedInAt = time.Now().Add(time.Hour).UnixMilli()
	if err := load(t, vault).Access.Add(issuer); err != nil {
		t.Fatal(err)
	}
	if _, trusted := load(t, vault).Access.Find(issuer.Key); !trusted {
		t.Fatal("the later sign-in was not saved")
	}
}

func TestAPairingOfThePreviousVersionKeepsWorking(t *testing.T) {
	vault, secrets := newVault(t)
	machine := pairVault(t, vault, newIssuer())
	name := vault.recordName()
	secrets.values[name] = bytes.Replace(secrets.values[name], []byte(`"account":true`),
		[]byte(`"recovery":{"publicKey":"x","macKey":"AAAA"}`), 1)
	if saved := string(secrets.values[name]); !strings.Contains(saved, "recovery") || strings.Contains(saved, "account") {
		t.Fatal("the test does not reproduce the previous version")
	}
	reloaded := load(t, vault)
	if reloaded.ID != machine.ID || !reloaded.Access.BelongsToAccount() || len(reloaded.Access.Issuers()) != 1 {
		t.Fatalf("loaded %+v", reloaded)
	}
	if err := reloaded.Access.Add(newIssuer()); err != nil {
		t.Fatal(err)
	}
	if saved := string(secrets.values[name]); strings.Contains(saved, "recovery") || !strings.Contains(saved, `"account":true`) {
		t.Fatal("the recovery key was saved again")
	}
}

func TestDamagedPairingIsNotTreatedAsUnpaired(t *testing.T) {
	vault, secrets := newVault(t)
	pairVault(t, vault, newIssuer())
	for name := range secrets.values {
		secrets.values[name] = []byte("{")
	}
	if _, err := vault.Load(); !errors.Is(err, ErrDamaged) || errors.Is(err, ErrUnpaired) {
		t.Fatalf("loaded with %v", err)
	}
}

func TestAnOldPairingCannotOverwriteANewOne(t *testing.T) {
	vault, _ := newVault(t)
	oldIssuer := newIssuer()
	old := pairVault(t, vault, oldIssuer)
	current := pairVault(t, vault, newIssuer())
	if err := old.Access.Remove(oldIssuer.Key, time.Now()); !errors.Is(err, ErrSuperseded) {
		t.Fatalf("saved over the new pairing: %v", err)
	}
	if load(t, vault).ID != current.ID {
		t.Fatal("the new pairing was lost")
	}
	if err := vault.Forget(); err != nil {
		t.Fatal(err)
	}
	if err := current.Access.Add(newIssuer()); !errors.Is(err, ErrUnpaired) {
		t.Fatalf("a removed pairing came back: %v", err)
	}
}

func TestPendingServerLastsUntilPaired(t *testing.T) {
	const next = "https://next.example.com"
	vault, _ := newVault(t)
	expect := func(want string) {
		t.Helper()
		if got, err := vault.PendingServer(); err != nil || got != want {
			t.Fatalf("remembers %q, %v", got, err)
		}
	}
	remember := func() {
		t.Helper()
		if err := vault.SetPendingServer(next); err != nil {
			t.Fatal(err)
		}
		expect(next)
	}
	remember()
	if _, err := vault.Load(); !errors.Is(err, ErrUnpaired) {
		t.Fatalf("a pending server counts as paired: %v", err)
	}
	machine := pairVault(t, vault, newIssuer())
	expect("")
	remember()
	if err := machine.Access.Add(newIssuer()); err != nil {
		t.Fatal(err)
	}
	expect("")
	if kept := load(t, vault); kept.Server != testServer || kept.ID != machine.ID {
		t.Fatalf("moved to %s", kept.Server)
	}
}

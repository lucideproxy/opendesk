package platform_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/pairing"
	"github.com/lucideproxy/opendesk/host/internal/platform"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

func TestLinuxPairingPersistsWithoutADisplay(t *testing.T) {
	t.Setenv("DISPLAY", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	folder := config.Folder(filepath.Join(t.TempDir(), "custom"))
	open := func(path config.Folder) *pairing.Vault {
		t.Helper()
		secrets, err := platform.New().Keystore()
		if err != nil {
			t.Fatal(err)
		}
		return pairing.NewVault(path, secrets)
	}
	vault := open(folder)
	candidate, err := vault.NewCandidate("Linux", protocol.Platform(platform.New().Name()))
	if err != nil {
		t.Fatal(err)
	}
	owner := trust.Issuer{Key: trust.NewSigningKey().PublicKey(), Kind: protocol.IssuerDevice}
	machine, err := vault.Adopt(candidate, "https://desk.example.com", owner)
	if err != nil {
		t.Fatal(err)
	}
	again, err := open(folder).Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := again.Access.Find(owner.Key); !ok || again.ID != machine.ID || again.Key.PublicKey() != machine.Key.PublicKey() {
		t.Fatal("the machine or trusted issuer changed")
	}
	if _, err := open(config.Folder(t.TempDir())).Load(); !errors.Is(err, pairing.ErrUnpaired) {
		t.Fatalf("second folder: %v", err)
	}
	if err := open(folder).Reset(); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Load(); !errors.Is(err, pairing.ErrUnpaired) {
		t.Fatalf("reset: %v", err)
	}
}

func TestLinuxRejectsUnsupportedDisplays(t *testing.T) {
	system := platform.New()
	for _, test := range []struct{ display, session, wayland string }{
		{":0", "wayland", ""}, {":0", "x11", "wayland-1"}, {"", "tty", ""}, {"localhost:0", "x11", ""},
		{":0.1", "x11", ""}, {":0+20,10", "x11", ""}, {"-help", "x11", ""},
	} {
		t.Setenv("DISPLAY", test.display)
		t.Setenv("XDG_SESSION_TYPE", test.session)
		t.Setenv("WAYLAND_DISPLAY", test.wayland)
		if _, err := system.ScreenSource(); !errors.Is(err, errors.ErrUnsupported) {
			t.Fatalf("screen accepted %v: %v", test, err)
		}
		if _, err := system.Cursor(); !errors.Is(err, cursor.ErrUnavailable) {
			t.Fatalf("cursor accepted %v: %v", test, err)
		}
		if _, err := system.Injector(); !errors.Is(err, errors.ErrUnsupported) {
			t.Fatalf("input accepted %v: %v", test, err)
		}
	}
}

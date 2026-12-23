//go:build darwin

package darwin

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/keystore"
)

func newThrowawayStore(t *testing.T, names ...string) *Store {
	t.Helper()
	store, err := New("dev.dididesk.test." + rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, name := range names {
			if err := store.Delete(name); err != nil {
				t.Errorf("leftover keychain item in %s: %v", store.service, err)
			}
		}
	})
	return store
}

func expect(t *testing.T, store *Store, name string, want []byte) {
	t.Helper()
	got, err := store.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("read %x, want %x", got, want)
	}
}

func set(t *testing.T, store *Store, name string, value []byte) {
	t.Helper()
	if err := store.Set(name, value); err != nil {
		t.Fatal(err)
	}
}

func TestMissingSecretIsNotFound(t *testing.T) {
	store := newThrowawayStore(t)
	if _, err := store.Get("host-key"); !errors.Is(err, keystore.ErrNotFound) {
		t.Errorf("error %v", err)
	}
}

func TestSetThenGetAndOverwrite(t *testing.T) {
	store := newThrowawayStore(t, "host-key")
	binary := []byte{0, 1, 2, 0, 255, 0}
	set(t, store, "host-key", binary)
	expect(t, store, "host-key", binary)
	set(t, store, "host-key", []byte("a longer replacement value"))
	expect(t, store, "host-key", []byte("a longer replacement value"))
}

func TestAnEmptyValueReplacesTheOldOne(t *testing.T) {
	store := newThrowawayStore(t, "host-key")
	set(t, store, "host-key", []byte("secret"))
	set(t, store, "host-key", nil)
	expect(t, store, "host-key", nil)
	set(t, store, "host-key", []byte("again"))
	expect(t, store, "host-key", []byte("again"))
}

func TestDeleteRemovesOnlyThatSecret(t *testing.T) {
	store := newThrowawayStore(t, "first", "second")
	set(t, store, "first", []byte("1"))
	set(t, store, "second", []byte("2"))
	if err := store.Delete("first"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("first"); !errors.Is(err, keystore.ErrNotFound) {
		t.Errorf("error %v", err)
	}
	expect(t, store, "second", []byte("2"))
	if err := store.Delete("first"); err != nil {
		t.Errorf("deleting twice: %v", err)
	}
}

const otherBuildService = "DIDIDESK_KEYSTORE_OTHER_BUILD"

func TestSaveAsAnotherBuild(t *testing.T) {
	service := os.Getenv(otherBuildService)
	if service == "" {
		t.Skip("only runs inside a copy of this test")
	}
	store, err := New(service)
	if err != nil {
		t.Fatal(err)
	}
	set(t, store, "host-key", []byte("theirs"))
}

func TestASecretOfAnotherBuildCanOnlyBeDeleted(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	run := func(command *exec.Cmd) {
		t.Helper()
		command.Dir = folder
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
	}
	store := newThrowawayStore(t, "host-key")
	t.Setenv(otherBuildService, store.service)
	t.Setenv("PROGRAM", self)
	run(exec.CommandContext(t.Context(), "sh", "-c",
		`cp "$PROGRAM" other && codesign --force --sign - --identifier dev.dididesk.test.other other`))
	run(exec.CommandContext(t.Context(), "./other", "-test.run", "^TestSaveAsAnotherBuild$"))

	if _, err := store.Get("host-key"); !errors.Is(err, keystore.ErrOtherBuild) {
		t.Errorf("reading: %v", err)
	}
	if err := store.Delete("host-key"); err != nil {
		t.Fatal(err)
	}
	set(t, store, "host-key", []byte("ours"))
	expect(t, store, "host-key", []byte("ours"))
}

func TestServicesDoNotSeeEachOther(t *testing.T) {
	first := newThrowawayStore(t, "host-key")
	second := newThrowawayStore(t, "host-key")
	set(t, first, "host-key", []byte("first"))
	if _, err := second.Get("host-key"); !errors.Is(err, keystore.ErrNotFound) {
		t.Errorf("error %v", err)
	}
	set(t, second, "host-key", []byte("second"))
	expect(t, first, "host-key", []byte("first"))
}

func TestEmptyNamesAreRefused(t *testing.T) {
	store := newThrowawayStore(t)
	if _, err := New(""); err == nil {
		t.Error("accepted an empty service")
	}
	if store.Set("", []byte("x")) == nil || store.Delete("") == nil {
		t.Error("accepted an empty name")
	}
}

func TestTheKeychainMayNotPrompt(t *testing.T) {
	newThrowawayStore(t)
	allowed, err := interactionAllowed()
	if err != nil {
		t.Fatal(err)
	}
	if allowed {
		t.Error("keychain calls may still show prompts")
	}
}

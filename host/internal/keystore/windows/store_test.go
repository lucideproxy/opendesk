//go:build windows

package windows

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/keystore"
)

const name = "host.0123456789abcdef"

func newStore(t *testing.T) *Store {
	t.Helper()
	return New(filepath.Join(t.TempDir(), "Secrets"))
}

func TestSecretsSurviveAnotherStoreAndAreReplaced(t *testing.T) {
	store := newStore(t)
	for _, value := range [][]byte{[]byte("first"), bytes.Repeat([]byte("long"), 4096), {}, []byte("last")} {
		if err := store.Set(name, value); err != nil {
			t.Fatal(err)
		}
		read, err := New(store.folder).Get(name)
		if err != nil || !bytes.Equal(read, value) {
			t.Fatalf("saved %d bytes, read %d: %v", len(value), len(read), err)
		}
	}
}

func TestSecretsAreEncryptedOnDisk(t *testing.T) {
	store := newStore(t)
	secret := []byte("the key to this computer")
	if err := store.Set(name, secret); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(store.folder)
	if err != nil || len(files) != 1 {
		t.Fatalf("got %d files: %v", len(files), err)
	}
	data, err := os.ReadFile(filepath.Join(store.folder, files[0].Name()))
	if err != nil || bytes.Contains(data, secret) {
		t.Fatalf("the secret is readable: %v", err)
	}
}

func TestOnlyAMissingSecretCountsAsNotFound(t *testing.T) {
	store := newStore(t)
	if _, err := store.Get(name); !errors.Is(err, keystore.ErrNotFound) {
		t.Fatalf("missing secret: %v", err)
	}
	if err := store.Set(name, []byte("value")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.folder, name)
	sealed, err := config.ReadBytes(path)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(store.folder, "host.other")
	for label, content := range map[string][]byte{
		"empty": {}, "cut short": sealed[:len(sealed)/2], "someone else's": bytes.Repeat([]byte{7}, 200),
	} {
		if err := config.WriteBytes(path, content); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Get(name); !errors.Is(err, keystore.ErrUnreadable) {
			t.Errorf("%s: %v", label, err)
		}
	}
	if err := config.WriteBytes(other, sealed); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("host.other"); !errors.Is(err, keystore.ErrUnreadable) {
		t.Errorf("a secret opened under another name: %v", err)
	}
}

func TestDeletingTwiceIsFine(t *testing.T) {
	store := newStore(t)
	if err := store.Set(name, []byte("value")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.Delete(name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Get(name); !errors.Is(err, keystore.ErrNotFound) {
		t.Fatalf("still there: %v", err)
	}
}

func TestNamesStayInsideTheFolder(t *testing.T) {
	store := newStore(t)
	for _, bad := range []string{"", ".", "..", `..\host`, "../host", `C:\host`, "a/b", "NUL"} {
		if err := store.Set(bad, []byte("value")); err == nil {
			t.Errorf("saved a secret as %q", bad)
		}
	}
}

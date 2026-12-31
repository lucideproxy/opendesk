package linux

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/keystore"
)

const record = "host.0123456789abcdef"

func TestPersistenceAndPermissions(t *testing.T) {
	account := t.TempDir()
	store := New(account)
	if _, err := store.Get(record); !errors.Is(err, keystore.ErrNotFound) {
		t.Fatalf("missing record: %v", err)
	}
	for _, data := range [][]byte{[]byte("first"), bytes.Repeat([]byte("second"), 512)} {
		if err := store.Set(record, data); err != nil {
			t.Fatal(err)
		}
		got, err := New(account).Get(record)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("read %d bytes, want %d: %v", len(got), len(data), err)
		}
	}
	for name, mode := range map[string]os.FileMode{"OpenDesk": 0o700, "OpenDesk/Secrets": 0o700, "OpenDesk/Secrets/" + record: 0o600} {
		info, err := os.Lstat(filepath.Join(account, name))
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("wrong permissions on %s: %v, %v", name, info, err)
		}
	}
	for range 2 {
		if err := store.Delete(record); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Get(record); !errors.Is(err, keystore.ErrNotFound) {
		t.Fatalf("deleted record: %v", err)
	}
}

func expose(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return os.Chmod(path, info.Mode().Perm()|0o004)
}

func TestUnsafeRecordsNeverCountAsMissing(t *testing.T) {
	for name, alter := range map[string]func(string) error{
		"file":      expose,
		"folder":    func(path string) error { return expose(filepath.Dir(path)) },
		"hard link": func(path string) error { return os.Link(path, path+".other") },
		"symbolic link": func(path string) error {
			if err := os.Remove(path); err != nil {
				return err
			}
			return os.Symlink(path+".missing", path)
		},
		"linked folder": func(path string) error {
			dir := filepath.Dir(path)
			if err := os.Rename(dir, dir+".other"); err != nil {
				return err
			}
			return os.Symlink(dir+".other", dir)
		},
	} {
		t.Run(name, func(t *testing.T) {
			store := New(t.TempDir())
			if err := store.Set(record, []byte("saved")); err != nil {
				t.Fatal(err)
			}
			if err := alter(filepath.Join(store.account, "OpenDesk", "Secrets", record)); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Get(record); err == nil || errors.Is(err, keystore.ErrNotFound) {
				t.Fatalf("opened an unsafe record: %v", err)
			}
			if err := store.Set(record, []byte("replacement")); err == nil {
				t.Fatal("overwrote an unsafe record")
			}
			if err := store.Delete(record); err == nil {
				t.Fatal("deleted an unsafe record")
			}
		})
	}
}

func TestRecordNames(t *testing.T) {
	store := New(t.TempDir())
	for _, name := range []string{"", ".", "..", "../escape", "folder/name", "/absolute"} {
		if err := store.Set(name, []byte("data")); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
}

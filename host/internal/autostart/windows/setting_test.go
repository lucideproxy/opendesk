//go:build windows

package windows

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows/registry"
)

const testRoot = `Software\OpenDesk\Tests`

func newSetting(t *testing.T) *Setting {
	t.Helper()
	root, _, err := registry.CreateKey(registry.CURRENT_USER, testRoot, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, path := range []string{programsKey, decisionsKey} {
			if err := registry.DeleteKey(root, path); err != nil && !errors.Is(err, registry.ErrNotExist) {
				t.Error(err)
			}
		}
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	setting := New(`C:\Users\Zoë Müller\AppData\Local\Programs\OpenDesk\OpenDesk.exe`)
	setting.root = root
	return setting
}

func expect(t *testing.T, setting *Setting, want bool) {
	t.Helper()
	if enabled, err := setting.Enabled(); err != nil || enabled != want {
		t.Fatalf("enabled %v, want %v: %v", enabled, want, err)
	}
}

func set(t *testing.T, setting *Setting, enabled bool) {
	t.Helper()
	if err := setting.SetEnabled(enabled); err != nil {
		t.Fatal(err)
	}
}

func TestTurningItOnAndOff(t *testing.T) {
	setting := newSetting(t)
	expect(t, setting, false)
	set(t, setting, false)
	for range 2 {
		set(t, setting, true)
		expect(t, setting, true)
	}
	set(t, setting, false)
	expect(t, setting, false)
}

func TestTheCommandIsQuotedAndSaysItIsALogin(t *testing.T) {
	setting := newSetting(t)
	set(t, setting, true)
	key, err := registry.OpenKey(setting.root, programsKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = key.Close() }()
	command, _, err := key.GetStringValue(entry)
	want := `"C:\Users\Zoë Müller\AppData\Local\Programs\OpenDesk\OpenDesk.exe" --at-login`
	if err != nil || command != want {
		t.Fatalf("saved %s: %v", command, err)
	}
	if !StartedAtLogin([]string{"--at-login"}) || StartedAtLogin(nil) {
		t.Fatal("a start at login isn't recognised")
	}
}

func TestACopyInAnotherFolderIsNotEnabled(t *testing.T) {
	setting := newSetting(t)
	set(t, setting, true)
	moved := New(`D:\OpenDesk.exe`)
	moved.root = setting.root
	expect(t, moved, false)
	set(t, moved, true)
	expect(t, moved, true)
	expect(t, setting, false)
}

func TestAChoiceInTaskManagerCounts(t *testing.T) {
	setting := newSetting(t)
	set(t, setting, true)
	decide := func(first byte) {
		key, _, err := registry.CreateKey(setting.root, decisionsKey, registry.SET_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(key.SetBinaryValue(entry, append([]byte{first}, make([]byte, 11)...)), key.Close()); err != nil {
			t.Fatal(err)
		}
	}
	decide(3)
	expect(t, setting, false)
	decide(2)
	expect(t, setting, true)
	decide(3)
	set(t, setting, true)
	expect(t, setting, true)
}

package updates

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestUpdateCommandRunsOnlyTheInstaller(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Zoë's & 100% (updates)")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "OpenDesk-1.2.3-rc.1-windows-setup.exe")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd, err := updateCommand(path)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Path != path || !slices.Equal(cmd.Args, []string{path, "/S", "/UPDATE"}) || cmd.Cancel != nil {
		t.Fatalf("wrong installer handoff: %+v", cmd)
	}
}

func TestRejectInvalidWindowsUpdate(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "OpenDesk-1.2.3-windows-setup.exe")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{directory, filepath.Base(directory), directory + ".cmd", filepath.Join(directory, filepath.Base(directory))} {
		if _, err := updateCommand(path); err == nil {
			t.Errorf("accepted %s", path)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Install(ctx, directory); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled update: %v", err)
	}
}

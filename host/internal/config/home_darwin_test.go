package config

import (
	"strings"
	"testing"
)

func TestHomeComesFromTheAccount(t *testing.T) {
	planted := t.TempDir()
	t.Setenv("HOME", planted)
	home, err := AccountHome()
	if err != nil || home == planted {
		t.Fatalf("home is %s, %v", home, err)
	}
	folder := Folder(planted)
	for _, path := range []func() (string, error){folder.LogPath, folder.CrashPath} {
		if path, err := path(); err != nil || !strings.HasPrefix(path, home) {
			t.Fatalf("logs to %s, %v", path, err)
		}
	}
}

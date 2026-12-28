package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAFileThatIsBrieflyInUseIsStillReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host.json")
	if err := WriteBytes(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(4*replacePause, func() { _ = reader.Close() })
	if err := WriteBytes(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "new" {
		t.Fatalf("read %q, %v", data, err)
	}
}

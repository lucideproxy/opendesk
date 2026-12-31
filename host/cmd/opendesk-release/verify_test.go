package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyChecksEveryFile(t *testing.T) {
	key, public := newKey(t)
	directory := releaseFolder(t, required...)
	publicPath := filepath.Join(directory, "key.pub")
	if err := os.WriteFile(publicPath, []byte(base64.StdEncoding.EncodeToString(public)), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, log := command("sign", "-key", key, "-dir", directory, "-version", "0.1.0"); code != 0 {
		t.Fatal(log)
	}
	check := func(success bool) {
		t.Helper()
		if code, _, log := command("verify", "-public", publicPath, "-dir", directory); (code == 0) != success {
			t.Fatalf("verify exited %d: %s", code, log)
		}
	}
	check(true)
	if err := os.WriteFile(filepath.Join(directory, required[0]), []byte("different bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(false)
	if err := os.Remove(filepath.Join(directory, required[0])); err != nil {
		t.Fatal(err)
	}
	check(false)
}

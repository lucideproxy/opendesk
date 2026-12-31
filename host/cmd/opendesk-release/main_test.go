package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/updates/manifest"
)

var required = []string{"OpenDesk-0.1.0-windows-setup.exe", "OpenDesk-0.1.0-arm64.zip", "OpenDesk-0.1.0-amd64.zip"}

func command(arguments ...string) (code int, output, notes string) {
	var stdout, stderr bytes.Buffer
	code = start(arguments, &stdout, log.New(&stderr, "", 0))
	return code, stdout.String(), stderr.String()
}

func newKey(t *testing.T) (path string, public ed25519.PublicKey) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "update.pem")
	code, output, log := command("keygen", "-out", path)
	if code != 0 || log != "" {
		t.Fatalf("keygen exited %d: %s", code, log)
	}
	public, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(output, "\n"))
	if err != nil || len(public) != ed25519.PublicKeySize {
		t.Fatalf("keygen printed %q", output)
	}
	return path, public
}

func releaseFolder(t *testing.T, names ...string) string {
	t.Helper()
	directory := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func TestKeygenKeepsAnExistingKey(t *testing.T) {
	path, _ := newKey(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("key has mode %v, %v", info.Mode(), err)
	}
	if code, output, _ := command("keygen", "-out", path); code != 1 || output != "" {
		t.Errorf("second keygen exited %d and printed %q", code, output)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Errorf("the key changed: %v", err)
	}
}

func TestSignWritesAManifestTheKeyOpens(t *testing.T) {
	path, public := newKey(t)
	linux := "opendesk-host-0.1.0-linux-arm64.tar.gz"
	names := append([]string{linux, "opendesk-server-0.1.0.zip", "OpenDesk-0.1.0-arm64.dmg", "OpenDesk-0.1.0-amd64-unsigned.dmg"}, required...)
	directory := releaseFolder(t, append([]string{"OpenDesk-0.0.9-arm64.dmg", "OpenDesk-0.0.9-arm64.zip"}, names...)...)
	code, output, log := command("sign", "-key", path, "-version", "0.1.0", "-dir", directory)
	if code != 0 {
		t.Fatalf("sign exited %d: %s", code, log)
	}
	if output != base64.StdEncoding.EncodeToString(public)+"\n" {
		t.Errorf("sign printed %q", output)
	}
	if !strings.Contains(log, "skipped opendesk-host-0.1.0-linux-amd64.tar.gz") {
		t.Errorf("sign did not mention the missing archive: %s", log)
	}
	signed, err := os.ReadFile(filepath.Join(directory, manifest.FileName))
	if err != nil {
		t.Fatal(err)
	}
	opened, err := manifest.Open(signed, public)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Version != "0.1.0" || len(opened.Files) != len(names) {
		t.Errorf("signed %+v", opened)
	}
	for _, name := range names {
		if opened.Files[name].Size != int64(len(name)) {
			t.Errorf("%s: signed %+v", name, opened.Files[name])
		}
	}
}

func TestSignRefusesIncompleteReleases(t *testing.T) {
	path, _ := newKey(t)
	expectRefusal := func(directory, version string) {
		t.Helper()
		if code, output, _ := command("sign", "-key", path, "-version", version, "-dir", directory); code != 1 || output != "" {
			t.Errorf("sign exited %d and printed %q", code, output)
		}
		if _, err := os.Stat(filepath.Join(directory, manifest.FileName)); !os.IsNotExist(err) {
			t.Errorf("wrote a manifest: %v", err)
		}
	}
	for index := range required {
		names := append(append([]string{}, required[:index]...), required[index+1:]...)
		expectRefusal(releaseFolder(t, names...), "0.1.0")
	}
	expectRefusal(releaseFolder(t, required...), "0.1.0-rc.1")
	expectRefusal(releaseFolder(t, required...), "0.2.0")

	empty := releaseFolder(t, required...)
	if err := os.WriteFile(filepath.Join(empty, required[0]), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	expectRefusal(empty, "0.1.0")

	folder := releaseFolder(t, required[1:]...)
	if err := os.Mkdir(filepath.Join(folder, required[0]), 0o700); err != nil {
		t.Fatal(err)
	}
	expectRefusal(folder, "0.1.0")
}

func TestErrorsNeverRepeatTheKey(t *testing.T) {
	path, _ := newKey(t)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	secret := strings.Split(string(content), "\n")[1]
	directory := releaseFolder(t, required...)
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(root.Name(), "broken.pem")
	relabelled := bytes.ReplaceAll(content, []byte("PRIVATE"), []byte("PUBLIC"))
	if err := errors.Join(root.WriteFile("broken.pem", relabelled, 0o600), root.Close()); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{string(content), secret, broken} {
		code, output, log := command("sign", "-key", key, "-version", "0.1.0", "-dir", directory)
		if code != 1 || strings.Contains(output+log, secret) {
			t.Errorf("sign exited %d: %s%s", code, output, log)
		}
	}
}

func TestUnknownArgumentsShowUsage(t *testing.T) {
	for _, arguments := range [][]string{
		nil, {"publish"}, {"keygen"}, {"keygen", "-out", "a", "b"}, {"keygen", "-force"}, {"sign", "-key", "a"},
	} {
		if code, output, log := command(arguments...); code != 2 || output != "" || !strings.HasPrefix(log, "usage:") {
			t.Errorf("%v exited %d: %s%s", arguments, code, output, log)
		}
	}
}

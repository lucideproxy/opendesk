package main

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/app"
)

const probeVariable = "OPENDESK_BUNDLE_PROBE"

func TestMain(m *testing.M) {
	if os.Getenv(probeVariable) == "" {
		os.Exit(m.Run())
	}
	os.Exit(start(os.Args[1:]))
}

func probe(t *testing.T, folder string, arguments ...string) (stdout, stderr string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), "./opendesk-host")
	command.Dir, command.Args = folder, append(command.Args, arguments...)
	command.Env = append(os.Environ(), probeVariable+"=1")
	var output, problems bytes.Buffer
	command.Stdout, command.Stderr = &output, &problems
	var exit *exec.ExitError
	if err := command.Run(); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return output.String(), problems.String()
}

func emptyFolder(t *testing.T, parts ...string) string {
	t.Helper()
	folder := filepath.Join(parts...)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	return folder
}

func copyProgram(t *testing.T, folder string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "cp")
	command.Args = append(command.Args, self, filepath.Join(folder, "opendesk-host"))
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}

func signAsApp(t *testing.T, folder string) {
	t.Helper()
	command := exec.CommandContext(t.Context(),
		"codesign", "--force", "--sign", "-", "--identifier", "dev.opendesk.host", "./opendesk-host")
	command.Dir = folder
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}

func TestOnlyABinaryOutsideTheAppTakesOptions(t *testing.T) {
	root := t.TempDir()
	plain, linked := emptyFolder(t, root, "plain"), emptyFolder(t, root, "linked")
	copied, hardLinked := emptyFolder(t, root, "copied"), emptyFolder(t, root, "hard-linked")
	bundled := emptyFolder(t, root, "OpenDesk.app", "Contents", "MacOS")
	for _, folder := range []string{plain, bundled, copied} {
		copyProgram(t, folder)
	}
	signAsApp(t, copied)
	if err := errors.Join(
		os.Symlink(filepath.Join(bundled, "opendesk-host"), filepath.Join(linked, "opendesk-host")),
		os.Link(filepath.Join(copied, "opendesk-host"), filepath.Join(hardLinked, "opendesk-host")),
	); err != nil {
		t.Fatal(err)
	}
	const unusable = "--server=ftp://evil.example.com"
	for _, item := range []struct {
		name, folder string
		isApp        bool
	}{
		{"a go build", plain, false},
		{"the app", bundled, true},
		{"a link to the app", linked, true},
		{"a copy of the app's binary", copied, true},
		{"a hard link to the app's binary", hardLinked, true},
	} {
		for _, arguments := range [][]string{{"--headless", unusable}, {"pair", unusable}, {"--config-dir", root, unusable}} {
			stdout, stderr := probe(t, item.folder, arguments...)
			if refused := strings.Contains(stderr, errAppTakesNoArg.Error()); refused != item.isApp || stdout != "" {
				t.Errorf("%s with %q: %s%s", item.name, arguments, stdout, stderr)
			}
		}
	}
	if stdout, _ := probe(t, bundled, "--version"); !strings.HasPrefix(stdout, "opendesk-host ") {
		t.Errorf("the version is %q", stdout)
	}
}

func TestTheAppTakesNoOverrides(t *testing.T) {
	planted := t.TempDir()
	t.Setenv("HOME", planted)
	parsed, err := parseForApp(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	options := parsed.options
	if !options.MenuOnly || options.Headless || options.Server != "" || options.Source != app.SourceScreen ||
		options.Input != app.InputNative || strings.HasPrefix(string(options.Folder), planted) {
		t.Fatalf("parsed %+v", parsed)
	}
	for _, arguments := range []string{
		"run", "status", "reset", "pair", "--headless", "--log-level debug", "--help --headless", "-psn_0_1", "--source=pattern",
	} {
		if _, err := parseForApp(strings.Fields(arguments), io.Discard); !errors.Is(err, errAppTakesNoArg) {
			t.Errorf("%q: %v", arguments, err)
		}
	}
	var help bytes.Buffer
	if _, err := parseForApp([]string{"--help"}, &help); !errors.Is(err, flag.ErrHelp) || !strings.Contains(help.String(), "takes no commands") {
		t.Errorf("help is %q, %v", help.String(), err)
	}
	if err := pinHome(); err != nil || os.Getenv("HOME") == planted {
		t.Errorf("home stayed %s, %v", os.Getenv("HOME"), err)
	}
}

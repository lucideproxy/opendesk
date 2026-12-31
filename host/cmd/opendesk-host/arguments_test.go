package main

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/app"
)

func TestPatternOnlyInjectsWhenExplicit(t *testing.T) {
	for _, input := range []string{"", "native", "log", "none"} {
		args := []string{"--source", "pattern", "--config-dir", t.TempDir()}
		want := app.InputNone
		if input != "" {
			args, want = append(args, "--input", input), app.InputKind(input)
		}
		got, err := parse(args, io.Discard)
		if err != nil || got.options.Input != want {
			t.Fatalf("input %q: got %q, want %q, error %v", input, got.options.Input, want, err)
		}
	}
}

func TestNoArgumentsRunTheApp(t *testing.T) {
	parsed, err := parse(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	options := parsed.options
	if parsed.command != commandRun || options.Headless || options.MatchDisplay || !options.StartAtLogin ||
		options.Source != app.SourceScreen || options.Input != app.InputNative || options.Name == "" {
		t.Fatalf("parsed %+v", parsed)
	}
	if !filepath.IsAbs(string(options.Folder)) {
		t.Fatalf("the config folder %s depends on the working directory", options.Folder)
	}
}

func TestTheAppStartsAtLogin(t *testing.T) {
	parsed, err := parseForApp([]string{"--at-login"}, io.Discard)
	if err != nil || !parsed.options.MenuOnly || !parsed.options.StartAtLogin {
		t.Fatalf("parsed %+v, %v", parsed, err)
	}
	refused, err := parseForApp([]string{"--at-login", "--headless"}, io.Discard)
	if !errors.Is(err, errAppTakesNoArg) || !refused.options.MenuOnly {
		t.Fatalf("parsed %+v, %v", refused, err)
	}
}

func TestFlagsAreRead(t *testing.T) {
	folder := t.TempDir()
	parsed, err := parse([]string{
		"pair", "--server", "https://Desk.example.com/", "--config-dir", folder, "--source", "pattern",
		"--input", "log", "--name", "Büro", "--headless", "--log-level", "debug",
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := app.Options{
		Folder: parsed.options.Folder, Server: "https://desk.example.com", Name: "Büro",
		Source: app.SourcePattern, Input: app.InputLog, Sound: app.SoundOff, Headless: true,
	}
	if parsed.command != commandPair || parsed.logLevel != slog.LevelDebug || parsed.options != want ||
		string(want.Folder) != folder {
		t.Fatalf("parsed %+v", parsed)
	}
}

func TestMatchingTheDisplayIsAskedForExplicitly(t *testing.T) {
	parsed, err := parse([]string{"--headless", "--match-display"}, io.Discard)
	if err != nil || !parsed.options.MatchDisplay || !parsed.options.Headless {
		t.Fatalf("parsed %+v, %v", parsed, err)
	}
	if _, err := parse([]string{"--match-display", "--source", "pattern"}, io.Discard); !errors.Is(err, errNothingToMatch) {
		t.Errorf("a test pattern has no display to match, but got %v", err)
	}
	if _, err := parseForApp([]string{"--match-display"}, io.Discard); !errors.Is(err, errAppTakesNoArg) {
		t.Errorf("the app took an option: %v", err)
	}
}

func TestBadArgumentsAreRefused(t *testing.T) {
	for _, arguments := range []string{
		"start", "run extra", "--source camera", "--input mouse", "--server desk.example.com", "--name=", "--log-level loud",
		"--unknown",
	} {
		if parsed, err := parse(strings.Fields(arguments), io.Discard); err == nil {
			t.Errorf("%q parsed to %+v", arguments, parsed)
		}
	}
}

func TestSoundIsSharedOnlyWhenAskedFor(t *testing.T) {
	for arguments, want := range map[string]app.SoundKind{
		"": app.SoundOff, "--sound off": app.SoundOff, "--sound system": app.SoundSystem, "--sound tone": app.SoundTone,
	} {
		if parsed, err := parse(strings.Fields(arguments), io.Discard); err != nil || parsed.options.Sound != want {
			t.Errorf("%q parsed to %+v, %v", arguments, parsed, err)
		}
	}
	for _, unknown := range []string{"microphone", ""} {
		if parsed, err := parse([]string{"--sound", unknown}, io.Discard); err == nil {
			t.Errorf("%q parsed to %+v", unknown, parsed)
		}
	}
	if parsed, err := parseForApp(nil, io.Discard); err != nil || parsed.options.Sound != app.SoundAsSaved {
		t.Errorf("the app parsed %+v, %v", parsed, err)
	}
	if _, err := parseForApp([]string{"--sound", "system"}, io.Discard); !errors.Is(err, errAppTakesNoArg) {
		t.Errorf("another program turned on the sound of the app: %v", err)
	}
}

func TestHelpDocumentsTheOutput(t *testing.T) {
	var output bytes.Buffer
	if _, err := parse([]string{"--help"}, &output); !errors.Is(err, flag.ErrHelp) {
		t.Fatal(err)
	}
	for _, text := range []string{"OPENDESK_PAIRING_CODE", "OPENDESK_NOTICE", "made up", "input.jsonl", "-headless", "-match-display"} {
		if !strings.Contains(output.String(), text) {
			t.Errorf("help lacks %s", text)
		}
	}
}

func TestAReleaseReportsItsOwnVersion(t *testing.T) {
	built := version()
	t.Cleanup(func() { release = "" })
	release = "1.2.3-rc.1"
	if version() != release || built == release {
		t.Fatalf("version %q, and %q without a release", version(), built)
	}
}

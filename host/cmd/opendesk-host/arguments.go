package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"

	"github.com/lucideproxy/opendesk/host/internal/app"
	"github.com/lucideproxy/opendesk/host/internal/autostart"
	"github.com/lucideproxy/opendesk/host/internal/config"
)

type command string

const (
	commandRun    command = "run"
	commandPair   command = "pair"
	commandStatus command = "status"
	commandReset  command = "reset"
)

var commands = []command{commandRun, commandPair, commandStatus, commandReset}

const appHelp = `OpenDesk is used from its window and icon and takes no commands or options, because another
program could use them to borrow its permissions.
To use the command line, build it yourself: go build ./cmd/opendesk-host
`

const help = `usage: opendesk-host [run|pair|status|reset] [flags]

  run      share this computer, and pair it first if needed (the default)
  pair     pair with a server, replacing the current pairing, then exit
  status   show the pairing and who has access, then exit
  reset    forget the pairing, then exit

With --headless, and for pair, status and reset, stdout has one NAME=value per line:

  OPENDESK_STATUS         unpaired, offline, ready or connected
  OPENDESK_SIGN_IN_URL    open privately in a browser to sign in and add this computer
  OPENDESK_PAIRING_CODE   pair command only: use with a project integration
  OPENDESK_NOTICE         someone got access
  OPENDESK_PROBLEM        what went wrong
  OPENDESK_RUNNING        status: yes or no
  OPENDESK_PAIRED         status, pair and reset: yes or no
  OPENDESK_MACHINE_ID, OPENDESK_NAME, OPENDESK_SERVER
  OPENDESK_ACCESS         one line per key: its fingerprint, then its name

Logs go to stderr, and without --headless also to a log file.

--source pattern shows moving test video instead of the screen. Its cursor is made up too:
it has two shapes, follows positions received with --input log, and switches shape on
every button press, so the real mouse is never read.

--match-display makes the shared screen fit the viewer for as long as the host runs, without
changing the saved setting. A Mac shares a separate virtual monitor. A Windows PC switches its
main display to the closest resolution it supports at the same refresh rate, which is also what
anyone in front of it sees, and switches back 15 seconds after the viewer leaves.

--input log writes every input event as a line of JSON to input.jsonl in the config
folder instead of using the mouse and keyboard.

--sound system lets a viewer listen to what this computer plays, never to its microphone. It is
captured only while they have the sound turned on. A Mac needs the Screen Recording permission
for it. --sound tone plays a made up tone instead. Without the flag there is no sound, whatever
the settings of the installed app say.

flags:
`

var (
	errVersion        = errors.New("version requested")
	errNothingToMatch = errors.New("--match-display needs --source screen")
	errAppTakesNoArg  = errors.New("the OpenDesk app takes no commands or options, use its window, or build opendesk-host from source")
)

type request struct {
	command  command
	options  app.Options
	logLevel slog.Level
}

func parseForApp(arguments []string, output io.Writer) (request, error) {
	if len(arguments) == 1 {
		switch strings.TrimPrefix(arguments[0], "-") {
		case "-help", "help", "h":
			_, err := io.WriteString(output, appHelp)
			return request{}, errors.Join(flag.ErrHelp, err)
		case "-version", "version":
			return request{}, errVersion
		}
	}
	if len(arguments) > 0 && !slices.Equal(arguments, []string{autostart.LaunchFlag}) {
		return request{options: app.Options{MenuOnly: true}}, errAppTakesNoArg
	}
	parsed, err := parse(nil, output)
	parsed.options.MenuOnly, parsed.options.Sound = true, app.SoundAsSaved
	return parsed, err
}

func parse(arguments []string, output io.Writer) (request, error) {
	parsed := request{command: commandRun}
	if len(arguments) > 0 && !strings.HasPrefix(arguments[0], "-") {
		parsed.command = command(arguments[0])
		arguments = arguments[1:]
	}
	if !slices.Contains(commands, parsed.command) {
		return request{}, fmt.Errorf("unknown command %q, try --help", parsed.command)
	}
	flags := flag.NewFlagSet("opendesk-host", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.Usage = func() {
		_, _ = io.WriteString(output, help)
		flags.PrintDefaults()
	}
	server := flags.String("server", "", "server address, https unless it is this computer; needed for the first pairing without a menu")
	folder := flags.String("config-dir", "", "folder for settings, one host can run per folder")
	source := flags.String("source", string(app.SourceScreen), "what to show: screen or pattern")
	input := flags.String("input", string(app.InputNative), "where input goes: native, log or none (pattern defaults to none)")
	sound := flags.String("sound", string(app.SoundOff), "what viewers may listen to: off, system or tone")
	name := flags.String("name", app.DefaultName(), "name shown in the dashboard")
	flags.BoolVar(&parsed.options.Headless, "headless", false, "print to stdout instead of opening a window")
	flags.BoolVar(&parsed.options.MatchDisplay, "match-display", false, "make the shared screen fit the viewer")
	version := flags.Bool("version", false, "print the version")
	flags.TextVar(&parsed.logLevel, "log-level", slog.LevelInfo, "debug, info, warn or error")
	if err := flags.Parse(arguments); err != nil {
		return request{}, err
	}
	if *version {
		return request{}, errVersion
	}
	if flags.NArg() > 0 {
		return request{}, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	parsed.options.Source, parsed.options.Input = app.SourceKind(*source), app.InputKind(*input)
	if parsed.options.Source == app.SourcePattern {
		parsed.options.Input = app.InputNone
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "input" {
				parsed.options.Input = app.InputKind(*input)
			}
		})
	}
	parsed.options.Sound = app.SoundKind(*sound)
	parsed.options.Name = *name
	parsed.options.StartAtLogin = !parsed.options.Headless && *folder == ""
	return parsed, parsed.finish(*server, *folder)
}

func (r *request) finish(server, folder string) error {
	if !slices.Contains([]app.SourceKind{app.SourceScreen, app.SourcePattern}, r.options.Source) {
		return fmt.Errorf("unknown source %q, use screen or pattern", r.options.Source)
	}
	if !slices.Contains([]app.SoundKind{app.SoundOff, app.SoundSystem, app.SoundTone}, r.options.Sound) {
		return fmt.Errorf("unknown sound %q, use off, system or tone", r.options.Sound)
	}
	if !slices.Contains([]app.InputKind{app.InputNative, app.InputLog, app.InputNone}, r.options.Input) {
		return fmt.Errorf("unknown input %q, use native, log or none", r.options.Input)
	}
	if r.options.MatchDisplay && r.options.Source != app.SourceScreen {
		return errNothingToMatch
	}
	if err := app.CheckName(r.options.Name); err != nil {
		return err
	}
	if server != "" {
		origin, err := config.ParseServer(server)
		if err != nil {
			return err
		}
		r.options.Server = origin
	}
	if folder == "" {
		path, err := app.DefaultFolder()
		if err != nil {
			return err
		}
		folder = path
	}
	opened, err := config.OpenFolder(folder)
	if err != nil {
		return fmt.Errorf("find the config folder: %w", err)
	}
	r.options.Folder = opened
	return nil
}

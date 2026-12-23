package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"

	"github.com/lucideproxy/opendesk/host/internal/app"
	"github.com/lucideproxy/opendesk/host/internal/app/bundle"
	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/platform"
)

func init() { runtime.LockOSThread() }

func main() { os.Exit(start(os.Args[1:])) }

func start(arguments []string) int {
	request, err := read(arguments)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if errors.Is(err, errVersion) {
		fmt.Println("dididesk-host", version())
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "dididesk-host:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, request, platform.New()); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "dididesk-host:", err)
		return 1
	}
	return 0
}

func read(arguments []string) (request, error) {
	isApp, err := bundle.Contains()
	if err != nil {
		return request{}, err
	}
	if !isApp {
		return parse(arguments, os.Stderr)
	}
	if err := pinHome(); err != nil {
		return request{}, err
	}
	return parseForApp(arguments, os.Stderr)
}

func pinHome() error {
	home, err := config.AccountHome()
	if err != nil {
		return err
	}
	return errors.Join(os.Setenv("HOME", home), os.Unsetenv("CFFIXED_USER_HOME"))
}

func version() string {
	build, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	return build.Main.Version
}

func run(ctx context.Context, request request, system platform.Platform) (err error) {
	log, closeLog := openLog(request)
	defer func() { err = errors.Join(err, closeLog()) }()
	request.options.Log, request.options.Output = log, os.Stdout
	switch request.command {
	case commandPair:
		return app.Pair(ctx, request.options, system)
	case commandStatus:
		return app.Status(request.options, system)
	case commandReset:
		return app.Reset(request.options, system)
	default:
		return app.NewHost(request.options, system).Run(ctx)
	}
}

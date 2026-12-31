package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"

	"github.com/lucideproxy/opendesk/host/internal/app"
	"github.com/lucideproxy/opendesk/host/internal/app/bundle"
	"github.com/lucideproxy/opendesk/host/internal/platform"
)

var release string

func init() { runtime.LockOSThread() }

func main() { os.Exit(start(os.Args[1:])) }

func start(arguments []string) int {
	request, err := read(arguments)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if errors.Is(err, errVersion) {
		fmt.Println("opendesk-host", version())
		return 0
	}
	if err != nil {
		report(request, err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = run(ctx, request, platform.New())
	if err == nil || errors.Is(err, context.Canceled) || request.options.MenuOnly && handedOver(err) {
		return 0
	}
	report(request, err)
	return 1
}

func report(request request, err error) {
	fmt.Fprintln(os.Stderr, "opendesk-host:", err)
	if request.options.MenuOnly {
		showFailure(err)
	}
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

func version() string {
	if release != "" {
		return release
	}
	build, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	return build.Main.Version
}

func run(ctx context.Context, request request, system platform.Platform) (err error) {
	log, closeLog := openLog(request)
	defer func() { err = errors.Join(err, closeLog()) }()
	slog.SetDefault(log)
	request.options.Log, request.options.Output, request.options.Version = log, os.Stdout, version()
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

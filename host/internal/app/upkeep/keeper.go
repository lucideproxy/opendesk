package upkeep

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/config"
	"github.com/lucideproxy/opendesk/host/internal/tray"
)

const (
	checkInterval = 6 * time.Hour
	retryInterval = 30 * time.Minute
	quietPeriod   = time.Minute
	wishQueueSize = 16
)

var ErrInUse = errors.New("someone connected before the update could be installed")

type Release struct {
	Version  string
	Download func(context.Context) (path string, err error)
}

type Config struct {
	ConfirmInstall bool
	Version        string
	Folder         config.Folder
	Log            *slog.Logger
	Check          func(ctx context.Context, current string) (Release, error)
	Install        func(ctx context.Context, path string) error
	InUse          func() bool
	Show           func(update tray.Update, problem error)
	Quit           func()
}

type Keeper struct {
	config Config
	wishes chan func(context.Context)
	used   chan struct{}

	saved      record
	unsaved    error
	found      Release
	upToDate   bool
	waiting    bool
	installing bool
	problem    error
	running    *job
	nextCheck  <-chan time.Time
	quiet      <-chan time.Time
}

func New(config Config) *Keeper {
	return &Keeper{
		config: config, wishes: make(chan func(context.Context), wishQueueSize), used: make(chan struct{}, 1),
	}
}

func (k *Keeper) SetAutomatic(enabled bool) {
	k.ask(func(ctx context.Context) { k.setAutomatic(ctx, enabled) })
}

func (k *Keeper) Check() { k.ask(k.checkByHand) }

func (k *Keeper) Install() { k.ask(k.installByHand) }

func (k *Keeper) UseChanged() {
	select {
	case k.used <- struct{}{}:
	default:
	}
}

func (k *Keeper) ask(wish func(context.Context)) {
	select {
	case k.wishes <- wish:
	default:
		k.config.Log.Warn("ignored an update choice because the updater is busy")
	}
}

func (k *Keeper) Run(ctx context.Context) {
	defer k.abandon()
	k.load()
	if k.saved.Automatic {
		k.checkAutomatically(ctx)
	}
	for {
		k.show()
		var done <-chan result
		if k.running != nil {
			done = k.running.done
		}
		select {
		case <-ctx.Done():
			return
		case wish := <-k.wishes:
			wish(ctx)
		case <-k.used:
			k.useChanged()
		case <-k.nextCheck:
			k.checkAutomatically(ctx)
		case <-k.quiet:
			k.installWhenQuiet(ctx)
		case got := <-done:
			k.finish(ctx, got)
		}
	}
}

func (k *Keeper) setAutomatic(ctx context.Context, enabled bool) {
	k.saved.Automatic = enabled
	k.save()
	if enabled {
		k.checkAutomatically(ctx)
		return
	}
	k.nextCheck, k.quiet, k.waiting = nil, nil, false
	if k.running != nil && k.running.automatic {
		k.abandon()
	}
}

func (k *Keeper) checkByHand(ctx context.Context) {
	if k.running == nil {
		k.beginCheck(ctx, false)
	}
}

func (k *Keeper) checkAutomatically(ctx context.Context) {
	if k.running != nil {
		k.nextCheck = time.After(retryInterval)
		return
	}
	k.nextCheck = time.After(checkInterval)
	k.beginCheck(ctx, true)
}

func (k *Keeper) finishCheck(automatic bool, got result) {
	defer k.awaitQuiet()
	if got.err != nil {
		k.fail("couldn't check for updates", got.err)
		if automatic {
			k.nextCheck = time.After(retryInterval)
		}
		return
	}
	k.found, k.upToDate = got.release, got.release.Version == ""
	canAutoInstall := automatic && !k.config.ConfirmInstall && !k.upToDate
	k.waiting = canAutoInstall && k.found.Version != k.saved.Attempted
	if canAutoInstall && !k.waiting {
		k.problem = fmt.Errorf("version %s couldn't be installed automatically", k.found.Version)
	}
	if !k.upToDate {
		k.config.Log.Info("found an update", "version", k.found.Version)
	}
}

func (k *Keeper) awaitQuiet() {
	k.quiet = nil
	if k.waiting && !k.config.InUse() {
		k.quiet = time.After(quietPeriod)
	}
}

func (k *Keeper) useChanged() {
	if k.running != nil && k.running.stage == tray.UpdateDownloading && k.config.InUse() {
		k.abandon()
		k.interrupted()
	}
	k.awaitQuiet()
}

func (k *Keeper) interrupted() {
	k.config.Log.Info("put off the update because someone connected")
	if !k.waiting {
		k.problem = ErrInUse
	}
}

func (k *Keeper) installWhenQuiet(ctx context.Context) {
	if k.waiting && k.canInstall() {
		k.beginDownload(ctx, true)
	}
}

func (k *Keeper) installByHand(ctx context.Context) {
	if k.found.Version != "" && k.canInstall() {
		k.beginDownload(ctx, false)
	}
}

func (k *Keeper) canInstall() bool { return k.running == nil && !k.config.InUse() }

func (k *Keeper) finishDownload(ctx context.Context, got result) {
	if got.err != nil {
		k.giveUp(got.err)
		return
	}
	previous := k.saved.Attempted
	k.saved.Attempted = k.found.Version
	k.save()
	if k.unsaved != nil {
		k.saved.Attempted = previous
		k.waiting = false
		k.discard(got.path)
		return
	}
	k.installing = true
	k.show()
	err := k.config.Install(ctx, got.path)
	if err != nil {
		k.installing = false
		k.discard(got.path)
	}
	switch {
	case err != nil && ctx.Err() != nil:
		return
	case errors.Is(err, ErrInUse):
		k.saved.Attempted = previous
		k.save()
		k.interrupted()
		k.awaitQuiet()
		return
	}
	if err != nil {
		k.giveUp(err)
		return
	}
	k.config.Log.Info("restarting to finish the update", "version", k.found.Version)
	k.config.Quit()
	<-ctx.Done()
}

func (k *Keeper) giveUp(err error) {
	k.found, k.waiting = Release{}, false
	k.fail("the update couldn't be installed", err)
}

func (k *Keeper) fail(what string, err error) {
	k.config.Log.Warn(what, "error", err)
	k.problem = fmt.Errorf("%s: %w", what, err)
}

func (k *Keeper) discard(path string) {
	if path == "" {
		return
	}
	if err := os.RemoveAll(filepath.Dir(path)); err != nil {
		k.config.Log.Warn("could not remove a downloaded update", "error", err)
	}
}

func (k *Keeper) show() {
	problem := k.problem
	if problem == nil {
		problem = k.unsaved
	}
	k.config.Show(tray.Update{
		Offered: true, ConfirmInstall: k.config.ConfirmInstall, Automatic: k.saved.Automatic, Stage: k.stage(), Version: k.found.Version,
	}, problem)
}

func (k *Keeper) stage() tray.UpdateStage {
	switch {
	case k.installing:
		return tray.UpdateInstalling
	case k.running != nil:
		return k.running.stage
	case k.waiting:
		return tray.UpdateWaiting
	case k.found.Version != "":
		return tray.UpdateAvailable
	case k.upToDate:
		return tray.UpdateCurrent
	default:
		return tray.UpdateUnknown
	}
}

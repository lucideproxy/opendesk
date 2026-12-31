package upkeep

import (
	"context"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

type job struct {
	stage     tray.UpdateStage
	automatic bool
	cancel    context.CancelFunc
	done      chan result
}

type result struct {
	release Release
	path    string
	err     error
}

func (k *Keeper) beginCheck(ctx context.Context, automatic bool) {
	k.begin(ctx, tray.UpdateChecking, automatic, func(ctx context.Context) result {
		release, err := k.config.Check(ctx, k.config.Version)
		return result{release: release, err: err}
	})
}

func (k *Keeper) beginDownload(ctx context.Context, automatic bool) {
	download := k.found.Download
	k.begin(ctx, tray.UpdateDownloading, automatic, func(ctx context.Context) result {
		path, err := download(ctx)
		return result{path: path, err: err}
	})
}

func (k *Keeper) begin(ctx context.Context, stage tray.UpdateStage, automatic bool, run func(context.Context) result) {
	ctx, cancel := context.WithCancel(ctx)
	started := &job{stage: stage, automatic: automatic, cancel: cancel, done: make(chan result, 1)}
	go func() { started.done <- run(ctx) }()
	k.running, k.problem = started, nil
}

func (k *Keeper) finish(ctx context.Context, got result) {
	finished := k.running
	finished.cancel()
	k.running = nil
	switch {
	case ctx.Err() != nil:
		k.discard(got.path)
	case finished.stage == tray.UpdateChecking:
		k.finishCheck(finished.automatic, got)
	default:
		k.finishDownload(ctx, got)
	}
}

func (k *Keeper) abandon() {
	if k.running == nil {
		return
	}
	k.running.cancel()
	k.discard((<-k.running.done).path)
	k.running = nil
}

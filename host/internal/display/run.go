package display

import (
	"context"
	"time"
)

const (
	lingerPeriod   = 15 * time.Second
	resizeInterval = 2 * time.Second
	resizeRetries  = 3
)

func (k *Keeper) Run(ctx context.Context) {
	defer k.remove()
	if k.config.Recover != nil {
		k.config.Recover()
	}
	for ctx.Err() == nil {
		rearrange, pause := k.plan(time.Now())
		if rearrange != nil {
			rearrange()
			continue
		}
		var due <-chan time.Time
		if pause > 0 {
			due = time.After(pause)
		}
		select {
		case <-ctx.Done():
		case <-k.wake:
		case <-due:
		}
	}
}

func (k *Keeper) plan(now time.Time) (rearrange func(), pause time.Duration) {
	k.lock.Lock()
	defer k.lock.Unlock()
	usable := k.enabled && !k.failed
	if pause := k.firstSizeDue().Sub(now); usable && pause > 0 {
		return nil, pause
	}
	switch {
	case k.monitor == nil && usable && k.isAwaited():
		return k.create, 0
	case k.monitor == nil:
	case !usable:
		return k.remove, 0
	case !k.isAwaited():
		if pause = k.vacantAt.Add(lingerPeriod).Sub(now); pause <= 0 {
			return k.remove, 0
		}
	case k.wanted != k.shown:
		if pause = k.resizeDue().Sub(now); pause <= 0 {
			return k.resize, 0
		}
	}
	k.settle()
	return nil, pause
}

func (k *Keeper) firstSizeDue() time.Time {
	var due time.Time
	for visitor := range k.visitors {
		if visitor.awaitsSize() && visitor.sizeBy.After(due) {
			due = visitor.sizeBy
		}
	}
	return due
}

func (k *Keeper) resizeDue() time.Time {
	due := k.rearranged.Add(resizeInterval)
	if k.quietAt.After(due) {
		return k.quietAt
	}
	return due
}

func (k *Keeper) create() {
	size := k.wantedSize()
	monitor, err := k.config.Open(size)
	k.lock.Lock()
	defer k.lock.Unlock()
	if err != nil {
		k.config.Log.Error("the screen could not follow the viewer's size", "error", err)
		k.failed = true
		if k.enabled {
			k.explain(k.config.Unavailable)
		}
		return
	}
	k.config.Log.Info("following the viewer's size", "width", size.Width, "height", size.Height)
	k.monitor, k.shown, k.rearranged, k.retries = monitor, size, time.Now(), 0
	k.explain(nil)
}

func (k *Keeper) resize() {
	size := k.wantedSize()
	if err := k.monitor.Resize(size); err != nil {
		if k.config.NeedsSize {
			k.lock.Lock()
			defer k.lock.Unlock()
			k.config.Log.Warn("could not fit the display", "error", err)
			k.rearranged = time.Now()
			if k.wanted == size {
				k.retries++
				if k.retries > resizeRetries {
					k.shown = size
					k.explain(k.config.Unavailable)
				}
			}
			return
		}
		k.config.Log.Warn("starting over because the screen could not be resized", "error", err)
		k.remove()
		return
	}
	k.config.Log.Info("following the viewer's size", "width", size.Width, "height", size.Height)
	k.lock.Lock()
	defer k.lock.Unlock()
	k.shown, k.rearranged, k.retries = size, time.Now(), 0
	k.explain(nil)
}

func (k *Keeper) remove() {
	k.lock.Lock()
	monitor := k.monitor
	k.monitor = nil
	k.lock.Unlock()
	if monitor == nil {
		return
	}
	if err := monitor.Close(); err != nil {
		k.config.Log.Warn("the screen may still have the viewer's size", "error", err)
		return
	}
	k.config.Log.Info("no longer following the viewer's size")
}

func (k *Keeper) wantedSize() Size {
	k.lock.Lock()
	defer k.lock.Unlock()
	return k.wanted
}

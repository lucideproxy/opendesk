package display

import (
	"context"
	"time"
)

const (
	firstSizeLimit = 500 * time.Millisecond
	readyLimit     = 3 * time.Second
	settlePeriod   = 200 * time.Millisecond
)

type Visitor struct {
	keeper    *Keeper
	mayResize bool
	sized     bool
	left      bool
	sizeBy    time.Time
}

func (k *Keeper) NewVisitor(mayResize bool) *Visitor {
	return &Visitor{keeper: k, mayResize: mayResize}
}

func (v *Visitor) Fit(viewport Size) {
	k := v.keeper
	k.lock.Lock()
	defer k.lock.Unlock()
	size := viewport
	if !k.config.NeedsSize {
		size = Fit(viewport)
	} else if size.Width < 1 || size.Height < 1 {
		return
	}
	if !v.mayResize || v.left || v.sized && size == k.wanted {
		return
	}
	if v.sized {
		k.quietAt = time.Now().Add(settlePeriod)
	}
	v.sized, k.wanted, k.retries = true, size, 0
	k.disturb()
}

func (v *Visitor) Enter() {
	k := v.keeper
	k.lock.Lock()
	defer k.lock.Unlock()
	if v.left {
		return
	}
	if v.awaitsSize() {
		v.sizeBy = time.Now().Add(firstSizeLimit)
	}
	k.visitors[v], k.failed = struct{}{}, false
	k.disturb()
}

func (v *Visitor) awaitsSize() bool { return v.mayResize && !v.sized }

func (v *Visitor) Ready(ctx context.Context) {
	v.keeper.lock.Lock()
	settled := v.keeper.settled
	v.keeper.lock.Unlock()
	limit := time.NewTimer(readyLimit)
	defer limit.Stop()
	select {
	case <-settled:
	case <-limit.C:
		v.keeper.config.Log.Warn("not waiting for the fitted screen any longer")
	case <-ctx.Done():
	}
}

func (v *Visitor) GiveUp(cause error) (wasShared bool) {
	k := v.keeper
	k.lock.Lock()
	defer k.lock.Unlock()
	if k.monitor == nil {
		return false
	}
	k.config.Log.Error("the fitted screen could not be shared", "error", cause)
	k.failed = true
	k.explain(k.config.Unavailable)
	k.disturb()
	return true
}

func (v *Visitor) Leave() {
	k := v.keeper
	k.lock.Lock()
	defer k.lock.Unlock()
	if v.left {
		return
	}
	v.left = true
	delete(k.visitors, v)
	if k.counts(v) && !k.isAwaited() {
		k.vacantAt = time.Now()
	}
	k.disturb()
}

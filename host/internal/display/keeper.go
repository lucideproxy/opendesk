package display

import (
	"log/slog"
	"sync"
	"time"
)

type Config struct {
	Fitter
	Log       *slog.Logger
	OnProblem func(error)
}

type Keeper struct {
	config Config
	wake   chan struct{}

	lock       sync.Mutex
	enabled    bool
	failed     bool
	troubled   bool
	wanted     Size
	visitors   map[*Visitor]struct{}
	vacantAt   time.Time
	quietAt    time.Time
	settled    chan struct{}
	isSettled  bool
	monitor    Monitor
	shown      Size
	rearranged time.Time
	retries    int
}

func NewKeeper(config Config) *Keeper {
	return &Keeper{
		config: config, wake: make(chan struct{}, 1), wanted: DefaultSize,
		visitors: map[*Visitor]struct{}{}, settled: make(chan struct{}),
	}
}

func (k *Keeper) SetEnabled(enabled bool) {
	k.lock.Lock()
	defer k.lock.Unlock()
	k.enabled, k.failed = enabled, false
	if !enabled {
		k.explain(nil)
	}
	k.disturb()
}

func (k *Keeper) disturb() {
	if k.isSettled {
		k.settled, k.isSettled = make(chan struct{}), false
	}
	select {
	case k.wake <- struct{}{}:
	default:
	}
}

func (k *Keeper) settle() {
	if !k.isSettled {
		close(k.settled)
		k.isSettled = true
	}
}

func (k *Keeper) explain(failure error) {
	if troubled := failure != nil; troubled != k.troubled {
		k.troubled = troubled
		k.config.OnProblem(failure)
	}
}

func (k *Keeper) isAwaited() bool {
	for visitor := range k.visitors {
		if k.counts(visitor) {
			return true
		}
	}
	return false
}

func (k *Keeper) counts(visitor *Visitor) bool { return visitor.sized || !k.config.NeedsSize }

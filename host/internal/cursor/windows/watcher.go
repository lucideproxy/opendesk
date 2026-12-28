//go:build windows

package windows

import (
	"context"

	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
)

type Watcher struct{ system system }

var _ cursor.Watcher = (*Watcher)(nil)

func New() *Watcher { return &Watcher{system: windowsSystem()} }

func (w *Watcher) Watch(ctx context.Context, changed func(cursor.State)) error {
	return shapes.Watch(ctx, w.system.source(), changed)
}

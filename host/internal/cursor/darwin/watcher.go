//go:build darwin

package darwin

import (
	"context"

	"github.com/lucideproxy/opendesk/host/internal/cursor"
	"github.com/lucideproxy/opendesk/host/internal/cursor/shapes"
	displaydarwin "github.com/lucideproxy/opendesk/host/internal/display/darwin"
)

type Watcher struct{ source shapes.Source }

var _ cursor.Watcher = (*Watcher)(nil)

func New(shared *displaydarwin.Shared) *Watcher { return &Watcher{source: macSource(shared)} }

func (w *Watcher) Watch(ctx context.Context, changed func(cursor.State)) error {
	return shapes.Watch(ctx, w.source, changed)
}

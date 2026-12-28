//go:build darwin

package darwin

import (
	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

func NewPatternSource() media.Source {
	return pipeline.NewSource(pipeline.OpenPattern(newSurfacePool), newEncoder)
}

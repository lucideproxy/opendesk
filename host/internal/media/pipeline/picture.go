package pipeline

import (
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

type Surface interface {
	Size() media.Size
	Release()
}

type Picture[S Surface] struct {
	Surface    S
	CapturedAt time.Time
}

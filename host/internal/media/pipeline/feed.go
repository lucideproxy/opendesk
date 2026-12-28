package pipeline

import (
	"context"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

type Demand struct {
	FPS   int
	Area  int
	Limit media.Size
}

type Feed[S Surface] interface {
	Size() media.Size
	Pictures() <-chan Picture[S]
	Failed() <-chan error
	Adjust(wanted Demand)
	Close()
}

type FeedOpener[S Surface] func(ctx context.Context, config media.Config, wanted Demand) (Feed[S], error)

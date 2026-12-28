package performance

import (
	"context"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
)

type boostedFeed[S pipeline.Surface] struct {
	pipeline.Feed[S]
	release func()
}

func WhileOpen[S pipeline.Surface](boost *Boost, open pipeline.FeedOpener[S]) pipeline.FeedOpener[S] {
	return func(ctx context.Context, config media.Config, wanted pipeline.Demand) (pipeline.Feed[S], error) {
		release := boost.Acquire()
		opened, err := open(ctx, config, wanted)
		if err != nil {
			release()
			return nil, err
		}
		return &boostedFeed[S]{Feed: opened, release: release}, nil
	}
}

func (b *boostedFeed[S]) Close() {
	defer b.release()
	b.Feed.Close()
}

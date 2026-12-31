package linux

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

type feed = pipeline.Feed[*surface.Surface]

func NewScreenSource() media.Source { return newSource(openScreen) }

func NewPatternSource() media.Source { return newSource(pipeline.OpenPattern(surface.NewCanvasPool)) }

func newSource(open pipeline.FeedOpener[*surface.Surface]) media.Source {
	var lifetime context.Context
	return pipeline.NewSource(func(ctx context.Context, config media.Config, wanted pipeline.Demand) (feed, error) {
		if err := checkEncoder(ctx); err != nil {
			return nil, err
		}
		lifetime = ctx
		return open(ctx, config, wanted)
	}, func(settings pipeline.EncoderSettings) (pipeline.Encoder[*surface.Surface], error) {
		e := &encoder{ctx: lifetime, wanted: settings}
		if err := e.open(); err != nil {
			return nil, err
		}
		return e, nil
	})
}

func checkEncoder(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, processTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-encoders")
	cmd.Env = []string{"LC_ALL=C"}
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("%w: check FFmpeg: %w", media.ErrUnavailable, err)
	}
	if !bytes.Contains(output, []byte(" libx264 ")) {
		return fmt.Errorf("%w: FFmpeg must include the libx264 encoder", media.ErrUnavailable)
	}
	return nil
}

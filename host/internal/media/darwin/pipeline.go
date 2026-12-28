//go:build darwin

package darwin

import "github.com/lucideproxy/opendesk/host/internal/media/pipeline"

type (
	picture        = pipeline.Picture[*surface]
	mailbox        = pipeline.Mailbox[*surface]
	videoEncoder   = pipeline.Encoder[*surface]
	encoderFactory = pipeline.EncoderFactory[*surface]
)

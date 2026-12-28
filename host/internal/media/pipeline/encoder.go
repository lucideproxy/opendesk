package pipeline

import "github.com/lucideproxy/opendesk/host/internal/media"

type EncoderSettings struct {
	Size    media.Size
	FPS     int
	Kbps    int
	Profile media.Profile
}

type AccessUnit struct {
	Data     []byte
	Keyframe bool
}

func (u AccessUnit) Dropped() bool { return len(u.Data) == 0 }

type Encoder[S Surface] interface {
	Encode(shown S, forceKeyframe bool) (AccessUnit, error)
	SetRate(kbps, fps int) error
	Close()
}

type EncoderFactory[S Surface] func(EncoderSettings) (Encoder[S], error)

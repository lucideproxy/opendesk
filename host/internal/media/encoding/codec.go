package encoding

import (
	"errors"

	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

var ErrNoEncoder = errors.New("no video encoder works on this computer")

type Session interface {
	Encode(shown *surface.Surface) (pipeline.AccessUnit, error)
	ForceKeyframe() error
	SetBitrate(kbps int) error
	Close()
}

type Codec interface {
	Name() string
	Open(settings pipeline.EncoderSettings) (Session, error)
	Release()
}

type System interface {
	EnterThread() (leave func(), err error)
	Codecs(device any) ([]Codec, error)
}

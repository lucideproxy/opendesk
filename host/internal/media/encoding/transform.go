package encoding

import (
	"errors"
	"fmt"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

var (
	ErrNotAccepting = errors.New("the encoder does not accept a picture yet")
	ErrNothingYet   = errors.New("the encoder has nothing to return yet")
	ErrNeedsPicture = fmt.Errorf("%w: it needs another picture first", ErrNothingYet)
)

type Encoded struct {
	Data []byte
	At   time.Duration
}

type Transform interface {
	Ready() (input, output bool, err error)
	Put(shown *surface.Surface, at, duration time.Duration) error
	Take() (Encoded, error)
	Header() ([]byte, error)
	ForceKeyframe() error
	SetBitrate(kbps int) error
	Close()
}

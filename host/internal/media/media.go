package media

import (
	"context"
	"errors"
	"time"
)

var (
	ErrStoppedByUser = errors.New("screen sharing was stopped on the computer")
	ErrPermission    = errors.New("screen capture permission is missing")
	ErrUnavailable   = errors.New("screen capture is unavailable")
)

type Size struct {
	Width  int
	Height int
}

type Profile int

const (
	ProfileHigh Profile = iota
	ProfileBaseline
)

type Config struct {
	MaxSize     Size
	KeepSize    bool
	FPS         int
	BitrateKbps int
	Profile     Profile
	HideCursor  bool
	OnLateStop  func(error)
}

func (c Config) ReportLateStop(err error) {
	if c.OnLateStop != nil && errors.Is(err, ErrStoppedByUser) {
		c.OnLateStop(err)
	}
}

type Frame struct {
	Data       []byte
	Keyframe   bool
	Size       Size
	CapturedAt time.Time
	EncodeTime time.Duration
}

type Source interface {
	Start(ctx context.Context, config Config, deliver func(Frame)) error
	RequestKeyframe()
	SetBitrate(kbps int)
	SetFrameRate(fps int)
	SetMaxSize(size Size, keep bool)
	Failed() <-chan error
	Close() error
}

func UserStop(failures <-chan error) error {
	select {
	case err := <-failures:
		if errors.Is(err, ErrStoppedByUser) {
			return err
		}
	default:
	}
	return nil
}

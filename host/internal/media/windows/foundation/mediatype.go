//go:build windows

package foundation

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const (
	progressive     = 2
	ProfileBaseline = 66
	ProfileHigh     = 100
	bitsPerKilobit  = 1000
)

type MediaType struct{ Attributes }

type VideoFormat struct {
	Size    media.Size
	FPS     int
	Kbps    int
	Profile uint32
}

func (f VideoFormat) Raw() (MediaType, error) { return f.describe(&formatNV12) }

func (f VideoFormat) Encoded() (MediaType, error) {
	described, err := f.describe(&formatH264)
	if err != nil {
		return MediaType{}, err
	}
	err = errors.Join(
		described.SetNumber(&keyAverageBitrate, uint32(f.Kbps*bitsPerKilobit)),
		described.SetNumber(&keyProfile, f.Profile),
	)
	if err != nil {
		described.Release()
		return MediaType{}, fmt.Errorf("describe the encoded video: %w", err)
	}
	return described, nil
}

func (f VideoFormat) describe(subtype *windows.GUID) (MediaType, error) {
	created, err := create(createMediaType, "media type")
	if err != nil {
		return MediaType{}, err
	}
	described := MediaType{Attributes{created}}
	err = errors.Join(
		described.SetIdentifier(&keyMajorType, &majorTypeVideo),
		described.SetIdentifier(&keySubtype, subtype),
		described.SetPair(&keyFrameSize, uint32(f.Size.Width), uint32(f.Size.Height)),
		described.SetPair(&keyFrameRate, uint32(f.FPS), 1),
		described.SetPair(&keyPixelAspectRatio, 1, 1),
		described.SetNumber(&keyInterlaceMode, progressive),
	)
	if err != nil {
		described.Release()
		return MediaType{}, fmt.Errorf("describe the video: %w", err)
	}
	return described, nil
}

func (m MediaType) SequenceHeader() ([]byte, error) {
	header, err := m.Blob(&keySequenceHeader)
	if errors.Is(err, ErrNoAttribute) {
		return nil, nil
	}
	return header, err
}

package h264

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

var (
	errNoUnits      = errors.New("the encoder returned data without start codes")
	errNoParameters = errors.New("the encoder never described its stream")
)

type Stream struct {
	size     media.Size
	profile  media.Profile
	header   func() ([]byte, error)
	sequence []byte
	pictures [][]byte
}

func NewStream(size media.Size, profile media.Profile, header func() ([]byte, error)) *Stream {
	return &Stream{size: size, profile: profile, header: header}
}

func (s *Stream) AccessUnit(encoded []byte) (data []byte, keyframe bool, err error) {
	units := split(encoded)
	if len(units) == 0 && len(encoded) > 0 {
		return nil, false, errNoUnits
	}
	changed, err := s.learn(units)
	if err != nil {
		return nil, false, err
	}
	var picture [][]byte
	for _, unit := range units {
		switch kindOf(unit) {
		case typeKeyframe:
			keyframe = true
			picture = append(picture, unit)
		case typeSlice:
			picture = append(picture, unit)
		}
	}
	if keyframe || changed && len(picture) > 0 {
		parameters, err := s.parameters()
		if err != nil {
			return nil, false, err
		}
		picture = append(parameters, picture...)
	}
	return join(picture), keyframe, nil
}

func (s *Stream) learn(units [][]byte) (changed bool, err error) {
	var pictures [][]byte
	for _, unit := range units {
		switch kindOf(unit) {
		case typeSequence:
			sequence, err := rewriteSequence(unit, s.size, s.profile)
			if err != nil {
				return false, fmt.Errorf("adapt the stream description: %w", err)
			}
			changed = changed || !bytes.Equal(sequence, s.sequence)
			s.sequence = sequence
		case typePicture:
			pictures = append(pictures, bytes.Clone(unit))
		}
	}
	if len(pictures) > 0 {
		changed = changed || !slices.EqualFunc(pictures, s.pictures, bytes.Equal)
		s.pictures = pictures
	}
	return changed, nil
}

func (s *Stream) parameters() ([][]byte, error) {
	if s.sequence == nil || s.pictures == nil {
		header, err := s.header()
		if err != nil {
			return nil, fmt.Errorf("read the stream description: %w", err)
		}
		if _, err := s.learn(split(header)); err != nil {
			return nil, err
		}
	}
	if s.sequence == nil || s.pictures == nil {
		return nil, errNoParameters
	}
	return append([][]byte{s.sequence}, s.pictures...), nil
}

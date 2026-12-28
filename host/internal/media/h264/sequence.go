package h264

import (
	"errors"
	"fmt"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

const (
	profileBaseline = 66
	profileMain     = 77
	profileHigh     = 100

	constrainedBaseline = 0xc0
	headerLength        = 4
	macroblockSide      = 16
	subsampling         = 2
	smallScalingLists   = 6
	scalingLists        = 8
)

var (
	errShortSequence = errors.New("the sequence parameter set ends early")
	errWrongProfile  = errors.New("the encoder ignored the wanted profile")
	errWrongSize     = errors.New("the encoder changed the picture size")
)

type geometry struct {
	coded       media.Size
	progressive bool
	references  uint32
}

func rewriteSequence(unit []byte, size media.Size, profile media.Profile) ([]byte, error) {
	payload := unescape(unit)
	if len(payload) < headerLength {
		return nil, errShortSequence
	}
	if err := checkProfile(payload[1], profile); err != nil {
		return nil, err
	}
	reader := &bitReader{data: payload, position: 8 * headerLength}
	shape, err := readGeometry(reader, payload[1])
	if err != nil {
		return nil, err
	}
	writer := &bitWriter{}
	copied := &bitReader{data: payload}
	for copied.position < reader.position {
		writer.bit(copied.bit())
	}
	if payload[1] == profileBaseline {
		writer.data[2] |= constrainedBaseline
	}
	if err := writeCropping(writer, shape, size); err != nil {
		return nil, err
	}
	writeUsability(writer, shape.references)
	return escape(writer.finish()), nil
}

func checkProfile(got byte, wanted media.Profile) error {
	switch {
	case got == profileBaseline, wanted == media.ProfileHigh && (got == profileHigh || got == profileMain):
		return nil
	default:
		return fmt.Errorf("%w: got %d", errWrongProfile, got)
	}
}

func readGeometry(reader *bitReader, profile byte) (geometry, error) {
	reader.unsigned()
	if profile == profileHigh {
		if err := skipHighProfileFields(reader); err != nil {
			return geometry{}, err
		}
	}
	reader.unsigned()
	skipPictureOrder(reader)
	shape := geometry{references: reader.unsigned()}
	reader.flag()
	width, rows := reader.unsigned()+1, reader.unsigned()+1
	shape.progressive = reader.flag()
	if !shape.progressive {
		reader.flag()
		rows *= 2
	}
	reader.flag()
	if reader.overrun {
		return geometry{}, errShortSequence
	}
	shape.coded = media.Size{Width: int(width) * macroblockSide, Height: int(rows) * macroblockSide}
	return shape, nil
}

func skipHighProfileFields(reader *bitReader) error {
	if format := reader.unsigned(); format != 1 {
		return fmt.Errorf("the encoder uses chroma format %d instead of 4:2:0", format)
	}
	reader.unsigned()
	reader.unsigned()
	reader.flag()
	if !reader.flag() {
		return nil
	}
	for index := range scalingLists {
		if !reader.flag() {
			continue
		}
		if index < smallScalingLists {
			skipScalingList(reader, 16)
		} else {
			skipScalingList(reader, 64)
		}
	}
	return nil
}

func skipScalingList(reader *bitReader, length int) {
	last, next := int32(8), int32(8)
	for range length {
		if next != 0 {
			next = (last + reader.signed() + 256) % 256
		}
		if next != 0 {
			last = next
		}
	}
}

func skipPictureOrder(reader *bitReader) {
	switch reader.unsigned() {
	case 0:
		reader.unsigned()
	case 1:
		reader.flag()
		reader.signed()
		reader.signed()
		for range reader.unsigned() {
			if reader.signed(); reader.overrun {
				return
			}
		}
	}
}

func writeCropping(writer *bitWriter, shape geometry, size media.Size) error {
	vertical := subsampling
	if !shape.progressive {
		vertical *= 2
	}
	right, bottom := shape.coded.Width-size.Width, shape.coded.Height-size.Height
	if right < 0 || bottom < 0 || right%subsampling != 0 || bottom%vertical != 0 {
		return fmt.Errorf("%w: from %v to %v", errWrongSize, size, shape.coded)
	}
	cropped := right > 0 || bottom > 0
	writer.flag(cropped)
	if cropped {
		writer.unsigned(0)
		writer.unsigned(uint32(right / subsampling))
		writer.unsigned(0)
		writer.unsigned(uint32(bottom / vertical))
	}
	return nil
}

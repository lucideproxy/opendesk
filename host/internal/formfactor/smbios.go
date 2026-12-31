package formfactor

import (
	"bytes"
	"encoding/binary"
)

const (
	rawHeaderSize       = 8
	rawLengthOffset     = 4
	structureHeaderSize = 4
	structureChassis    = 3
	structureEnd        = 127
	chassisTypeOffset   = 5
)

func FromSMBIOS(raw []byte) FormFactor {
	if len(raw) < rawHeaderSize {
		return Unknown
	}
	length := uint64(binary.LittleEndian.Uint32(raw[rawLengthOffset:]))
	table := raw[rawHeaderSize:]
	if length > uint64(len(table)) {
		return Unknown
	}
	table = table[:length]
	for len(table) >= structureHeaderSize {
		kind, size := table[0], int(table[1])
		if kind == structureEnd || size < structureHeaderSize || size > len(table) {
			return Unknown
		}
		if kind == structureChassis {
			if size <= chassisTypeOffset {
				return Unknown
			}
			return FromChassisType(table[chassisTypeOffset])
		}
		end := bytes.Index(table[size:], []byte{0, 0})
		if end < 0 {
			return Unknown
		}
		table = table[size+end+2:]
	}
	return Unknown
}

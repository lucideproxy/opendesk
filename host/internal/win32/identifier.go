//go:build windows

package win32

import (
	"encoding/binary"
	"encoding/hex"
	"strings"

	"golang.org/x/sys/windows"
)

func Identifier(text string) windows.GUID {
	raw, err := hex.DecodeString(strings.ReplaceAll(text, "-", ""))
	if err != nil || len(raw) != 16 {
		panic("malformed identifier " + text)
	}
	return windows.GUID{
		Data1: binary.BigEndian.Uint32(raw),
		Data2: binary.BigEndian.Uint16(raw[4:]),
		Data3: binary.BigEndian.Uint16(raw[6:]),
		Data4: [8]byte(raw[8:]),
	}
}

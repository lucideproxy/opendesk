//go:build windows

package win32

import (
	"encoding/binary"
	"testing"
)

func TestSMBIOSIsReadWhole(t *testing.T) {
	raw, err := SMBIOS()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 8 {
		t.Fatalf("read only %d bytes", len(raw))
	}
	if length := binary.LittleEndian.Uint32(raw[4:]); length == 0 || uint64(length) > uint64(len(raw)-8) {
		t.Fatalf("the table claims %d bytes but %d were read", length, len(raw)-8)
	}
}

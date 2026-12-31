package formfactor

import (
	"encoding/binary"
	"slices"
	"testing"
)

func structure(kind byte, body []byte, text string) []byte {
	data := append([]byte{kind, byte(4 + len(body)), 0, 0}, body...)
	return append(append(data, text...), 0, 0)
}

func rawTable(structures ...[]byte) []byte {
	table := slices.Concat(structures...)
	return append(binary.LittleEndian.AppendUint32([]byte{0, 3, 8, 0}, uint32(len(table))), table...)
}

func chassis(value byte) []byte {
	return structure(3, []byte{1, value, 0, 2, 0, 3, 3, 3, 3}, "Vendor\x00Serial")
}

func TestSMBIOSFindsTheFirstChassis(t *testing.T) {
	system := structure(1, []byte{1, 0, 0, 0}, "Chassis 9")
	board := structure(2, []byte{0, 0}, "")
	end := structure(127, nil, "")
	for name, item := range map[string]struct {
		raw  []byte
		want FormFactor
	}{
		"laptop":              {rawTable(system, board, chassis(10), end), Laptop},
		"locked desktop":      {rawTable(system, chassis(0x80|3), end), Desktop},
		"all in one":          {rawTable(chassis(13), end), AllInOne},
		"first chassis wins":  {rawTable(chassis(9), chassis(3), end), Laptop},
		"docking station":     {rawTable(chassis(12), end), Unknown},
		"no chassis":          {rawTable(system, board, end), Unknown},
		"chassis after end":   {rawTable(system, end, chassis(9)), Unknown},
		"chassis too short":   {rawTable(structure(3, []byte{1}, "\x09\x09"), end), Unknown},
		"structure too short": {rawTable([]byte{1, 0, 0, 0, 0, 0}, chassis(9)), Unknown},
		"empty":               {nil, Unknown},
	} {
		if got := FromSMBIOS(item.raw); got != item.want {
			t.Errorf("%s is %q, want %q", name, got, item.want)
		}
	}
}

func TestTruncatedSMBIOSIsUnknown(t *testing.T) {
	whole := rawTable(structure(1, []byte{1, 0}, "Name"), chassis(9))
	for size := range whole {
		if got := FromSMBIOS(whole[:size]); got != Unknown {
			t.Errorf("%d of %d bytes gave %q", size, len(whole), got)
		}
		cut := slices.Clone(whole[:size])
		if size >= 8 {
			binary.LittleEndian.PutUint32(cut[4:], uint32(size-8))
		}
		_ = FromSMBIOS(cut)
	}
}

func FuzzSMBIOS(f *testing.F) {
	f.Add(rawTable(structure(1, []byte{1, 0}, "Name"), chassis(9)))
	f.Fuzz(func(t *testing.T, raw []byte) {
		switch got := FromSMBIOS(raw); got {
		case Unknown, Laptop, Desktop, AllInOne, Mini:
		default:
			t.Fatalf("unexpected form factor %q", got)
		}
	})
}

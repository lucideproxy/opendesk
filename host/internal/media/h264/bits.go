package h264

import (
	"bytes"
	"math/bits"
)

type bitReader struct {
	data     []byte
	position int
	overrun  bool
}

func (r *bitReader) bits(count int) uint32 {
	var value uint32
	for range count {
		value = value<<1 | r.bit()
	}
	return value
}

func (r *bitReader) bit() uint32 {
	index := r.position / 8
	if index >= len(r.data) {
		r.overrun = true
		return 0
	}
	value := uint32(r.data[index]>>(7-r.position%8)) & 1
	r.position++
	return value
}

func (r *bitReader) flag() bool { return r.bit() == 1 }

func (r *bitReader) unsigned() uint32 {
	const longestPrefix = 31
	zeros := 0
	for !r.flag() {
		if zeros++; r.overrun || zeros > longestPrefix {
			r.overrun = true
			return 0
		}
	}
	return 1<<zeros - 1 + r.bits(zeros)
}

func (r *bitReader) signed() int32 {
	code := r.unsigned()
	if code%2 == 1 {
		return int32(code/2 + 1)
	}
	return -int32(code / 2)
}

type bitWriter struct {
	data   []byte
	length int
}

func (w *bitWriter) bit(value uint32) {
	if w.length%8 == 0 {
		w.data = append(w.data, 0)
	}
	w.data[len(w.data)-1] |= byte(value&1) << (7 - w.length%8)
	w.length++
}

func (w *bitWriter) bits(value uint32, count int) {
	for index := count - 1; index >= 0; index-- {
		w.bit(value >> index)
	}
}

func (w *bitWriter) flag(value bool) {
	if value {
		w.bit(1)
		return
	}
	w.bit(0)
}

func (w *bitWriter) unsigned(value uint32) {
	length := bits.Len32(value + 1)
	w.bits(0, length-1)
	w.bits(value+1, length)
}

func (w *bitWriter) finish() []byte {
	w.bit(1)
	return w.data
}

func unescape(unit []byte) []byte {
	return bytes.ReplaceAll(unit, []byte{0, 0, 3}, []byte{0, 0})
}

func escape(payload []byte) []byte {
	escaped := make([]byte, 0, len(payload)+len(payload)/16)
	zeros := 0
	for _, value := range payload {
		if zeros == 2 && value <= 3 {
			escaped = append(escaped, 3)
			zeros = 0
		}
		escaped = append(escaped, value)
		if value == 0 {
			zeros++
		} else {
			zeros = 0
		}
	}
	return escaped
}

//go:build windows

package windows

import (
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/audio"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodInitialize = 3
	methodStart      = 10
	methodStop       = 11
	methodService    = 14

	methodTakeBuffer   = 3
	methodReturnBuffer = 4
	methodNextPacket   = 5

	sharedWithApps   = 0
	listenToPlayback = 0x00020000
	convertToFormat  = 0x80000000
	convertWell      = 0x08000000
	bufferDuration   = 2_000_000

	floatSamples   = 3
	bytesPerSample = 4

	bufferIsSilent = 2
)

var captureClient = win32.Identifier("c8adbd64-e71e-48a0-a4de-185c395cd317")

type waveFormat struct {
	Kind           uint16
	Channels       uint16
	SampleRate     uint32
	BytesPerSecond uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	ExtraSize      uint16
}

type loopback struct {
	devices *devices
	output  string
	client  *win32.Object
	capture *win32.Object
}

var _ audio.Tap = (*loopback)(nil)

func openLoopback(output *device, devices *devices) (*loopback, error) {
	client, err := output.client()
	if err != nil {
		return nil, err
	}
	opened := &loopback{devices: devices, output: output.identifier, client: client}
	if err := opened.start(); err != nil {
		opened.release()
		return nil, err
	}
	return opened, nil
}

func (l *loopback) start() error {
	format := waveFormat{
		Kind: floatSamples, Channels: audio.Channels, SampleRate: audio.SampleRate,
		BytesPerSecond: audio.SampleRate * audio.Channels * bytesPerSample,
		BlockAlign:     audio.Channels * bytesPerSample, BitsPerSample: bytesPerSample * 8,
	}
	const flags = listenToPlayback | convertToFormat | convertWell
	err := l.client.Call(methodInitialize,
		sharedWithApps, flags, bufferDuration, 0, uintptr(unsafe.Pointer(&format)), 0)
	if err != nil {
		return fmt.Errorf("set up the sound buffer: %w", err)
	}
	err = l.client.Call(methodService,
		uintptr(unsafe.Pointer(&captureClient)), uintptr(unsafe.Pointer(&l.capture)))
	if err != nil {
		return fmt.Errorf("open the sound buffer: %w", err)
	}
	if err := l.client.Call(methodStart); err != nil {
		return fmt.Errorf("start listening: %w", err)
	}
	return nil
}

func (l *loopback) Read(deliver func(samples []float32)) error {
	for {
		var waiting uint32
		if err := l.capture.Call(methodNextPacket, uintptr(unsafe.Pointer(&waiting))); err != nil {
			return fmt.Errorf("look for sound: %w", err)
		}
		if waiting == 0 {
			return nil
		}
		samples, err := l.take()
		if err != nil || len(samples) == 0 {
			return err
		}
		deliver(samples)
	}
}

func (l *loopback) take() ([]float32, error) {
	var data *float32
	var moments, flags uint32
	err := l.capture.Call(methodTakeBuffer, uintptr(unsafe.Pointer(&data)),
		uintptr(unsafe.Pointer(&moments)), uintptr(unsafe.Pointer(&flags)), 0, 0)
	if err != nil {
		return nil, fmt.Errorf("read sound: %w", err)
	}
	samples := make([]float32, moments*audio.Channels)
	if flags&bufferIsSilent == 0 && moments > 0 {
		copy(samples, unsafe.Slice(data, len(samples)))
	}
	if err := l.capture.Call(methodReturnBuffer, uintptr(moments)); err != nil {
		return nil, fmt.Errorf("return the sound buffer: %w", err)
	}
	return samples, nil
}

func (l *loopback) HasMoved() (bool, error) {
	current, err := l.devices.output()
	if err != nil {
		return false, err
	}
	defer current.release()
	return current.identifier != l.output, nil
}

func (l *loopback) close() error {
	defer l.release()
	if err := l.client.Call(methodStop); err != nil {
		return fmt.Errorf("stop listening: %w", err)
	}
	return nil
}

func (l *loopback) release() {
	l.capture.Release()
	l.client.Release()
}

//go:build windows

package graphics

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodCreateProcessor  = 4
	methodCreateInputView  = 8
	methodCreateOutputView = 9
	methodCreateEnumerator = 10
	methodCheckFormat      = 8
	methodGetCapabilities  = 9

	methodSetTargetArea        = 13
	methodSetOutputColors      = 15
	methodSetFrameFormat       = 27
	methodSetStreamColors      = 28
	methodSetSourceArea        = 30
	methodSetDestinationArea   = 31
	methodSetAutoProcessing    = 37
	methodProcess              = 53
	methodSetRotation          = 63
	methodSetOutputColorSpace1 = 70
	methodSetStreamColorSpace1 = 74

	progressiveFrames = 0
	realTimePlayback  = 0
	flatTexture       = 1
	supportsInput     = 0x1
	supportsOutput    = 0x2
	canRotate         = 0x40

	screenColors   = 0
	videoColors    = 8
	legacyScreen   = 0
	legacyVideo    = 1<<2 | 1<<4
	nominalRate    = 60
	onlyStream     = 0
	enabled        = 1
	disabled       = 0
	firstRateGroup = 0
)

var errCannotConvert = errors.New("the graphics adapter cannot convert the screen to video")

type contentDescription struct {
	frameFormat   uint32
	inputRate     [2]uint32
	inputWidth    uint32
	inputHeight   uint32
	outputRate    [2]uint32
	outputWidth   uint32
	outputHeight  uint32
	intendedUsage uint32
}

type processorCapabilities struct {
	device, features, filters, inputFormats uint32
	automatic, stereo, rateConversions      uint32
	mostInputs, mostStates                  uint32
}

type inputViewDescription struct{ fourCC, dimension, mipLevel, slice uint32 }

type outputViewDescription struct{ dimension, mipLevel, firstSlice, slices uint32 }

type processorStream struct {
	enable                             int32
	outputIndex, inputIndex            uint32
	pastFrames, futureFrames           uint32
	past, input, future                *win32.Object
	pastRight, inputRight, futureRight *win32.Object
}

type Scaler struct {
	video      *video
	enumerator *win32.Object
	processor  *win32.Object
	input      *win32.Object
}

func (d *Device) NewScaler(desktop *Texture, to media.Size, quarterTurns int) (*Scaler, error) {
	if d.video == nil {
		return nil, errCannotConvert
	}
	made := &Scaler{video: d.video}
	if err := made.prepare(desktop, to, quarterTurns); err != nil {
		made.Close()
		return nil, fmt.Errorf("prepare the video processor: %w", err)
	}
	return made, nil
}

func (s *Scaler) prepare(desktop *Texture, to media.Size, quarterTurns int) error {
	content := contentDescription{
		frameFormat: progressiveFrames,
		inputRate:   [2]uint32{nominalRate, 1}, inputWidth: uint32(desktop.Size.Width), inputHeight: uint32(desktop.Size.Height),
		outputRate: [2]uint32{nominalRate, 1}, outputWidth: uint32(to.Width), outputHeight: uint32(to.Height),
		intendedUsage: realTimePlayback,
	}
	err := s.video.device.Call(methodCreateEnumerator,
		uintptr(unsafe.Pointer(&content)), uintptr(unsafe.Pointer(&s.enumerator)))
	if err != nil {
		return err
	}
	if !s.supports(formatBGRA, supportsInput) || !s.supports(formatNV12, supportsOutput) ||
		quarterTurns != 0 && !s.rotates() {
		return errCannotConvert
	}
	err = s.video.device.Call(methodCreateProcessor,
		uintptr(unsafe.Pointer(s.enumerator)), firstRateGroup, uintptr(unsafe.Pointer(&s.processor)))
	if err != nil {
		return err
	}
	view := inputViewDescription{dimension: flatTexture}
	err = s.video.device.Call(methodCreateInputView, uintptr(unsafe.Pointer(desktop.Object)),
		uintptr(unsafe.Pointer(s.enumerator)), uintptr(unsafe.Pointer(&view)), uintptr(unsafe.Pointer(&s.input)))
	if err != nil {
		return err
	}
	s.configure(desktop.Size, to, quarterTurns)
	return nil
}

func (s *Scaler) supports(format uint32, wanted uint32) bool {
	var flags uint32
	err := s.enumerator.Call(methodCheckFormat, uintptr(format), uintptr(unsafe.Pointer(&flags)))
	return err != nil || flags&wanted != 0
}

func (s *Scaler) rotates() bool {
	var able processorCapabilities
	err := s.enumerator.Call(methodGetCapabilities, uintptr(unsafe.Pointer(&able)))
	return err == nil && able.features&canRotate != 0
}

func (s *Scaler) configure(from, to media.Size, quarterTurns int) {
	source, target := area(cropped(from, bgra.Turned(to, quarterTurns))), area(to)
	s.set(methodSetFrameFormat, onlyStream, progressiveFrames)
	s.set(methodSetAutoProcessing, onlyStream, disabled)
	s.set(methodSetSourceArea, onlyStream, enabled, uintptr(unsafe.Pointer(&source)))
	s.set(methodSetDestinationArea, onlyStream, enabled, uintptr(unsafe.Pointer(&target)))
	s.set(methodSetTargetArea, enabled, uintptr(unsafe.Pointer(&target)))
	if quarterTurns != 0 {
		s.set(methodSetRotation, onlyStream, enabled, uintptr(quarterTurns))
	}
	if colors := s.video.colors; colors != nil {
		processor := uintptr(unsafe.Pointer(s.processor))
		colors.Value(methodSetStreamColorSpace1, processor, onlyStream, screenColors)
		colors.Value(methodSetOutputColorSpace1, processor, videoColors)
		return
	}
	screen, encoded := uint32(legacyScreen), uint32(legacyVideo)
	s.set(methodSetStreamColors, onlyStream, uintptr(unsafe.Pointer(&screen)))
	s.set(methodSetOutputColors, uintptr(unsafe.Pointer(&encoded)))
}

func area(size media.Size) windows.Rect {
	return windows.Rect{Right: int32(size.Width), Bottom: int32(size.Height)}
}

func cropped(from, to media.Size) media.Size {
	return media.Size{Width: withoutOddPixel(from.Width, to.Width), Height: withoutOddPixel(from.Height, to.Height)}
}

func withoutOddPixel(from, to int) int {
	if from == to+1 {
		return to
	}
	return from
}

//go:uintptrescapes
func (s *Scaler) set(method int, arguments ...uintptr) {
	s.video.context.Value(method, append([]uintptr{uintptr(unsafe.Pointer(s.processor))}, arguments...)...)
}

func (s *Scaler) View(picture *Texture) (*win32.Object, error) {
	description := outputViewDescription{dimension: flatTexture}
	var view *win32.Object
	err := s.video.device.Call(methodCreateOutputView, uintptr(unsafe.Pointer(picture.Object)),
		uintptr(unsafe.Pointer(s.enumerator)), uintptr(unsafe.Pointer(&description)), uintptr(unsafe.Pointer(&view)))
	if err != nil {
		return nil, fmt.Errorf("prepare a video picture: %w", err)
	}
	return view, nil
}

func (s *Scaler) Convert(view *win32.Object) error {
	const frame, oneStream = 0, 1
	stream := processorStream{enable: enabled, input: s.input}
	err := s.video.context.Call(methodProcess, uintptr(unsafe.Pointer(s.processor)),
		uintptr(unsafe.Pointer(view)), frame, oneStream, uintptr(unsafe.Pointer(&stream)))
	if err != nil {
		return fmt.Errorf("convert the screen to video: %w", err)
	}
	return nil
}

func (s *Scaler) Close() {
	s.input.Release()
	s.processor.Release()
	s.enumerator.Release()
}

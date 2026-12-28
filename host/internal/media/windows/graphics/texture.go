//go:build windows

package graphics

import (
	"fmt"
	"unsafe"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/bgra"
	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	methodKeep            = 1
	methodRelease         = 2
	methodCreateTexture   = 5
	methodDescribeTexture = 10
	methodMap             = 14
	methodUnmap           = 15
	methodCopyRegion      = 46
	methodCopy            = 47
	methodUpdate          = 48
	methodFlush           = 111

	formatBGRA = 0x57
	formatNV12 = 0x67

	usageDefault = 0
	usageStaging = 3

	bindShader       = 0x008
	bindTarget       = 0x020
	bindVideoEncoder = 0x400

	accessRead = 0x20000
	mapRead    = 1
)

type textureDescription struct {
	width, height  uint32
	mipLevels      uint32
	arraySize      uint32
	format         uint32
	sampleCount    uint32
	sampleQuality  uint32
	usage          uint32
	bindings       uint32
	processorUsage uint32
	other          uint32
}

type Texture struct {
	*win32.Object
	Size media.Size
}

func (t *Texture) Users() int {
	t.Value(methodKeep)
	return int(uint32(t.Value(methodRelease)))
}

type region struct{ left, top, front, right, bottom, back uint32 }

type mapping struct {
	start      *byte
	rowPitch   uint32
	depthPitch uint32
}

func (d *Device) createTexture(size media.Size, format, usage, bindings, access uint32) (*Texture, error) {
	description := textureDescription{
		width: uint32(size.Width), height: uint32(size.Height), mipLevels: 1, arraySize: 1,
		format: format, sampleCount: 1, usage: usage, bindings: bindings, processorUsage: access,
	}
	made := &Texture{Size: size}
	err := d.Call(methodCreateTexture,
		uintptr(unsafe.Pointer(&description)), 0, uintptr(unsafe.Pointer(&made.Object)))
	if err != nil {
		return nil, fmt.Errorf("create a %dx%d texture: %w", size.Width, size.Height, err)
	}
	return made, nil
}

func (d *Device) NewDesktop(size media.Size) (*Texture, error) {
	return d.createTexture(size, formatBGRA, usageDefault, bindShader|bindTarget, 0)
}

func (d *Device) NewDesktopReader(size media.Size) (*Texture, error) {
	return d.createTexture(size, formatBGRA, usageStaging, 0, accessRead)
}

func (d *Device) NewPicture(size media.Size) (*Texture, error) {
	made, err := d.createTexture(size, formatNV12, usageDefault, bindTarget|bindVideoEncoder, 0)
	if err != nil {
		return d.createTexture(size, formatNV12, usageDefault, bindTarget, 0)
	}
	return made, nil
}

func (d *Device) NewPictureReader(size media.Size) (*Texture, error) {
	return d.createTexture(size, formatNV12, usageStaging, 0, accessRead)
}

func (d *Device) Copy(target *Texture, source *win32.Object) {
	d.context.Value(methodCopy, uintptr(unsafe.Pointer(target.Object)), uintptr(unsafe.Pointer(source)))
}

func (d *Device) CopyArea(target, source *Texture, area bgra.Area) {
	const wholeResource, origin = 0, 0
	from := regionOf(area)
	d.context.Value(methodCopyRegion, uintptr(unsafe.Pointer(target.Object)), wholeResource, origin, origin, origin,
		uintptr(unsafe.Pointer(source.Object)), wholeResource, uintptr(unsafe.Pointer(&from)))
}

func (d *Device) WriteArea(target *Texture, area bgra.Area, content bgra.Bitmap) {
	const wholeResource, flat = 0, 0
	to := regionOf(area)
	d.context.Value(methodUpdate, uintptr(unsafe.Pointer(target.Object)), wholeResource, uintptr(unsafe.Pointer(&to)),
		uintptr(unsafe.Pointer(unsafe.SliceData(content.Pixels))), uintptr(content.Stride), flat)
}

func regionOf(area bgra.Area) region {
	return region{
		left: uint32(area.X), top: uint32(area.Y), back: 1,
		right: uint32(area.X + area.Size.Width), bottom: uint32(area.Y + area.Size.Height),
	}
}

func (d *Device) Submit() { d.context.Value(methodFlush) }

func (d *Device) Read(source *Texture, rows int, use func(pixels []byte, stride int)) error {
	var mapped mapping
	err := d.context.Call(methodMap, uintptr(unsafe.Pointer(source.Object)), 0, mapRead, 0,
		uintptr(unsafe.Pointer(&mapped)))
	if err != nil {
		return fmt.Errorf("read a texture: %w", err)
	}
	defer d.context.Value(methodUnmap, uintptr(unsafe.Pointer(source.Object)), 0)
	use(unsafe.Slice(mapped.start, rows*int(mapped.rowPitch)), int(mapped.rowPitch))
	return nil
}

func sizeOf(texture *win32.Object) media.Size {
	var description textureDescription
	texture.Value(methodDescribeTexture, uintptr(unsafe.Pointer(&description)))
	return media.Size{Width: int(description.width), Height: int(description.height)}
}

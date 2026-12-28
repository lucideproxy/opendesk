package encoding

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/lucideproxy/opendesk/host/internal/media"
	"github.com/lucideproxy/opendesk/host/internal/media/nv12"
	"github.com/lucideproxy/opendesk/host/internal/media/pipeline"
	"github.com/lucideproxy/opendesk/host/internal/media/surface"
)

var errRefused = errors.New("this size is not supported")

type fakeCodec struct {
	name     string
	system   *fakeSystem
	prepare  func(*chip)
	refuses  func(pipeline.EncoderSettings) bool
	chips    []*chip
	settings []pipeline.EncoderSettings
}

func (f *fakeCodec) Name() string { return f.name }

func (f *fakeCodec) Release() { f.system.released++ }

func (f *fakeCodec) Open(settings pipeline.EncoderSettings) (Session, error) {
	if f.refuses != nil && f.refuses(settings) {
		return nil, errRefused
	}
	opened := newChip()
	if f.prepare != nil {
		f.prepare(opened)
	}
	f.chips, f.settings = append(f.chips, opened.begin(2)), append(f.settings, settings)
	return NewSession(Asynchronous(opened, opened.next), settings), nil
}

func (f *fakeCodec) latest() *chip { return f.chips[len(f.chips)-1] }

type fakeSystem struct {
	codecs   []*fakeCodec
	threads  int
	left     int
	listed   int
	released int
	devices  []any
	refusal  error
}

func (f *fakeSystem) EnterThread() (func(), error) {
	if f.refusal != nil {
		return nil, f.refusal
	}
	f.threads++
	return func() { f.left++ }, nil
}

func (f *fakeSystem) Codecs(device any) ([]Codec, error) {
	f.devices = append(f.devices, device)
	var found []Codec
	for _, codec := range f.codecs {
		found = append(found, codec)
	}
	f.listed += len(found)
	return found, nil
}

func (f *fakeSystem) add(name string) *fakeCodec {
	added := &fakeCodec{name: name, system: f}
	f.codecs = append(f.codecs, added)
	return added
}

func (f *fakeSystem) assertTidy(t *testing.T) {
	t.Helper()
	synctest.Wait()
	if f.left != f.threads {
		t.Errorf("%d of %d threads ended", f.left, f.threads)
	}
	if f.released != f.listed {
		t.Errorf("%d of %d codecs were released", f.released, f.listed)
	}
	for _, codec := range f.codecs {
		for index, chip := range codec.chips {
			if chip.closed != 1 {
				t.Errorf("session %d of %s was closed %d times", index, codec.name, chip.closed)
			}
		}
	}
}

type fakeHardware struct {
	device any
	lost   bool
	broken error
}

func (f *fakeHardware) Device() any { return f.device }

func (f *fakeHardware) Lost() bool { return f.lost }

func (f *fakeHardware) Read() (*nv12.Image, error) { return nv12.NewImage(full), f.broken }

func onDevice(device any) *surface.Surface {
	return surface.OnDevice(full, &fakeHardware{device: device}, func() {})
}

type bench struct {
	*fakeSystem
	history *History
	ceiling *Ceiling
	create  pipeline.EncoderFactory[*surface.Surface]
}

func newBench() *bench {
	made := &bench{fakeSystem: &fakeSystem{}, history: NewHistory(), ceiling: NewCeiling()}
	made.create = NewFactory(made.fakeSystem, made.history, made.ceiling)
	return made
}

func (b *bench) encoder(t *testing.T) *encoder {
	t.Helper()
	created, err := b.create(usualSettings())
	if err != nil {
		t.Fatal(err)
	}
	return created.(*encoder)
}

func mustShow(t *testing.T, encoder *encoder, picture *surface.Surface, forceKeyframe bool) pipeline.AccessUnit {
	t.Helper()
	unit, err := encoder.Encode(picture, forceKeyframe)
	if err != nil {
		t.Fatal(err)
	}
	return unit
}

func names(settings []pipeline.EncoderSettings) []media.Size {
	var sizes []media.Size
	for _, chosen := range settings {
		sizes = append(sizes, chosen.Size)
	}
	return slices.Compact(sizes)
}

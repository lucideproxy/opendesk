//go:build windows

package windows

import (
	"image"
	"reflect"

	"github.com/lucideproxy/opendesk/host/internal/tray/windows/draw"
	"github.com/lucideproxy/opendesk/host/internal/tray/windows/layout"
)

const standardDpi = 96

type outfit struct {
	fonts              *fontSet
	bigIcon, smallIcon uintptr
}

type appearance struct {
	theme
	load    func() theme
	paper   *sheet
	outfits map[layout.Scale]*outfit
}

func newAppearance() (*appearance, error) {
	paper, err := newSheet(image.Pt(1, 1))
	if err != nil {
		return nil, err
	}
	return &appearance{theme: readTheme(), load: readTheme, paper: paper, outfits: make(map[layout.Scale]*outfit)}, nil
}

func (a *appearance) at(scale layout.Scale) *outfit {
	made, found := a.outfits[scale]
	if !found {
		made = &outfit{
			fonts:   newFontSet(a.paper.dc, scale),
			bigIcon: loadAppIcon(metricBigIcon, scale), smallIcon: loadAppIcon(metricSmallIcon, scale),
		}
		a.outfits[scale] = made
	}
	return made
}

func (a *appearance) grid(scale layout.Scale) layout.Grid {
	return layout.Grid{Scale: scale, Measure: a.at(scale).fonts.measure, HidePicture: a.palette.HidesPicture}
}

func (a *appearance) brush(scale layout.Scale) draw.Brush {
	return draw.Brush{Scale: scale, Palette: a.palette}
}

func (a *appearance) refresh() (changed bool) {
	read := a.load()
	changed = !reflect.DeepEqual(a.theme, read)
	a.theme = read
	return changed
}

func (a *appearance) release() {
	for _, made := range a.outfits {
		made.fonts.release()
		call(destroyIcon, made.bigIcon)
		call(destroyIcon, made.smallIcon)
	}
	a.paper.release()
}

func dpiOf(scale layout.Scale) uintptr { return uintptr(scale.Pixels(standardDpi)) }

func scaleFor(dpi int) layout.Scale { return layout.Scale(dpi) / standardDpi }

func scaleOf(window uintptr) layout.Scale {
	return scaleFor(max(int(call(getDpiForWindow, window)), standardDpi))
}

//go:build windows

package windows

import (
	"image"

	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

const (
	mainTitle     = appName
	settingsTitle = appName + " settings"
)

type views struct {
	appearance     *appearance
	loop           *loop
	home, settings *pageWindow
	question       *window
}

var _ panel.Views = (*views)(nil)

func newViews(events *loop, press func(panel.Command, string)) (*views, error) {
	shared, err := newAppearance()
	if err != nil {
		return nil, err
	}
	made := &views{appearance: shared, loop: events}
	if made.home, err = newPageWindow(made.appearance, mainTitle, true, press); err != nil {
		made.appearance.release()
		return nil, err
	}
	if made.settings, err = newPageWindow(made.appearance, settingsTitle, false, press); err != nil {
		made.home.destroy()
		made.appearance.release()
		return nil, err
	}
	return made, nil
}

func (v *views) all() []*window {
	all := []*window{v.home.window, v.settings.window}
	if v.question != nil {
		all = append(all, v.question)
	}
	return all
}

func (v *views) Fill(home, settings panel.Page) {
	v.home.fill(inSentenceCase(home))
	v.settings.fill(inSentenceCase(settings))
}

func (v *views) ShowHome(takeFocus bool) {
	v.home.show(takeFocus, workAreaAtCursor())
	v.raiseQuestion()
}

func (v *views) ShowSettings() {
	area := workAreaAtCursor()
	if isVisible(v.home.handle) && !v.home.minimized {
		offset := v.home.scale.Pixels(cascade)
		area = frameOf(v.home.handle).Add(image.Pt(offset, offset))
	}
	v.settings.show(true, area)
	v.raiseQuestion()
}

func (v *views) raiseQuestion() {
	if v.question != nil {
		call(setForegroundWindow, v.question.handle)
	}
}

func (v *views) Release() {
	v.settings.destroy()
	v.home.destroy()
	v.appearance.release()
}

func (v *views) restyle() (changed bool) {
	if !v.appearance.refresh() {
		return false
	}
	recolorMenus()
	for _, shown := range v.all() {
		shown.restyle()
	}
	return true
}

func (v *views) letGo() {
	for _, shown := range v.all() {
		call(sendMessage, shown.handle, wmCancelMode, 0, 0)
	}
}

func (v *views) keepOnScreen() {
	for _, shown := range v.all() {
		if isVisible(shown.handle) && !shown.minimized {
			shown.fit()
			shown.moveInside(frameOf(shown.handle).Min)
		}
	}
}

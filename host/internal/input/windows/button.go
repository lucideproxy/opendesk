//go:build windows

package windows

import (
	"errors"
	"fmt"

	"github.com/lucideproxy/opendesk/host/internal/input"
)

type buttonFlags struct {
	down, up uint32
	data     uint32
}

var buttons = map[input.Button]buttonFlags{
	input.ButtonLeft:    {mouseLeftDown, mouseLeftUp, 0},
	input.ButtonMiddle:  {mouseMiddleDown, mouseMiddleUp, 0},
	input.ButtonRight:   {mouseRightDown, mouseRightUp, 0},
	input.ButtonBack:    {mouseXDown, mouseXUp, xButtonBack},
	input.ButtonForward: {mouseXDown, mouseXUp, xButtonForward},
}

func (i *Injector) physical(button input.Button) input.Button {
	if !i.system.swapped() {
		return button
	}
	switch button {
	case input.ButtonLeft:
		return input.ButtonRight
	case input.ButtonRight:
		return input.ButtonLeft
	default:
		return button
	}
}

func (i *Injector) Button(button input.Button, down bool) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if err := i.ready(); err != nil {
		return err
	}
	if _, known := buttons[button]; !known {
		return fmt.Errorf("mouse button %d: %w", button, errors.ErrUnsupported)
	}
	if err := i.button(button, down); err != nil {
		return fmt.Errorf("mouse button %d: %w", button, err)
	}
	return nil
}

func (i *Injector) button(button input.Button, down bool) error {
	id := holdID{button: button}
	if !down {
		return i.letGo(id)
	}
	if index := i.indexOf(id); index >= 0 && !i.held[index].releasing {
		return nil
	}
	if err := i.bringOnScreen(); err != nil {
		return err
	}
	flags := buttons[i.physical(button)]
	return i.press(id,
		mouseEvent(mouseInput{flags: flags.down, data: flags.data}),
		mouseEvent(mouseInput{flags: flags.up, data: flags.data}))
}

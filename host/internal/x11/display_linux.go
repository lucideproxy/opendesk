package x11

import (
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	"github.com/lucideproxy/opendesk/host/internal/media"
)

var localDisplay = regexp.MustCompile(`^:[0-9]{1,5}(\.0)?$`)

type Display struct {
	*xgb.Conn
	Name string
	Root xproto.Window
}

func Name() (string, error) {
	if strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") || os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("WAYLAND_SOCKET") != "" {
		return "", fmt.Errorf("cannot share Wayland, sign in to an X11 session: %w", errors.ErrUnsupported)
	}
	name := os.Getenv("DISPLAY")
	if !localDisplay.MatchString(name) {
		return "", fmt.Errorf("a local X11 DISPLAY such as :0 is required: %w", errors.ErrUnsupported)
	}
	return name, nil
}

func Open() (*Display, error) {
	name, err := Name()
	if err != nil {
		return nil, err
	}
	conn, err := xgb.NewConnDisplay(name)
	if err != nil {
		return nil, fmt.Errorf("open the X11 display: %w", err)
	}
	extension, err := xproto.QueryExtension(conn, 8, "XWAYLAND").Reply()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("check for Xwayland: %w", err)
	}
	if extension.Present {
		conn.Close()
		return nil, fmt.Errorf("cannot share the desktop through Xwayland: %w", errors.ErrUnsupported)
	}
	roots := xproto.Setup(conn).Roots
	if len(roots) != 1 {
		conn.Close()
		return nil, fmt.Errorf("the X server must have one root screen: %w", errors.ErrUnsupported)
	}
	return &Display{Conn: conn, Name: name, Root: roots[0].Root}, nil
}

func (d *Display) Close() {
	d.Conn.Close()
	for {
		event, problem := d.WaitForEvent()
		if event == nil && problem == nil {
			return
		}
	}
}

func (d *Display) DiscardEvents() {
	for {
		event, problem := d.PollForEvent()
		if event == nil && problem == nil {
			return
		}
	}
}

func (d *Display) Size() (media.Size, error) {
	d.DiscardEvents()
	geometry, err := xproto.GetGeometry(d.Conn, xproto.Drawable(d.Root)).Reply()
	if err != nil {
		return media.Size{}, fmt.Errorf("read the X11 desktop size: %w", err)
	}
	if geometry.Width < 2 || geometry.Height < 2 || max(geometry.Width, geometry.Height) > math.MaxInt16 {
		return media.Size{}, errors.New("the X11 desktop is outside the supported coordinate range")
	}
	return media.Size{Width: int(geometry.Width), Height: int(geometry.Height)}, nil
}

func (d *Display) Environment() []string {
	env := []string{"DISPLAY=" + d.Name, "HOME=" + os.Getenv("HOME"), "LC_ALL=C.UTF-8"}
	if path := os.Getenv("XAUTHORITY"); path != "" {
		env = append(env, "XAUTHORITY="+path)
	}
	return env
}

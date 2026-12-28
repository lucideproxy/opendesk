package platform

import (
	"github.com/lucideproxy/opendesk/host/internal/cursor"
	cursorwindows "github.com/lucideproxy/opendesk/host/internal/cursor/windows"
)

func (native) Cursor() (cursor.Watcher, error) { return cursorwindows.New(), nil }

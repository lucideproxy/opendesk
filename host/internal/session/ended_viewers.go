package session

import (
	"slices"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

const maxEndedViewers = 64

type endedViewer struct {
	key  string
	code protocol.EndCode
}

type endedViewers []endedViewer

func (e *endedViewers) add(key string, code protocol.EndCode) {
	others := slices.DeleteFunc(*e, func(ended endedViewer) bool { return ended.key == key })
	*e = append(others, endedViewer{key, code})
	if excess := len(*e) - maxEndedViewers; excess > 0 {
		*e = slices.Delete(*e, 0, excess)
	}
}

func (e endedViewers) find(key string) (code protocol.EndCode, ended bool) {
	index := slices.IndexFunc(e, func(ended endedViewer) bool { return ended.key == key })
	if index < 0 {
		return "", false
	}
	return e[index].code, true
}

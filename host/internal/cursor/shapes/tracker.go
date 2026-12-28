package shapes

import "github.com/lucideproxy/opendesk/host/internal/cursor"

const restingReadsPerFullRead = 6

type tracker struct {
	source    Source
	shapes    *reader
	area      Area
	at        Point
	shape     *cursor.Shape
	untilFull int
}

func newTracker(s Source) *tracker { return &tracker{source: s, shapes: newReader(s.Look, s.Scale)} }

func (t *tracker) read() (cursor.State, error) {
	at, err := t.source.Location()
	if err != nil {
		t.untilFull = 0
		return cursor.State{}, err
	}
	refreshArea := t.untilFull == 0
	if refreshArea {
		if t.area, err = t.source.Display(); err != nil {
			return cursor.State{}, err
		}
	}
	x, y := t.area.normalize(at)
	if !t.source.Visible() || !t.area.contains(at) {
		t.shape = nil
	} else if refreshArea || at != t.at || t.shape == nil {
		if t.shape, err = t.shapes.current(); err != nil {
			t.untilFull = 0
			return cursor.State{}, err
		}
	}
	t.at = at
	if refreshArea {
		t.untilFull = restingReadsPerFullRead
	}
	t.untilFull--
	return cursor.State{Shape: t.shape, X: x, Y: y, DisplayWidth: t.area.PointWidth}, nil
}

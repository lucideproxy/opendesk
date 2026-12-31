package windows

import (
	"errors"
	"fmt"
	"slices"

	"github.com/lucideproxy/opendesk/host/internal/display/matching"
)

var (
	scalePercents = matching.ScalePercents()
	errOddScale   = errors.New("the display's scale isn't one of the standard sizes")
)

type scaleSteps struct {
	lowest, current, highest int32
}

func (s scaleSteps) percents() (current, maximum int, err error) {
	recommended, last := -int64(s.lowest), int64(len(scalePercents)-1)
	if recommended < 0 || recommended > last || s.highest < 0 || recommended+int64(s.highest) > last ||
		int64(s.current) < -last || int64(s.current) > last {
		return 0, 0, fmt.Errorf("%w: step %d of %d to %d", errOddScale, s.current, s.lowest, s.highest)
	}
	applied := min(max(s.current, s.lowest), s.highest)
	return scalePercents[recommended+int64(applied)], scalePercents[recommended+int64(s.highest)], nil
}

func (s scaleSteps) stepFor(percent int) (int32, error) {
	_, maximum, err := s.percents()
	if err != nil {
		return 0, err
	}
	index := slices.Index(scalePercents, percent)
	if index < 0 || percent > maximum {
		return 0, fmt.Errorf("%w: %d%% isn't offered up to %d%%", errOddScale, percent, maximum)
	}
	return int32(index) + s.lowest, nil
}

package windows

import (
	"errors"
	"math"
	"testing"
)

func TestStepsAreReadAsPercentages(t *testing.T) {
	for _, test := range []struct {
		steps            scaleSteps
		current, maximum int
	}{
		{scaleSteps{0, 0, 3}, 100, 175},
		{scaleSteps{-1, 0, 2}, 125, 175},
		{scaleSteps{-2, -2, 1}, 100, 175},
		{scaleSteps{-4, 3, 7}, 300, 500},
		{scaleSteps{0, 0, 0}, 100, 100},
	} {
		current, maximum, err := test.steps.percents()
		if err != nil || current != test.current || maximum != test.maximum {
			t.Errorf("%+v is %d%% of %d%%, %v", test.steps, current, maximum, err)
		}
		if step, err := test.steps.stepFor(current); err != nil || step != test.steps.current {
			t.Errorf("%d%% is step %d of %+v, %v", current, step, test.steps, err)
		}
	}
}

func TestImplausibleStepsAreRefused(t *testing.T) {
	for _, steps := range []scaleSteps{
		{1, 1, 3}, {-12, 0, 0}, {-1, 0, 11}, {-2, 1, -1}, {-1, -12, 2}, {-1, 12, 2},
		{math.MinInt32, 0, 0}, {0, 0, math.MaxInt32},
	} {
		if current, maximum, err := steps.percents(); !errors.Is(err, errOddScale) {
			t.Errorf("%+v is %d%% of %d%%, %v", steps, current, maximum, err)
		}
	}
}

func TestOnlyOfferedPercentagesHaveAStep(t *testing.T) {
	steps := scaleSteps{-1, 0, 2}
	for percent, want := range map[int]int32{100: -1, 125: 0, 150: 1, 175: 2} {
		if step, err := steps.stepFor(percent); err != nil || step != want {
			t.Errorf("%d%% is step %d, %v", percent, step, err)
		}
	}
	for _, percent := range []int{-100, 0, 75, 99, 110, 200, 500, 600} {
		if step, err := steps.stepFor(percent); !errors.Is(err, errOddScale) {
			t.Errorf("%d%% is step %d, %v", percent, step, err)
		}
	}
}

func TestStepCanBeLimitedByTheNewResolution(t *testing.T) {
	for steps, want := range map[scaleSteps]int{{-1, -2, 2}: 100, {-1, 3, 2}: 175} {
		if got, _, err := steps.percents(); err != nil || got != want {
			t.Errorf("%+v got %d%%, %v, want %d%%", steps, got, err, want)
		}
	}
}

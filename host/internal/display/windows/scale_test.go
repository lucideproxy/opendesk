//go:build windows

package windows

import (
	"errors"
	"math"
	"testing"
	"testing/synctest"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/display/matching"
)

var (
	firstSource  = configSource{adapter: windows.LUID{LowPart: 7}, id: 0}
	secondSource = configSource{adapter: windows.LUID{LowPart: 7}, id: 1}
)

func TestScaleStructsAreLaidOutLikeInWindows(t *testing.T) {
	for name, sizes := range map[string][2]uintptr{
		"DISPLAYCONFIG_PATH_INFO":                            {unsafe.Sizeof(configPath{}), 72},
		"DISPLAYCONFIG_PATH_INFO.targetInfo":                 {unsafe.Offsetof(configPath{}.target), 20},
		"DISPLAYCONFIG_PATH_INFO.flags":                      {unsafe.Offsetof(configPath{}.flags), 68},
		"DISPLAYCONFIG_MODE_INFO":                            {unsafe.Sizeof(configMode{}), 64},
		"DISPLAYCONFIG_MODE_INFO.sourceMode":                 {unsafe.Offsetof(configMode{}.width), 16},
		"DISPLAYCONFIG_MODE_INFO.sourceMode.position":        {unsafe.Offsetof(configMode{}.x), 28},
		"DISPLAYCONFIG_DEVICE_INFO_HEADER":                   {unsafe.Sizeof(configHeader{}), 20},
		"DISPLAYCONFIG_DEVICE_INFO_HEADER.adapterId":         {unsafe.Offsetof(configHeader{}.source), 8},
		"DISPLAYCONFIG_SOURCE_DEVICE_NAME":                   {unsafe.Sizeof(configSourceName{}), 84},
		"DISPLAYCONFIG_SOURCE_DEVICE_NAME.viewGdiDeviceName": {unsafe.Offsetof(configSourceName{}.device), 20},
		"scale steps":         {unsafe.Sizeof(configScale{}), 32},
		"scale steps.current": {unsafe.Offsetof(configScale{}.steps) + unsafe.Offsetof(scaleSteps{}.current), 24},
		"scale request":       {unsafe.Sizeof(configScaleRequest{}), 24},
		"scale request.step":  {unsafe.Offsetof(configScaleRequest{}.step), 20},
	} {
		if sizes[0] != sizes[1] {
			t.Errorf("%s is %d, want %d", name, sizes[0], sizes[1])
		}
	}
}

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
		{1, 1, 3}, {-12, 0, 0}, {-1, 0, 11}, {-2, 1, -1}, {-1, -2, 2}, {-1, 3, 2},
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

func TestACustomScaleIsRefused(t *testing.T) {
	for _, dpi := range []uint32{0, 96, 106, 121, 144} {
		read := scaleReading{steps: scaleSteps{-1, 0, 2}, dpi: dpi}
		if current, _, err := read.percents(); !errors.Is(err, errOddScale) {
			t.Errorf("%d dots per inch is %d%%, %v", dpi, current, err)
		}
	}
}

func TestADisplayIsFoundOnlyWhenItIsAlone(t *testing.T) {
	names := map[configSource]string{firstSource: `\\.\DISPLAY1`, secondSource: `\\.\DISPLAY2`}
	nameOf := func(source configSource) (string, error) { return names[source], nil }
	first, second := configPath{source: firstSource}, configPath{source: secondSource}
	if path, err := pathOf(`\\.\DISPLAY2`, []configPath{first, second}, nameOf); err != nil || path != second {
		t.Errorf("found %+v, %v", path, err)
	}
	if _, err := pathOf(`\\.\DISPLAY1`, []configPath{first, second, first}, nameOf); !errors.Is(err, errSharedSource) {
		t.Errorf("a duplicated display gave %v", err)
	}
	if _, err := pathOf(`\\.\DISPLAY3`, []configPath{first, second}, nameOf); !errors.Is(err, matching.ErrAway) {
		t.Errorf("a missing display gave %v", err)
	}
	unreadable := func(configSource) (string, error) { return "", windows.ERROR_GEN_FAILURE }
	if _, err := pathOf(`\\.\DISPLAY1`, []configPath{first}, unreadable); !errors.Is(err, windows.ERROR_GEN_FAILURE) {
		t.Errorf("an unnamed display gave %v", err)
	}
}

func TestAPositionBelongsToItsOwnSource(t *testing.T) {
	mode := configMode{kind: sourceModeKind, adapter: secondSource.adapter, id: secondSource.id, x: -1920, y: 40}
	if x, y, err := positionOf(configPath{source: secondSource}, []configMode{mode}); err != nil || x != -1920 || y != 40 {
		t.Errorf("at %d,%d, %v", x, y, err)
	}
	target := mode
	target.kind = 2
	for name, test := range map[string]struct {
		path configPath
		mode configMode
	}{
		"another source": {configPath{source: firstSource}, mode},
		"a target mode":  {configPath{source: secondSource}, target},
		"no mode":        {configPath{source: secondSource, sourceMode: math.MaxUint32}, mode},
	} {
		if _, _, err := positionOf(test.path, []configMode{test.mode}); !errors.Is(err, errNoPosition) {
			t.Errorf("%s gave %v", name, err)
		}
	}
}

type fakeScale struct {
	reading scaleReading
	failure error
	refusal error
	stuck   bool
	lag     int
	next    *scaleReading
	written []int32
}

func (f *fakeScale) read() (scaleReading, error) {
	if f.next != nil {
		if f.lag == 0 {
			f.reading, f.next = *f.next, nil
		} else {
			f.lag--
		}
	}
	return f.reading, f.failure
}

func (f *fakeScale) write(source configSource, step int32) error {
	f.written = append(f.written, step)
	if source != f.reading.source {
		return windows.ERROR_INVALID_PARAMETER
	}
	if f.refusal != nil || f.stuck {
		return f.refusal
	}
	next := f.reading
	next.steps.current = step
	percent, _, err := next.steps.percents()
	if err != nil {
		return err
	}
	next.dpi = uint32(percent * standardDPI / 100)
	f.next = &next
	return nil
}

func at125() fakeScale {
	return fakeScale{reading: scaleReading{source: secondSource, steps: scaleSteps{-1, 0, 2}, dpi: 120}}
}

func TestTheScaleIsWrittenOnceAndVerified(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pc := at125()
		pc.lag = 3
		if err := changeScale(125, 175, pc.read, pc.write); err != nil {
			t.Fatal(err)
		}
		if err := changeScale(175, 125, pc.read, pc.write); err != nil {
			t.Fatal(err)
		}
		if len(pc.written) != 2 || pc.written[0] != 2 || pc.written[1] != 0 || pc.reading.dpi != 120 {
			t.Fatalf("wrote %v, shows %+v", pc.written, pc.reading)
		}
	})
}

func TestNothingIsWrittenUnlessTheDisplayIsAsExpected(t *testing.T) {
	for name, test := range map[string]struct {
		expected, percent int
		change            func(*fakeScale)
		want              error
	}{
		"changed by somebody": {150, 100, func(*fakeScale) {}, errScaleChanged},
		"above the maximum":   {125, 200, func(*fakeScale) {}, errOddScale},
		"not a standard size": {125, 130, func(*fakeScale) {}, errOddScale},
		"custom scale":        {125, 100, func(f *fakeScale) { f.reading.dpi = 106 }, errOddScale},
		"implausible steps":   {125, 100, func(f *fakeScale) { f.reading.steps.current = 9 }, errOddScale},
		"out of reach":        {125, 100, func(f *fakeScale) { f.failure = matching.ErrAway }, matching.ErrAway},
		"already there":       {125, 125, func(*fakeScale) {}, nil},
	} {
		pc := at125()
		test.change(&pc)
		if err := changeScale(test.expected, test.percent, pc.read, pc.write); !errors.Is(err, test.want) {
			t.Errorf("%s gave %v", name, err)
		}
		if len(pc.written) != 0 {
			t.Errorf("%s wrote %v", name, pc.written)
		}
	}
}

func TestAChangeThatDoesNotHappenFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stuck := at125()
		stuck.stuck = true
		if err := changeScale(125, 150, stuck.read, stuck.write); err == nil {
			t.Error("a scale that stayed the same passed")
		}
		refused := at125()
		refused.refusal = windows.ERROR_NOT_SUPPORTED
		if err := changeScale(125, 150, refused.read, refused.write); !errors.Is(err, windows.ERROR_NOT_SUPPORTED) {
			t.Errorf("a refused change gave %v", err)
		}
		if len(stuck.written) != 1 || len(refused.written) != 1 {
			t.Errorf("wrote %v and %v", stuck.written, refused.written)
		}
	})
}

func TestAnUnidentifiedDisplayIsLeftAlone(t *testing.T) {
	for _, screen := range []matching.Screen{{}, {Device: `\\.\DISPLAY1`}, {Monitor: "monitor"}} {
		if _, _, err := (Screens{}).ScalePercent(screen); !errors.Is(err, errNoIdentity) {
			t.Errorf("read %+v: %v", screen, err)
		}
		if err := (Screens{}).SetScalePercent(screen, 100, 125); !errors.Is(err, errNoIdentity) {
			t.Errorf("changed %+v: %v", screen, err)
		}
	}
}

func TestTheScaleOfTheMainDisplayIsRead(t *testing.T) {
	screen, _ := sharedScreen(t)
	shown, err := Primary()
	if err != nil {
		t.Fatal(err)
	}
	current, maximum, err := Screens{}.ScalePercent(screen)
	if errors.Is(err, errOddScale) || errors.Is(err, errSharedSource) || errors.Is(err, errNoIdentity) {
		t.Skipf("this display's scale can't be matched: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if float64(current) != shown.Scale*100 || current < 100 || maximum < current {
		t.Fatalf("read %d%% of %d%%, the display shows %v", current, maximum, shown.Scale)
	}
	screen.Monitor += "x"
	if _, _, err := (Screens{}).ScalePercent(screen); !errors.Is(err, matching.ErrAway) {
		t.Errorf("another monitor gave %v", err)
	}
}

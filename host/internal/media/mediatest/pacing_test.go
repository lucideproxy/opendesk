package mediatest

import (
	"errors"
	"slices"
	"testing"
	"time"
)

const recordedTime = 10 * time.Second

func record(hertz int, deliver func(index int) bool) Recording {
	began := time.Now()
	made := Recording{From: began, To: began.Add(recordedTime)}
	missed := 0
	for index := range hertz * int(recordedTime/time.Second) {
		at := began.Add(time.Duration(index) * time.Second / time.Duration(hertz))
		if !deliver(index) {
			missed++
			continue
		}
		made.Updates = append(made.Updates, Update{At: at, Missed: missed})
		made.Deliveries = append(made.Deliveries, Delivery{CapturedAt: at, ArrivedAt: at.Add(3 * time.Millisecond)})
		missed = 0
	}
	return made
}

func every(count int) func(int) bool { return func(index int) bool { return index%count == 0 } }

func allBut(count int) func(int) bool { return func(index int) bool { return index%count != count-1 } }

func TestPacingComparesPicturesWithWhatTheScreenShowed(t *testing.T) {
	still := record(120, every(1))
	still.Updates, still.Deliveries = still.Updates[:600], still.Deliveries[:600]
	skippingWhileUnsteady := record(120, every(4))
	skippingWhileUnsteady.Updates = skippingWhileUnsteady.Updates[:150]
	skippingWhileUnsteady.Deliveries = skippingWhileUnsteady.Deliveries[:150]
	cases := map[string]struct {
		recorded    Recording
		hertz, fps  int
		wanted      []error
		mostMissing int
		stalls      bool
	}{
		"every update":                    {record(60, every(1)), 60, 60, nil, 0, false},
		"144 Hz limited to 120":           {record(144, allBut(6)), 144, 120, nil, 2, false},
		"144 Hz limited to 60":            {record(144, func(index int) bool { return index*5/12 != (index-1)*5/12 || index == 0 }), 144, 60, nil, 2, false},
		"120 Hz limited to 60":            {record(120, every(2)), 120, 60, nil, 2, false},
		"60 Hz with room for 120":         {record(60, every(1)), 60, 120, nil, 0, false},
		"half of 144 Hz instead of 120":   {record(144, every(2)), 144, 120, []error{ErrSkipping}, 481, false},
		"a steady 30 of 120":              {record(120, every(4)), 120, 120, []error{ErrSkipping}, 900, true},
		"a steady 60 of 120":              {record(120, every(2)), 120, 120, []error{ErrSkipping}, 600, true},
		"a film with 30 pictures":         {record(30, every(1)), 120, 120, []error{ErrUnsteady}, 0, false},
		"a screen that stops":             {still, 120, 120, []error{ErrUnsteady}, 0, false},
		"skipping on an unsteady screen":  {skippingWhileUnsteady, 120, 120, []error{ErrSkipping, ErrUnsteady}, 450, true},
		"123 Hz that ignores the limit":   {record(123, every(1)), 123, 120, []error{ErrTooFast}, 0, false},
		"nothing at all":                  {Recording{From: time.Now(), To: time.Now().Add(time.Second)}, 60, 60, []error{ErrUnsteady}, 0, false},
		"an unknown refresh rate of zero": {record(60, every(1)), 0, 60, []error{ErrUnsteady}, 0, false},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			measured := test.recorded.Pacing(test.hertz, test.fps)
			problem := measured.Problem()
			for _, kind := range []error{ErrSkipping, ErrTooFast, ErrUnsteady} {
				if wanted := slices.Contains(test.wanted, kind); errors.Is(problem, kind) != wanted {
					t.Errorf("%q is reported: %v, want %v (%+v)", kind, !wanted, wanted, measured)
				}
			}
			if missing := measured.Reachable - measured.Delivered; missing > test.mostMissing {
				t.Errorf("%d pictures are missing, want at most %d", missing, test.mostMissing)
			}
			if (measured.Stalls > 0) != test.stalls {
				t.Errorf("found %d stalls", measured.Stalls)
			}
		})
	}
}

func TestPacingMeasuresGapsAndDelaysOnTheirOwn(t *testing.T) {
	recorded := record(60, func(index int) bool { return index != 40 && index != 70 && index != 71 })
	last := &recorded.Deliveries[len(recorded.Deliveries)-1]
	last.ArrivedAt, last.EncodeTime = last.CapturedAt.Add(16*time.Millisecond), 15*time.Millisecond
	recorded.Deliveries = append(recorded.Deliveries, *last)
	measured := recorded.Pacing(60, 60)
	if measured.Updates != 600 || measured.Reachable != 600 || measured.Delivered != 597 || measured.Stalls != 2 {
		t.Errorf("measured %+v", measured)
	}
	if want := time.Second / 20; (measured.Gap.Worst - want).Abs() > time.Microsecond {
		t.Errorf("the longest gap is %v, want %v", measured.Gap.Worst, want)
	}
	if want := time.Second / 60; (measured.UpdateGap.Worst - want).Abs() > time.Microsecond {
		t.Errorf("the screen paused for %v, want %v", measured.UpdateGap.Worst, want)
	}
	if measured.Age.Median != 3*time.Millisecond || measured.Age.Worst != 16*time.Millisecond {
		t.Errorf("the pictures were %v old", measured.Age)
	}
	if measured.Encode.Worst != 15*time.Millisecond {
		t.Errorf("encoding took %v", measured.Encode)
	}
}

func TestAMonitorHasToBeFastEnough(t *testing.T) {
	for _, fast := range [][2]int{{59, 60}, {60, 60}, {119, 120}, {144, 120}} {
		if !Reaches(fast[0], fast[1]) {
			t.Errorf("%d Hz is too slow for %d fps", fast[0], fast[1])
		}
	}
	for _, slow := range [][2]int{{60, 120}, {100, 120}, {30, 60}} {
		if Reaches(slow[0], slow[1]) {
			t.Errorf("%d Hz is fast enough for %d fps", slow[0], slow[1])
		}
	}
}

func TestOnlyTheRecordedTimeCounts(t *testing.T) {
	recorded := record(60, every(1))
	recorded.From, recorded.To = recorded.From.Add(2*time.Second), recorded.To.Add(-3*time.Second)
	measured := recorded.Pacing(60, 60)
	if measured.Updates != 300 || measured.Delivered != 300 || measured.Wanted != 300 || measured.Problem() != nil {
		t.Errorf("measured %+v", measured)
	}
}

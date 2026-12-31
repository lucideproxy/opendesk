package paneltest

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/tray"
	"github.com/lucideproxy/opendesk/host/internal/tray/panel"
)

const (
	patience  = 5 * time.Second
	quietTime = 20 * time.Millisecond
)

type Recorder struct {
	Asked  []panel.Confirmation
	Answer bool
	events chan string
}

func NewRecorder() *Recorder { return &Recorder{events: make(chan string, 32), Answer: true} }

func (r *Recorder) Record(event string) { r.events <- event }

func (r *Recorder) Effects(words panel.Words) panel.Effects {
	record := func(event string) func() { return func() { r.Record(event) } }
	return panel.Effects{
		Words: words,
		Actions: tray.Actions{
			StartOver:           record("start over"),
			Pair:                record("pair"),
			PairWithApp:         record("pair with app"),
			Unpair:              record("unpair"),
			Disconnect:          record("disconnect"),
			RemoveAccess:        func(id string) { r.Record("remove " + id) },
			DismissNotice:       func(id string) { r.Record("dismiss notice " + id) },
			SetStartAtLogin:     func(on bool) { r.Record("start at login " + strconv.FormatBool(on)) },
			CheckStartAtLogin:   record("check start at login"),
			SetVirtualMonitor:   func(on bool) { r.Record("virtual monitor " + strconv.FormatBool(on)) },
			SetSoundSharing:     func(on bool) { r.Record("sound sharing " + strconv.FormatBool(on)) },
			SaveSoundSharing:    record("save sound sharing"),
			SetAutomaticUpdates: func(on bool) { r.Record("automatic updates " + strconv.FormatBool(on)) },
			CheckForUpdates:     record("check for updates"),
			InstallUpdate:       record("install update"),
			Quit:                record("quit"),
		},
		Copy:    func(text string) { r.Record("copy " + text) },
		OpenURL: func(url string) { r.Record("open " + url) },
		Confirm: func(asked panel.Confirmation) bool {
			r.Asked = append(r.Asked, asked)
			return r.Answer
		},
		EditServer:   record("edit server"),
		KeepServer:   record("keep server"),
		SubmitServer: func(address string) { r.Record("submit " + address) },
		ShowHome:     record("show home"),
		ShowSettings: record("show settings"),
	}
}

func (r *Recorder) Expect(t *testing.T, want ...string) {
	t.Helper()
	got := r.receive(t, len(want))
	select {
	case extra := <-r.events:
		got = append(got, extra)
	case <-time.After(quietTime):
	}
	if !slices.Equal(got, want) {
		t.Errorf("effects %q, want %q", got, want)
	}
}

func (r *Recorder) ExpectAnyOrder(t *testing.T, want ...string) {
	t.Helper()
	got := r.receive(t, len(want))
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("effects %q, want %q", got, want)
	}
}

func (r *Recorder) receive(t *testing.T, count int) []string {
	t.Helper()
	var got []string
	for range count {
		got = append(got, Receive(t, r.events))
	}
	return got
}

func Receive[T any](t *testing.T, channel <-chan T) T {
	t.Helper()
	select {
	case value := <-channel:
		return value
	case <-time.After(patience):
		t.Fatal("nothing arrived")
		panic("unreachable")
	}
}

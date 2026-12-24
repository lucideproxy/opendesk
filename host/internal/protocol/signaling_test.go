package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestSignalingFixtures(t *testing.T) {
	var fixture struct {
		ToHost   []json.RawMessage `json:"toHost"`
		ToViewer []json.RawMessage `json:"toViewer"`
		Invalid  []struct {
			Name    string          `json:"name"`
			To      string          `json:"to"`
			Message json.RawMessage `json:"message"`
		} `json:"invalid"`
	}
	readFixture(t, "signaling.json", &fixture)
	assertRoundTrips(t, fixture.ToHost, ParseToHost)
	assertRoundTrips(t, fixture.ToViewer, ParseToViewer)
	if len(fixture.Invalid) == 0 {
		t.Fatal("no invalid fixtures")
	}
	for _, item := range fixture.Invalid {
		parse := map[string]func([]byte) (Message, error){"host": ParseToHost, "viewer": ParseToViewer}[item.To]
		if message, err := parse(item.Message); err == nil {
			t.Errorf("%s was accepted as %T", item.Name, message)
		}
	}
}

func TestHostRefusesMessagesMeantForViewers(t *testing.T) {
	message, err := Encode(SessionReject{SessionID: "session_0123456789AB", Code: RejectBusy})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseToHost(message); err == nil {
		t.Fatal("accepted a viewer message")
	}
}

func TestOversizedMessagesAreRefused(t *testing.T) {
	padded := append([]byte(`{"type":"session.end","sessionId":"session_0123456789AB","code":"viewer-left"}`),
		bytes.Repeat([]byte(" "), MaxMessageBytes)...)
	if _, err := ParseToHost(padded); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("parse returned %v", err)
	}
	if _, err := Encode(SessionOffer{SDP: strings.Repeat("x", MaxMessageBytes)}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("encode returned %v", err)
	}
}

func TestRequestLimits(t *testing.T) {
	valid := `{"type":"session.request","sessionId":"session_0123456789AB","attempt":1,"route":"direct","grant":"a.b.c",` +
		`"challenge":"WlpaWlpaWlpaWlpaWlpaWlpaWlpaWlpaWlpaWlpaWlo",` +
		`"video":{"codecs":["h264-high"],"maxWidth":1920,"maxHeight":1080,"maxFps":60}}`
	if _, err := ParseToHost([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`["h264-high"]`, `[]`},
		{`["h264-high"]`, `["av1"]`},
		{`1920`, `100`},
		{`"maxFps":60`, `"maxFps":1000`},
		{`"a.b.c"`, `"` + strings.Repeat("a", 4096) + `.b.c"`},
		{`"attempt":1`, `"attempt":1000001`},
		{`"route"`, `"iceServers":[{"urls":["http://x"]}],"route"`},
		{`"route"`, `"browser":null,"route"`},
		{`"route"`, `"browser":{"label":"Phone"},"route"`},
		{`"route"`, `"browser":{"label":" ","signedInAt":1},"route"`},
		{`"route"`, `"browser":{"label":"Phone","signedInAt":-1},"route"`},
	} {
		if _, err := ParseToHost([]byte(strings.Replace(valid, change[0], change[1], 1))); err == nil {
			t.Errorf("accepted %.60s", change[1])
		}
	}
}

func TestCandidateMayBeNullButNotMissing(t *testing.T) {
	const prefix = `{"type":"session.candidate","sessionId":"session_0123456789AB","attempt":1`
	message, err := ParseToHost([]byte(prefix + `,"candidate":null}`))
	if err != nil || message.(SessionCandidate).Candidate != nil {
		t.Fatalf("%v %v", message, err)
	}
	if _, err := ParseToHost([]byte(prefix + `}`)); err == nil {
		t.Fatal("accepted a missing candidate")
	}
	nullable := `,"candidate":{"candidate":"","sdpMid":null,"sdpMLineIndex":null,"usernameFragment":null}}`
	if _, err := ParseToHost([]byte(prefix + nullable)); err != nil {
		t.Fatal(err)
	}
}

package protocol

import (
	"strings"
	"testing"
)

func TestPairingCodeFixtures(t *testing.T) {
	var fixture struct {
		Code struct {
			Lookup string `json:"lookup"`
			Secret string `json:"secret"`
		} `json:"code"`
		Printed string   `json:"printed"`
		Typed   []string `json:"typed"`
	}
	readFixture(t, "pairing.json", &fixture)
	want := PairingCode{Lookup: fixture.Code.Lookup, Secret: fixture.Code.Secret}
	if want.Printed() != fixture.Printed {
		t.Fatalf("printed as %s", want.Printed())
	}
	for _, typed := range append(fixture.Typed, fixture.Printed) {
		if code, err := ParsePairingCode(typed); err != nil || code != want {
			t.Errorf("%q parsed to %+v, %v", typed, code, err)
		}
	}
}

func TestMalformedCodesAreRefused(t *testing.T) {
	for _, text := range []string{"", "ABCDE", strings.Repeat("U", 20), strings.Repeat("A", 21), strings.Repeat("é", 10)} {
		if _, err := ParsePairingCode(text); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}

func TestNewPairingCodesAreValidAndDistinct(t *testing.T) {
	first, second := NewPairingCode(), NewPairingCode()
	if first == second {
		t.Fatal("codes repeat")
	}
	if parsed, err := ParsePairingCode(first.Printed()); err != nil || parsed != first {
		t.Fatalf("%+v %v", parsed, err)
	}
}

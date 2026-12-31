package protocol

import (
	"encoding/hex"
	"encoding/json"
	"testing"
)

func TestGamepadFixtures(t *testing.T) {
	var fixture struct {
		FromViewer        []json.RawMessage `json:"fromViewer"`
		FromHost          []json.RawMessage `json:"fromHost"`
		InvalidFromViewer []json.RawMessage `json:"invalidFromViewer"`
		InvalidFromHost   []json.RawMessage `json:"invalidFromHost"`
		Packets           []struct {
			Packet GamepadPacket `json:"packet"`
			Hex    string        `json:"hex"`
		} `json:"packets"`
		InvalidPackets []string `json:"invalidPackets"`
	}
	readFixture(t, "gamepad.json", &fixture)
	assertRoundTrips(t, fixture.FromViewer, ParseControlFromViewer)
	assertRoundTrips(t, fixture.FromHost, ParseControlFromHost)
	assertRefused(t, fixture.InvalidFromViewer, ParseControlFromViewer)
	assertRefused(t, fixture.InvalidFromHost, ParseControlFromHost)
	if len(fixture.Packets) == 0 || len(fixture.InvalidPackets) == 0 {
		t.Fatal("no packets")
	}
	for _, item := range fixture.Packets {
		if encoded := hex.EncodeToString(item.Packet.Encode()); encoded != item.Hex {
			t.Errorf("%+v encoded to %s, want %s", item.Packet, encoded, item.Hex)
		}
		data, err := hex.DecodeString(item.Hex)
		if err != nil {
			t.Fatal(err)
		}
		if packet, err := DecodeGamepad(data); err != nil || packet != item.Packet {
			t.Errorf("%s decoded to %+v, %v", item.Hex, packet, err)
		}
		if packet, err := DecodePointer(data); err == nil {
			t.Errorf("%s was read as the pointer packet %+v", item.Hex, packet)
		}
	}
	for _, text := range fixture.InvalidPackets {
		data, err := hex.DecodeString(text)
		if err != nil {
			t.Fatal(err)
		}
		if packet, err := DecodeGamepad(data); err == nil {
			t.Errorf("%q decoded to %+v", text, packet)
		}
	}
}

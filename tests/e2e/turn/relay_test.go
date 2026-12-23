package main

import (
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/pion/turn/v5"
)

const secret = "secret"

func startTestRelay(t *testing.T) (*relay, string) {
	t.Helper()
	relay, err := startRelay(net.ParseIP("127.0.0.1"), "dididesk.test", secret)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := relay.server.Close(); err != nil {
			t.Error(err)
		}
	})
	port, err := relay.port()
	if err != nil {
		t.Fatal(err)
	}
	return relay, net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
}

func connect(t *testing.T, server, user string) *turn.Client {
	t.Helper()
	username, password, err := turn.GenerateLongTermTURNRESTCredentials(secret, user, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	client, err := turn.NewClient(&turn.ClientConfig{
		STUNServerAddr: server,
		TURNServerAddr: server,
		Username:       username,
		Password:       password,
		Conn:           conn,
		RTO:            20 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	if err := client.Listen(); err != nil {
		t.Fatal(err)
	}
	return client
}

func allocate(t *testing.T, client *turn.Client) net.PacketConn {
	t.Helper()
	allocation, err := client.Allocate()
	if err != nil {
		t.Fatal(err)
	}
	return allocation
}

func TestRelayStopsAnsweringWhenSwitchedOffAndRecovers(t *testing.T) {
	relay, server := startTestRelay(t)
	allocate(t, connect(t, server, "before"))

	relay.gate.switchTo(false)
	if _, err := connect(t, server, "during").Allocate(); err == nil {
		t.Fatal("relay that is off still answered")
	}

	relay.gate.switchTo(true)
	allocate(t, connect(t, server, "after"))
}

func TestRevokingAUserStopsOnlyThatUsersTraffic(t *testing.T) {
	relay, server := startTestRelay(t)
	revoked, kept := connect(t, server, "revoked"), connect(t, server, "kept")
	allocate(t, revoked)
	allocate(t, kept)

	relay.gate.revoke("revoked")

	if _, err := revoked.SendBindingRequest(); err == nil {
		t.Fatal("a revoked user still gets answers")
	}
	if _, err := kept.SendBindingRequest(); err != nil {
		t.Fatalf("another user was cut off too: %v", err)
	}
}

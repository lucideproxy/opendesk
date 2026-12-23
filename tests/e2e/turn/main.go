package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
)

func main() {
	address := flag.String("ip", "127.0.0.1", "IPv4 address that clients and peers use to reach the relay")
	realm := flag.String("realm", "dididesk.test", "TURN realm")
	secret := flag.String("secret", "", "shared secret for TURN REST credentials")
	flag.Parse()
	if err := run(*address, *realm, *secret, os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(address, realm, secret string, commands io.Reader, replies io.Writer) (err error) {
	ip := net.ParseIP(address)
	if ip == nil || secret == "" {
		return fmt.Errorf("need a valid -ip and a -secret")
	}
	relay, err := startRelay(ip, realm, secret)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, relay.server.Close()) }()
	port, err := relay.port()
	if err != nil {
		return err
	}
	if err := reply(replies, fmt.Sprintf("listening %d", port)); err != nil {
		return err
	}
	return obey(relay, commands, replies)
}

func reply(replies io.Writer, line string) error {
	if _, err := fmt.Fprintln(replies, line); err != nil {
		return fmt.Errorf("answer %q: %w", line, err)
	}
	return nil
}

func obey(relay *relay, commands io.Reader, replies io.Writer) error {
	lines := bufio.NewScanner(commands)
	for lines.Scan() {
		line := lines.Text()
		if err := apply(relay, line); err != nil {
			return err
		}
		if err := reply(replies, line); err != nil {
			return err
		}
	}
	return lines.Err()
}

func apply(relay *relay, command string) error {
	verb, user, _ := strings.Cut(command, " ")
	switch {
	case command == "off" || command == "on":
		relay.gate.switchTo(command == "on")
	case verb == "revoke" && user != "":
		relay.gate.revoke(user)
	default:
		return fmt.Errorf("unknown command %q", command)
	}
	return nil
}

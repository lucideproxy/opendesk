package config

import (
	"bufio"
	"bytes"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

var (
	ErrServer         = errors.New("server must be an address like https://desk.example.com, without a path")
	ErrInsecureServer = errors.New("server must use https, plain http works only for this computer itself")
)

func ParseTypedServer(text string) (string, error) {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	return ParseServer(text)
}

func ParseServer(text string) (string, error) {
	address, err := url.Parse(strings.TrimSpace(text))
	if err != nil || address.Hostname() == "" || address.User != nil || address.RawQuery != "" ||
		address.Fragment != "" || strings.Trim(address.Path, "/") != "" {
		return "", ErrServer
	}
	defaultPort, ok := map[string]string{"https": "443", "http": "80"}[address.Scheme]
	if !ok {
		return "", ErrServer
	}
	host, err := hostOnTheWire(strings.ToLower(address.Hostname()))
	if err != nil {
		return "", ErrServer
	}
	if address.Scheme == "http" && !isLoopback(host) {
		return "", ErrInsecureServer
	}
	port := address.Port()
	switch {
	case port != "" && port != defaultPort:
		host = net.JoinHostPort(host, port)
	case strings.Contains(host, ":"):
		host = "[" + host + "]"
	}
	return address.Scheme + "://" + host, nil
}

func hostOnTheWire(host string) (string, error) {
	if strings.IndexFunc(host, func(letter rune) bool { return letter > unicode.MaxASCII }) < 0 {
		return host, nil
	}
	var sent bytes.Buffer
	if err := (&http.Request{URL: &url.URL{Host: host}}).Write(&sent); err != nil {
		return "", err
	}
	received, err := http.ReadRequest(bufio.NewReader(&sent))
	if err != nil {
		return "", err
	}
	return received.Host, nil
}

func isLoopback(host string) bool { return host == "localhost" || net.ParseIP(host).IsLoopback() }

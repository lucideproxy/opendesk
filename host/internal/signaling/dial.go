package signaling

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/lucideproxy/opendesk/host/internal/formfactor"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const (
	dialTimeout     = 15 * time.Second
	maxRefusalBytes = 1024

	formFactorHeader = "X-OpenDesk-Form-Factor"

	closeReplaced websocket.StatusCode = 4000
	closeRemoved  websocket.StatusCode = 4001
)

var (
	ErrUnauthorized   = errors.New("the server refused this computer, check that its clock is right")
	ErrUnknownMachine = errors.New("the server doesn't know this computer, trying again every few minutes")
	ErrReplaced       = errors.New("another copy of the host is connected as this computer")
	ErrRemoved        = errors.New("this computer was removed from the server, pair it again")
	errSubprotocol    = errors.New("the server doesn't speak " + protocol.SignalingVersion)
)

func (c *Client) dial(ctx context.Context) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	token, err := trust.HostClaim{Origin: c.config.Server, MachineID: c.config.MachineID}.
		SignNow(c.config.Key)
	if err != nil {
		return nil, fmt.Errorf("sign host token: %w", err)
	}
	address := "ws" + strings.TrimPrefix(c.config.Server, "http") +
		"/api/signal/" + c.config.MachineID + "?role=" + string(protocol.RoleHost)
	header := http.Header{}
	switch c.config.FormFactor {
	case formfactor.Laptop, formfactor.Desktop, formfactor.AllInOne, formfactor.Mini, formfactor.Studio:
		header.Set(formFactorHeader, string(c.config.FormFactor))
	}
	conn, response, err := websocket.Dial(ctx, address, &websocket.DialOptions{
		HTTPClient: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		HTTPHeader:   header,
		Subprotocols: []string{protocol.SignalingVersion, protocol.AuthPrefix + token},
	})
	if err != nil {
		return nil, describeRefusal(response, err)
	}
	if conn.Subprotocol() != protocol.SignalingVersion {
		return nil, errors.Join(errSubprotocol, conn.CloseNow())
	}
	conn.SetReadLimit(protocol.MaxMessageBytes)
	return conn, nil
}

func describeRefusal(response *http.Response, err error) error {
	if response == nil {
		return fmt.Errorf("reach the server: %w", err)
	}
	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrUnauthorized
	case http.StatusNotFound:
		if namesUnknownMachine(response.Body) {
			return ErrUnknownMachine
		}
	}
	return fmt.Errorf("the server answered with status %d", response.StatusCode)
}

func namesUnknownMachine(body io.Reader) bool {
	data, err := io.ReadAll(io.LimitReader(body, maxRefusalBytes))
	if err != nil {
		return false
	}
	code, err := protocol.ParseApiError(data)
	return err == nil && code == protocol.ApiNotFound
}

func describeClose(err error) error {
	switch websocket.CloseStatus(err) {
	case closeReplaced:
		return ErrReplaced
	case closeRemoved:
		return ErrRemoved
	default:
		return fmt.Errorf("signaling connection ended: %w", err)
	}
}

func (c *Client) retryDelay(err error, backoff *Backoff) time.Duration {
	switch {
	case errors.Is(err, ErrReplaced), errors.Is(err, ErrUnknownMachine):
		return jitter(c.config.Timing.StandbyRetry)
	case errors.Is(err, ErrUnauthorized):
		return jitter(c.config.Timing.LongestRetry)
	default:
		return backoff.Next()
	}
}

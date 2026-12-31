package signaling

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/formfactor"
	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const outboxSize = 256

var (
	ErrOffline = errors.New("signaling is offline")
	ErrBacklog = errors.New("signaling can't keep up")
)

type Timing struct {
	PingInterval time.Duration
	PongDeadline time.Duration
	FirstRetry   time.Duration
	LongestRetry time.Duration

	StandbyRetry time.Duration
}

var DefaultTiming = Timing{
	PingInterval: 10 * time.Second,
	PongDeadline: 10 * time.Second,
	FirstRetry:   time.Second,
	LongestRetry: 30 * time.Second,

	StandbyRetry: 5 * time.Minute,
}

type Config struct {
	Server     string
	MachineID  string
	Key        trust.SigningKey
	FormFactor formfactor.FormFactor
	Timing     Timing
	Log        *slog.Logger
	Handle     func(protocol.Message)
	OnOnline   func()
	OnOffline  func(error)
}

type Client struct {
	config Config
	lock   sync.Mutex
	outbox chan []byte
}

func New(config Config) *Client { return &Client{config: config} }

func (c *Client) Send(message protocol.Message) error {
	data, err := protocol.Encode(message)
	if err != nil {
		return err
	}
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.outbox == nil {
		return ErrOffline
	}
	select {
	case c.outbox <- data:
		return nil
	default:
		return ErrBacklog
	}
}

func (c *Client) Run(ctx context.Context) error {
	backoff := Backoff{Base: c.config.Timing.FirstRetry, Limit: c.config.Timing.LongestRetry}
	for {
		err := c.connect(ctx, backoff.Reset)
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, ErrRemoved) {
			c.config.OnOffline(err)
			return err
		}
		delay := c.retryDelay(err, &backoff)
		c.config.Log.Warn("signaling is offline", "error", err, "retryIn", delay)
		c.config.OnOffline(err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
}

func (c *Client) connect(ctx context.Context, onReady func()) error {
	conn, err := c.dial(ctx)
	if err != nil {
		return err
	}
	link := newLink(conn, c.config.Timing)
	c.setOutbox(link.outbox)
	defer c.setOutbox(nil)
	return link.run(ctx, func(data []byte) {
		message, err := protocol.ParseToHost(data)
		if err != nil {
			c.config.Log.Warn("ignored a signaling message", "error", err)
			return
		}
		switch message := message.(type) {
		case protocol.ServerReady:
			onReady()
			c.config.Log.Info("signaling is online")
			c.config.OnOnline()
		case protocol.ServerError:
			c.config.Log.Warn("the server reported an error", "code", message.Code)
		}
		c.config.Handle(message)
	})
}

func (c *Client) setOutbox(outbox chan []byte) {
	c.lock.Lock()
	defer c.lock.Unlock()
	c.outbox = outbox
}

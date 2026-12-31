package app

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/tray"
)

var statusWords = map[tray.Status]string{
	tray.StatusUnpaired:  "unpaired",
	tray.StatusOffline:   "offline",
	tray.StatusReady:     "ready",
	tray.StatusConnected: "connected",
}

type console struct {
	output  io.Writer
	lock    sync.Mutex
	waiting []tray.State
	wake    chan struct{}
	printed map[string]string
}

func newConsole(output io.Writer) *console {
	return &console{output: output, wake: make(chan struct{}, 1), printed: map[string]string{}}
}

func (c *console) Update(state tray.State) {
	c.lock.Lock()
	c.waiting = append(c.waiting, state)
	c.lock.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *console) Run(ctx context.Context, actions tray.Actions) error {
	var pending string
	var retry <-chan time.Time
	acknowledge := func() {
		actions.DismissNotice(pending)
		retry = time.After(storeRetryDelay)
	}
	for {
		for _, state := range c.take() {
			if err := c.print(state); err != nil {
				return err
			}
			if state.NoticeID != pending {
				pending, retry = state.NoticeID, nil
				if pending != "" {
					acknowledge()
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-c.wake:
		case <-retry:
			acknowledge()
		}
	}
}

func (c *console) take() []tray.State {
	c.lock.Lock()
	defer c.lock.Unlock()
	states := c.waiting
	c.waiting = nil
	return states
}

func (c *console) print(state tray.State) error {
	for _, line := range []struct{ name, value string }{
		{"STATUS", statusWords[state.Status]},
		{"SIGN_IN_URL", state.SignInURL},
		{"NOTICE", state.Notice},
		{"PROBLEM", state.Problem},
	} {
		if c.printed[line.name] == line.value {
			continue
		}
		c.printed[line.name] = line.value
		if line.value == "" {
			continue
		}
		if err := printLine(c.output, line.name, line.value); err != nil {
			return err
		}
	}
	return nil
}

func printLine(output io.Writer, name, value string) error {
	if _, err := fmt.Fprintf(output, "OPENDESK_%s=%s\n", name, strings.Join(strings.Fields(value), " ")); err != nil {
		return fmt.Errorf("print %s: %w", strings.ToLower(name), err)
	}
	return nil
}

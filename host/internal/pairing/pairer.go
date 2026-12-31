package pairing

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/signaling"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const (
	firstRestart   = 5 * time.Second
	longestRestart = 5 * time.Minute

	shortestLifetime = time.Minute
)

type Pairer struct {
	Vault     *Vault
	Server    string
	Name      string
	Platform  protocol.Platform
	ForApp    bool
	Log       *slog.Logger
	OnCode    func(code string, expiresAt time.Time)
	OnSignIn  func(address string)
	OnProblem func(error)

	restart signaling.Backoff
	poll    time.Duration
}

func (p *Pairer) Run(ctx context.Context) (*Machine, error) {
	if p.restart == (signaling.Backoff{}) {
		p.restart = signaling.Backoff{Base: firstRestart, Limit: longestRestart}
	}
	for {
		startedAt := time.Now()
		candidate, err := p.Vault.NewCandidate(p.Name, p.Platform)
		if err != nil {
			return nil, err
		}
		issuer, err := p.offer(ctx, candidate)
		switch {
		case err == nil:
			return p.Vault.Adopt(candidate, p.Server, issuer)
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case errors.Is(err, ErrExpired) && p.ForApp:
			p.Log.Info("the pairing code expired")
			return nil, err
		case errors.Is(err, ErrExpired) && time.Since(startedAt) > shortestLifetime:
			p.Log.Info("the authorization request expired, making a new one")
			p.restart.Reset()
			continue
		}
		delay := max(p.restart.Next(), retryAfter(err))
		p.Log.Warn("pairing did not succeed", "error", err, "retryIn", delay)
		p.OnProblem(err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
}

func (p *Pairer) offer(ctx context.Context, candidate Candidate) (trust.Issuer, error) {
	generate := protocol.NewPairingCode
	if p.OnSignIn != nil {
		generate = protocol.NewHostLogin
	}
	pending, err := start(ctx, p.Server, candidate, generate)
	if err != nil {
		return trust.Issuer{}, err
	}
	if p.poll != 0 {
		pending.interval = p.poll
	}
	if p.OnSignIn == nil {
		p.OnCode(pending.Code.Printed(), pending.ExpiresAt)
	} else {
		p.OnSignIn(p.Server + "/add#login=" + pending.Code.Lookup + "." + pending.Code.Secret)
	}
	issuer, err := pending.Wait(ctx)
	if err == nil && !p.expects(issuer.Kind) {
		return trust.Issuer{}, ErrBadProof
	}
	return issuer, err
}

func (p *Pairer) expects(kind protocol.IssuerKind) bool {
	switch {
	case p.OnSignIn != nil:
		return kind == protocol.IssuerDevice
	case p.ForApp:
		return kind == protocol.IssuerProject
	default:
		return true
	}
}

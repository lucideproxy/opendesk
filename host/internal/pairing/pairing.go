package pairing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const (
	Lifetime           = 5 * time.Minute
	pollInterval       = 2 * time.Second
	expiryGrace        = requestTimeout
	maxLookupConflicts = 5
)

var (
	ErrExpired  = errors.New("pairing code expired")
	ErrBadProof = errors.New("could not verify who requested access, so nothing was trusted")
)

type Pending struct {
	Code      protocol.PairingCode
	ExpiresAt time.Time

	api       api
	prover    trust.PairingProver
	host      trust.HostIdentity
	pairingID string
	pollToken string
	interval  time.Duration
	grace     time.Duration
}

func Begin(ctx context.Context, server string, candidate Candidate) (*Pending, error) {
	return start(ctx, server, candidate, protocol.NewPairingCode)
}

func start(ctx context.Context, server string, candidate Candidate, generate func() protocol.PairingCode) (*Pending, error) {
	client := newAPI(server)
	for conflicts := 0; ; conflicts++ {
		pending, err := begin(ctx, client, candidate, generate)
		var failure *apiError
		if errors.As(err, &failure) && failure.code == protocol.ApiConflict && conflicts < maxLookupConflicts {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("start pairing: %w", err)
		}
		return pending, nil
	}
}

func begin(ctx context.Context, client api, candidate Candidate, generate func() protocol.PairingCode) (*Pending, error) {
	host := candidate.HostIdentity
	hostToken, err := trust.HostClaim{Origin: client.server, MachineID: host.MachineID}.SignNow(candidate.Key)
	if err != nil {
		return nil, fmt.Errorf("sign host token: %w", err)
	}
	code := generate()
	prover, err := trust.NewPairingProver(code)
	if err != nil {
		return nil, err
	}
	expiresAt := time.Now().Add(Lifetime)
	created, err := client.create(ctx, hostToken, protocol.CreatePairingRequest{
		MachineID: host.MachineID,
		Lookup:    code.Lookup,
		HostKey:   host.HostKey,
		Name:      host.Name,
		Platform:  host.Platform,
		HostProof: prover.ProveHost(host),
	})
	if err != nil {
		return nil, err
	}
	return &Pending{
		Code: code, ExpiresAt: expiresAt,
		api: client, prover: prover, host: host,
		pairingID: created.PairingID, pollToken: created.PollToken, interval: pollInterval, grace: expiryGrace,
	}, nil
}

func (p *Pending) Wait(ctx context.Context) (trust.Issuer, error) {
	ctx, cancel := context.WithDeadlineCause(ctx, p.ExpiresAt.Add(p.grace), ErrExpired)
	defer cancel()
	delay := p.interval
	for {
		select {
		case <-ctx.Done():
			return trust.Issuer{}, context.Cause(ctx)
		case <-time.After(delay):
		}
		status, err := p.api.status(ctx, p.pairingID, p.pollToken)
		delay = max(p.interval, min(retryAfter(err), time.Until(p.ExpiresAt)+p.interval))
		if err := pollFailure(err); err != nil {
			return trust.Issuer{}, err
		}
		if status.Claim != nil {
			return p.accept(*status.Claim)
		}
	}
}

func (p *Pending) accept(claim protocol.PairingClaim) (trust.Issuer, error) {
	issuer := trust.Issuer{Key: claim.IssuerKey, Kind: claim.IssuerKind, AddedAt: time.Now().Unix()}
	if claim.MachineID != p.host.MachineID || !p.prover.VerifyClaim(p.host, issuer, claim.Proof) {
		return trust.Issuer{}, ErrBadProof
	}
	return issuer, nil
}

func pollFailure(err error) error {
	var failure *apiError
	if !errors.As(err, &failure) || failure.temporary() {
		return nil
	}
	if failure.status == http.StatusNotFound || failure.status == http.StatusGone ||
		failure.code == protocol.ApiExpired {
		return ErrExpired
	}
	return fmt.Errorf("check pairing: %w", failure)
}

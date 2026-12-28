package session

import (
	"errors"
	"fmt"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

var errUntrusted = errors.New("the grant's issuer is not trusted")

type Authority struct {
	MachineID string
	Key       trust.SigningKey
	Access    *trust.Access
}

type viewer struct {
	trust.Grant
	kind protocol.IssuerKind
	name string
}

func (v viewer) isSameUserAs(other viewer) bool {
	if v.kind == protocol.IssuerDevice {
		return other.kind == protocol.IssuerDevice
	}
	return v.kind == other.kind && v.Issuer == other.Issuer && v.Subject == other.Subject
}

func (a Authority) admit(request protocol.SessionRequest, now time.Time) (admitted viewer, added bool, err error) {
	issuerKey, err := trust.ReadIssuer(request.Grant)
	if err != nil {
		return viewer{}, false, fmt.Errorf("read the grant's issuer: %w", err)
	}
	if issuer, trusted := a.Access.Find(issuerKey); trusted {
		admitted, err = a.checkGrant(request.Grant, issuer, now)
		return admitted, false, err
	}
	browser := request.Browser
	if browser == nil || browser.Key != issuerKey || !a.Access.BelongsToAccount() {
		return viewer{}, false, errUntrusted
	}
	issuer := trust.Issuer{
		Key: browser.Key, Kind: protocol.IssuerDevice, Label: browser.Label,
		AddedAt: now.Unix(), SignedInAt: browser.SignedInAt,
	}
	admitted, err = a.checkGrant(request.Grant, issuer, now)
	if err != nil {
		return viewer{}, false, err
	}
	if err := a.Access.Add(issuer); err != nil {
		return viewer{}, false, fmt.Errorf("add the signed-in browser: %w", err)
	}
	return admitted, true, nil
}

func (a Authority) learnName(admitted *viewer, browser *protocol.SignedInBrowser) (learned bool, err error) {
	if browser == nil || browser.Key != admitted.Issuer || admitted.kind != protocol.IssuerDevice {
		return false, nil
	}
	learned, err = a.Access.NameUnnamed(browser.Key, browser.Label)
	if learned {
		admitted.name = browser.Label
	}
	return learned, err
}

func (a Authority) checkGrant(token string, issuer trust.Issuer, now time.Time) (viewer, error) {
	grant, err := trust.VerifyGrant(token, issuer.Key, a.MachineID, now)
	if err != nil {
		return viewer{}, fmt.Errorf("verify the grant: %w", err)
	}
	name := issuer.Name()
	if issuer.Kind == protocol.IssuerProject {
		name = grant.Subject
	}
	return viewer{Grant: grant, kind: issuer.Kind, name: name}, nil
}

func (a Authority) describe(kind trust.DescriptionKind, id sessionID, challenge, sdp string) trust.Description {
	return trust.Description{
		Kind: kind, MachineID: a.MachineID, SessionID: id.session, Attempt: id.attempt,
		Challenge: challenge, SDP: sdp,
	}
}

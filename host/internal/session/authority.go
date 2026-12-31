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

type admission struct {
	viewer   viewer
	newcomer *trust.Issuer
	label    string
}

func (a Authority) admit(request protocol.SessionRequest, now time.Time) (admission, error) {
	issuerKey, err := trust.ReadIssuer(request.Grant)
	if err != nil {
		return admission{}, fmt.Errorf("read the grant's issuer: %w", err)
	}
	browser := request.Browser
	isVouchedFor := browser != nil && browser.Key == issuerKey
	issuer, trusted := a.Access.Find(issuerKey)
	if !trusted {
		if !isVouchedFor || !a.Access.BelongsToAccount() {
			return admission{}, errUntrusted
		}
		issuer = trust.Issuer{
			Key: browser.Key, Kind: protocol.IssuerDevice, Label: browser.Label,
			AddedAt: now.Unix(), SignedInAt: browser.SignedInAt,
		}
	}
	admitted, err := a.checkGrant(request.Grant, issuer, now)
	switch {
	case err != nil:
		return admission{}, err
	case !trusted:
		return admission{viewer: admitted, newcomer: &issuer}, nil
	case isVouchedFor && issuer.Kind == protocol.IssuerDevice && issuer.Label == "":
		return admission{viewer: admitted, label: browser.Label}, nil
	default:
		return admission{viewer: admitted}, nil
	}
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

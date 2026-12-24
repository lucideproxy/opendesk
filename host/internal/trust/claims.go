package trust

import (
	"fmt"
	"slices"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/protocol/fields"
)

const (
	maxSubjectLength  = 256
	hostTokenLifetime = time.Minute
)

type Permission string

const (
	PermissionView    Permission = "view"
	PermissionControl Permission = "control"
)

type Grant struct {
	Issuer      string
	Subject     string
	MachineID   string
	ViewerKey   string
	Permissions []Permission
}

func (g Grant) CanControl() bool { return slices.Contains(g.Permissions, PermissionControl) }

type HostClaim struct {
	Origin    string
	MachineID string
}

type grantClaims struct {
	Version     int          `json:"v"`
	Subject     string       `json:"sub"`
	MachineID   string       `json:"aud"`
	ViewerKey   string       `json:"vk"`
	Permissions []Permission `json:"perm"`
	issued
}

type hostClaims struct {
	Version   int    `json:"v"`
	Origin    string `json:"aud"`
	MachineID string `json:"mid"`
	issued
}

func ReadIssuer(token string) (string, error) {
	_, _, _, claims, err := splitToken(token)
	if err != nil {
		return "", err
	}
	issuer := protocol.ReadPublicKey(claims, "iss")
	return issuer, claims.Err()
}

func (g Grant) Sign(key SigningKey, validity Validity) (string, error) {
	stamp, err := validity.issue(key, RandomID())
	if err != nil {
		return "", err
	}
	return signToken(grantToken, key, grantClaims{
		Version: tokenVersion, Subject: g.Subject, MachineID: g.MachineID,
		ViewerKey: g.ViewerKey, Permissions: g.Permissions, issued: stamp,
	})
}

func VerifyGrant(token, issuerKey, machineID string, now time.Time) (Grant, error) {
	claims, err := openToken(grantToken, token, issuerKey, machineID, now)
	if err != nil {
		return Grant{}, err
	}
	grant := Grant{
		Issuer:      issuerKey,
		Subject:     claims.StringUpTo("sub", maxSubjectLength),
		MachineID:   protocol.ReadID(claims, "aud"),
		ViewerKey:   protocol.ReadPublicKey(claims, "vk"),
		Permissions: fields.EachOf(claims, "perm", PermissionView, PermissionControl),
	}
	if grant.Subject == "" {
		claims.Fail("sub", "is empty")
	}
	if !slices.Contains(grant.Permissions, PermissionView) {
		claims.Fail("perm", "lacks view")
	}
	return grant, wrapClaims("grant", claims.Err())
}

func (h HostClaim) Sign(key SigningKey, validity Validity) (string, error) {
	return h.signWithID(key, validity, RandomID())
}

func (h HostClaim) SignNow(key SigningKey) (string, error) {
	return h.Sign(key, Validity{IssuedAt: time.Now(), Lifetime: hostTokenLifetime})
}

func (h HostClaim) signWithID(key SigningKey, validity Validity, id string) (string, error) {
	stamp, err := validity.issue(key, id)
	if err != nil {
		return "", err
	}
	return signToken(hostToken, key, hostClaims{
		Version: tokenVersion, Origin: h.Origin, MachineID: h.MachineID, issued: stamp,
	})
}

func VerifyHostToken(token, hostKey, origin string, now time.Time) (HostClaim, error) {
	claims, err := openToken(hostToken, token, hostKey, origin, now)
	if err != nil {
		return HostClaim{}, err
	}
	claim := HostClaim{Origin: origin, MachineID: protocol.ReadID(claims, "mid")}
	return claim, wrapClaims("host token", claims.Err())
}

func wrapClaims(kind string, err error) error {
	if err != nil {
		return fmt.Errorf("read %s: %w", kind, err)
	}
	return nil
}

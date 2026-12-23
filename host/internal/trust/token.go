package trust

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
	"github.com/lucideproxy/opendesk/host/internal/protocol/fields"
)

const (
	MaxTokenLifetime = 300 * time.Second
	clockTolerance   = 60 * time.Second
	tokenVersion     = 1
	signingAlgorithm = "EdDSA"
	maxUnixSeconds   = 1 << 40
)

var (
	ErrTokenFormat    = errors.New("token is malformed")
	ErrTokenType      = errors.New("token has the wrong type or algorithm")
	ErrTokenSignature = errors.New("token signature does not match")
	ErrTokenIssuer    = errors.New("token names another issuer")
	ErrTokenAudience  = errors.New("token is meant for someone else")
	ErrTokenTime      = errors.New("token is expired or not valid yet")
	ErrTokenLifetime  = errors.New("token lifetime is not allowed")
)

type tokenKind string

const (
	grantToken      tokenKind = "dididesk-grant+jwt"
	enrollmentToken tokenKind = "dididesk-enroll+jwt"
	hostToken       tokenKind = "dididesk-host+jwt"
)

type tokenHeader struct {
	Algorithm string    `json:"alg"`
	Type      tokenKind `json:"typ"`
}

type Validity struct {
	IssuedAt time.Time
	Lifetime time.Duration
}

type issued struct {
	Issuer    string `json:"iss"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	ID        string `json:"jti"`
}

func (v Validity) issue(key SigningKey, id string) (issued, error) {
	if v.Lifetime < time.Second || v.Lifetime > MaxTokenLifetime {
		return issued{}, ErrTokenLifetime
	}
	issuedAt := v.IssuedAt.Unix()
	return issued{
		Issuer:    key.PublicKey(),
		IssuedAt:  issuedAt,
		ExpiresAt: issuedAt + int64(v.Lifetime/time.Second),
		ID:        id,
	}, nil
}

func signToken(kind tokenKind, key SigningKey, claims any) (string, error) {
	header, err := json.Marshal(tokenHeader{Algorithm: signingAlgorithm, Type: kind})
	if err != nil {
		return "", fmt.Errorf("encode token header: %w", err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("encode token claims: %w", err)
	}
	message := base64url.EncodeToString(header) + "." + base64url.EncodeToString(payload)
	return message + "." + key.sign([]byte(message)), nil
}

func openToken(kind tokenKind, token, issuerKey, audience string, now time.Time) (*fields.Reader, error) {
	message, signature, header, claims, err := splitToken(token)
	if err != nil {
		return nil, err
	}
	if header.Has("crit") || header.String("alg") != signingAlgorithm || header.String("typ") != string(kind) {
		return nil, ErrTokenType
	}
	if !verifySignature(issuerKey, signature, []byte(message)) {
		return nil, ErrTokenSignature
	}
	if protocol.ReadPublicKey(claims, "iss") != issuerKey {
		return nil, ErrTokenIssuer
	}
	if claims.String("aud") != audience {
		return nil, ErrTokenAudience
	}
	claims.Integer("v", tokenVersion, tokenVersion)
	protocol.ReadID(claims, "jti")
	return claims, checkTimes(claims, now)
}

func checkTimes(claims *fields.Reader, now time.Time) error {
	issuedAt := time.Unix(claims.Integer("iat", 0, maxUnixSeconds), 0)
	expiresAt := time.Unix(claims.Integer("exp", 0, maxUnixSeconds), 0)
	if err := claims.Err(); err != nil {
		return fmt.Errorf("read token claims: %w", err)
	}
	if lifetime := expiresAt.Sub(issuedAt); lifetime <= 0 || lifetime > MaxTokenLifetime {
		return ErrTokenLifetime
	}
	if issuedAt.After(now.Add(clockTolerance)) || !now.Truncate(time.Second).Before(expiresAt.Add(clockTolerance)) {
		return ErrTokenTime
	}
	return nil
}

func splitToken(token string) (message, signature string, header, claims *fields.Reader, err error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", "", nil, nil, ErrTokenFormat
	}
	header, headerErr := openSegment(parts[0])
	claims, claimsErr := openSegment(parts[1])
	if headerErr != nil || claimsErr != nil {
		return "", "", nil, nil, ErrTokenFormat
	}
	return parts[0] + "." + parts[1], parts[2], header, claims, nil
}

func openSegment(segment string) (*fields.Reader, error) {
	data, err := base64url.DecodeString(segment)
	if err != nil {
		return nil, err
	}
	return fields.Open(data)
}

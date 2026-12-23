package protocol

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/lucideproxy/opendesk/host/internal/protocol/fields"
)

const (
	MaxMessageBytes  = 131_072
	maxTokenLength   = 4096
	maxNameLength    = 64
	SignalingVersion = "dididesk.v1"
	AuthPrefix       = "auth."
)

var (
	idPattern        = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
	digestPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$`)
	signaturePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{85}[AQgw]$`)
	tokenPattern     = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)
)

type Platform string

const (
	PlatformMacOS   Platform = "macos"
	PlatformWindows Platform = "windows"
	PlatformLinux   Platform = "linux"
)

type IssuerKind string

const (
	IssuerDevice  IssuerKind = "device"
	IssuerProject IssuerKind = "project"
)

func ReadID(r *fields.Reader, name string) string { return r.Match(name, idPattern) }

func ReadPublicKey(r *fields.Reader, name string) string { return r.Match(name, digestPattern) }

func ReadMachineName(r *fields.Reader, name string) string {
	value := strings.TrimSpace(r.String(name))
	if !IsMachineName(value) {
		r.Fail(name, "is not a usable name")
	}
	return value
}

func IsMachineName(value string) bool {
	length := fields.Length(value)
	return length > 0 && length <= maxNameLength &&
		value == strings.TrimSpace(value) && !strings.ContainsFunc(value, unicode.IsControl)
}

func readDigest(r *fields.Reader, name string) string { return r.Match(name, digestPattern) }

func readSignature(r *fields.Reader, name string) string { return r.Match(name, signaturePattern) }

func readToken(r *fields.Reader, name string) string {
	value := r.Match(name, tokenPattern)
	if len(value) > maxTokenLength {
		r.Fail(name, "is too long")
	}
	return value
}

func readIssuerKind(r *fields.Reader, name string) IssuerKind {
	return fields.OneOf(r, name, IssuerDevice, IssuerProject)
}

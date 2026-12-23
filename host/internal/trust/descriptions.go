package trust

import (
	"strconv"
	"strings"
)

type DescriptionKind string

const (
	Offer  DescriptionKind = "offer"
	Answer DescriptionKind = "answer"
)

type Description struct {
	Kind      DescriptionKind
	MachineID string
	SessionID string
	Attempt   int
	Challenge string
	SDP       string
}

func (d Description) Sign(key SigningKey) string { return key.sign(d.bytes()) }

func (d Description) Verify(publicKey, signature string) bool {
	return verifySignature(publicKey, signature, d.bytes())
}

func (d Description) bytes() []byte {
	return []byte(strings.Join([]string{
		"dididesk.sdp.v1",
		string(d.Kind),
		d.MachineID,
		d.SessionID,
		strconv.Itoa(d.Attempt),
		d.Challenge,
		d.SDP,
	}, "\n"))
}

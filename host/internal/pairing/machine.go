package pairing

import (
	"github.com/lucideproxy/opendesk/host/internal/trust"
)

type Candidate struct {
	trust.HostIdentity
	Key trust.SigningKey
}

type Machine struct {
	ID     string
	Name   string
	Server string
	Key    trust.SigningKey
	Access *trust.Access
}

func (m *Machine) IsAbandoned() bool {
	return !m.Access.BelongsToAccount() && len(m.Access.Issuers()) == 0
}

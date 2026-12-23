package trust

import "github.com/lucideproxy/opendesk/host/internal/protocol"

const pairingSalt = "dididesk.pair.v1"

type HostIdentity struct {
	MachineID string
	HostKey   string
	Name      string
	Platform  protocol.Platform
}

type PairingProver struct{ key []byte }

func NewPairingProver(code protocol.PairingCode) (PairingProver, error) {
	key, err := deriveKey([]byte(code.Secret), pairingSalt, code.Lookup)
	return PairingProver{key: key}, err
}

func (p PairingProver) ProveHost(host HostIdentity) string {
	return base64url.EncodeToString(computeMAC(p.key, hostParts(host)...))
}

func (p PairingProver) VerifyHost(host HostIdentity, proof string) bool {
	return matchesMAC(p.key, proof, hostParts(host)...)
}

func (p PairingProver) ProveClaim(host HostIdentity, issuer Issuer) string {
	return base64url.EncodeToString(computeMAC(p.key, claimParts(host, issuer)...))
}

func (p PairingProver) VerifyClaim(host HostIdentity, issuer Issuer, proof string) bool {
	return matchesMAC(p.key, proof, claimParts(host, issuer)...)
}

func hostParts(host HostIdentity) []string {
	return []string{"host", host.MachineID, host.HostKey, host.Name, string(host.Platform)}
}

func claimParts(host HostIdentity, issuer Issuer) []string {
	return []string{"claim", host.MachineID, host.HostKey, issuer.Key, string(issuer.Kind)}
}

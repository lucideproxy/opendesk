package trust

import (
	"crypto/rand"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

const recoverySalt = "dididesk.recovery.v1"

type RecoverySecret [protocol.RecoveryBytes]byte

type RecoveryKeys struct {
	SigningKey SigningKey
	MACKey     []byte
}

func NewRecoverySecret() RecoverySecret {
	var secret RecoverySecret
	rand.Read(secret[:])
	return secret
}

func (s RecoverySecret) Printed() string {
	return protocol.PrintRecoveryCode(s)
}

func (s RecoverySecret) Derive(machineID string) (RecoveryKeys, error) {
	seed, err := deriveKey(s[:], recoverySalt, "sign\n"+machineID)
	if err != nil {
		return RecoveryKeys{}, err
	}
	signingKey, err := SigningKeyFromSeed(seed)
	if err != nil {
		return RecoveryKeys{}, err
	}
	macKey, err := deriveKey(s[:], recoverySalt, "mac\n"+machineID)
	if err != nil {
		return RecoveryKeys{}, err
	}
	return RecoveryKeys{SigningKey: signingKey, MACKey: macKey}, nil
}

func (k RecoveryKeys) Access() RecoveryAccess {
	return RecoveryAccess{PublicKey: k.SigningKey.PublicKey(), MACKey: k.MACKey}
}

func ProveEnrolled(macKey []byte, machineID, hostKey, deviceKey string) string {
	return base64url.EncodeToString(computeMAC(macKey, enrolledParts(machineID, hostKey, deviceKey)...))
}

func VerifyEnrolled(macKey []byte, machineID, hostKey, deviceKey, proof string) bool {
	return matchesMAC(macKey, proof, enrolledParts(machineID, hostKey, deviceKey)...)
}

func enrolledParts(machineID, hostKey, deviceKey string) []string {
	return []string{"enrolled", machineID, hostKey, deviceKey}
}

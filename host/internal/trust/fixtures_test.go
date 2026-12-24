package trust

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/lucideproxy/opendesk/host/internal/protocol"
)

func readFixture(t *testing.T, name string, target any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../../shared/fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}

func decodeText(t *testing.T, text string) []byte {
	t.Helper()
	data, err := base64url.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPairingFixture(t *testing.T) {
	var fixture struct {
		Code protocol.PairingCode `json:"code"`
		Host struct {
			MachineID string            `json:"machineId"`
			HostKey   string            `json:"hostKey"`
			Name      string            `json:"name"`
			Platform  protocol.Platform `json:"platform"`
		} `json:"host"`
		HostProof string `json:"hostProof"`
		Claim     struct {
			IssuerKey  string              `json:"issuerKey"`
			IssuerKind protocol.IssuerKind `json:"issuerKind"`
		} `json:"claim"`
		ClaimProof string `json:"claimProof"`
	}
	readFixture(t, "pairing.json", &fixture)
	prover, err := NewPairingProver(fixture.Code)
	if err != nil {
		t.Fatal(err)
	}
	host := HostIdentity(fixture.Host)
	issuer := Issuer{Key: fixture.Claim.IssuerKey, Kind: fixture.Claim.IssuerKind}
	if proof := prover.ProveHost(host); proof != fixture.HostProof || !prover.VerifyHost(host, proof) {
		t.Fatalf("host proof is %s", proof)
	}
	if proof := prover.ProveClaim(host, issuer); proof != fixture.ClaimProof || !prover.VerifyClaim(host, issuer, proof) {
		t.Fatalf("claim proof is %s", proof)
	}
	issuer.Kind = protocol.IssuerProject
	if prover.VerifyClaim(host, issuer, fixture.ClaimProof) {
		t.Fatal("proof covers another issuer kind")
	}
	if prover.VerifyClaim(host, issuer, "") || prover.VerifyHost(host, fixture.HostProof[:20]) {
		t.Fatal("short proofs pass")
	}
}

func TestDescriptionFixtures(t *testing.T) {
	var cases []struct {
		Name        string `json:"name"`
		PublicKey   string `json:"publicKey"`
		Description struct {
			Kind      DescriptionKind `json:"kind"`
			MachineID string          `json:"machineId"`
			SessionID string          `json:"sessionId"`
			Attempt   int             `json:"attempt"`
			Challenge string          `json:"challenge"`
			SDP       string          `json:"sdp"`
		} `json:"description"`
		Signature string `json:"signature"`
		Valid     bool   `json:"valid"`
	}
	readFixture(t, "descriptions.json", &cases)
	var tokens tokenFixture
	readFixture(t, "tokens.json", &tokens)
	for _, item := range cases {
		description := Description(item.Description)
		if description.Verify(item.PublicKey, item.Signature) != item.Valid {
			t.Errorf("%s: verification is not %v", item.Name, item.Valid)
		}
		if item.Valid && description.Sign(tokens.key(t, "host")) != item.Signature {
			t.Errorf("%s: signature differs", item.Name)
		}
	}
}

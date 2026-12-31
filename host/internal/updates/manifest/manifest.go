package manifest

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	FileName    = "updates.json"
	MaxSize     = 64 << 10
	MaxFileSize = 512 << 20

	format   = 1
	maxFiles = 32
)

var signing = &ed25519.Options{Context: "opendesk updates"}

type File struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	Format  int             `json:"format"`
	Version string          `json:"version"`
	Files   map[string]File `json:"files"`
}

type envelope struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

func Name(version, system, architecture string) (string, error) {
	if err := CheckVersion(version); err != nil {
		return "", err
	}
	if architecture == "amd64" || architecture == "arm64" {
		switch system {
		case "windows":
			return "OpenDesk-" + version + "-windows-setup.exe", nil
		case "darwin":
			return "OpenDesk-" + version + "-" + architecture + ".zip", nil
		case "linux":
			return "opendesk-host-" + version + "-linux-" + architecture + ".tar.gz", nil
		}
	}
	return "", fmt.Errorf("there are no releases for %s on %s", system, architecture)
}

func Sign(version string, files map[string]File, key ed25519.PrivateKey) ([]byte, error) {
	content := Manifest{Format: format, Version: version, Files: files}
	if err := content.validate(); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(content)
	if err != nil {
		return nil, fmt.Errorf("encode the manifest: %w", err)
	}
	signature, err := key.Sign(nil, payload, signing)
	if err != nil {
		return nil, fmt.Errorf("sign the manifest: %w", err)
	}
	signed, err := json.Marshal(envelope{Payload: payload, Signature: signature})
	if err != nil {
		return nil, fmt.Errorf("encode the signed manifest: %w", err)
	}
	return append(signed, '\n'), nil
}

func Open(signed []byte, key ed25519.PublicKey) (Manifest, error) {
	if len(signed) > MaxSize {
		return Manifest{}, errors.New("the update manifest is too large")
	}
	var outer envelope
	if err := json.Unmarshal(signed, &outer); err != nil {
		return Manifest{}, fmt.Errorf("read the update manifest: %w", err)
	}
	if err := ed25519.VerifyWithOptions(key, outer.Payload, outer.Signature, signing); err != nil {
		return Manifest{}, errors.New("the update manifest is not signed by OpenDesk")
	}
	var content Manifest
	if err := json.Unmarshal(outer.Payload, &content); err != nil {
		return Manifest{}, fmt.Errorf("read the signed update manifest: %w", err)
	}
	return content, content.validate()
}

func (m Manifest) validate() error {
	if m.Format != format {
		return fmt.Errorf("update manifest format %d is not supported", m.Format)
	}
	if err := CheckVersion(m.Version); err != nil {
		return err
	}
	if len(m.Files) == 0 || len(m.Files) > maxFiles {
		return fmt.Errorf("the update manifest lists %d files", len(m.Files))
	}
	for name, file := range m.Files {
		if file.Size <= 0 || file.Size > MaxFileSize {
			return fmt.Errorf("the update manifest gives %q an invalid size", name)
		}
		if digest, err := hex.DecodeString(file.SHA256); err != nil || len(digest) != sha256.Size {
			return fmt.Errorf("the update manifest gives %q an invalid SHA-256", name)
		}
	}
	return nil
}

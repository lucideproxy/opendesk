package main

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const keyBlock = "PRIVATE KEY"

func generate(path string, output io.Writer) error {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		return fmt.Errorf("generate a key: %w", err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return fmt.Errorf("encode the key: %w", err)
	}
	if err := saveKey(path, pem.EncodeToMemory(&pem.Block{Type: keyBlock, Bytes: encoded})); err != nil {
		return fmt.Errorf("save the key: %w", withoutPath(err))
	}
	return printKey(public, output)
}

func saveKey(path string, content []byte) (err error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	name := filepath.Base(path)
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return errors.Join(err, root.Remove(name))
	}
	return nil
}

func loadKey(path string) (_ ed25519.PrivateKey, err error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("read the key: %w", withoutPath(err))
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	content, err := root.ReadFile(filepath.Base(path))
	if err != nil {
		return nil, fmt.Errorf("read the key: %w", withoutPath(err))
	}
	block, _ := pem.Decode(content)
	if block == nil || block.Type != keyBlock {
		return nil, errors.New("the key file is not a PEM private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("the key file is not a PKCS #8 private key")
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("the key file is not an Ed25519 private key")
	}
	return key, nil
}

func printKey(key ed25519.PublicKey, output io.Writer) error {
	if _, err := fmt.Fprintln(output, base64.StdEncoding.EncodeToString(key)); err != nil {
		return fmt.Errorf("print the public key: %w", err)
	}
	return nil
}

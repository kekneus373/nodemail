package identity

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Identity struct {
	NodeID     string
	PrivateKey ed25519.PrivateKey
	PublicKey  ed25519.PublicKey
}

func Create(path string) (*Identity, error) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(publicKey)
	encoded := strings.TrimRight(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:]), "=")
	nodeID := "nm1-" + strings.ToLower(encoded[:16])

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, privateKey, 0o600); err != nil {
		return nil, err
	}
	return &Identity{NodeID: nodeID, PrivateKey: privateKey, PublicKey: publicKey}, nil
}

func Load(path string) (*Identity, error) {
	privateKey, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid private key size")
	}
	pk := ed25519.PrivateKey(privateKey)
	publicKey := pk.Public().(ed25519.PublicKey)
	sum := sha256.Sum256(publicKey)
	encoded := strings.TrimRight(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:]), "=")
	nodeID := "nm1-" + strings.ToLower(encoded[:16])
	return &Identity{NodeID: nodeID, PrivateKey: pk, PublicKey: publicKey}, nil
}

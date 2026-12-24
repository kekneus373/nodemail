package identity

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base32"
	"encoding/base64"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Identity struct {
	NodeID     string
	PrivateKey ed25519.PrivateKey
	PublicKey  ed25519.PublicKey
}

func (i *Identity) PublicKeyBase64() string {
	return base64.RawStdEncoding.EncodeToString(i.PublicKey)
}

func NodeIDForPublicKey(publicKey ed25519.PublicKey) (string, error) {
	if len(publicKey) != ed25519.PublicKeySize {
		return "", fmt.Errorf("invalid Ed25519 public key size")
	}
	sum := sha256.Sum256(publicKey)
	encoded := strings.TrimRight(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:]), "=")
	return "nm1-" + strings.ToLower(encoded[:16]), nil
}

func (i *Identity) TLSCertificate() (tls.Certificate, error) {
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: i.NodeID},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, i.PublicKey, i.PrivateKey)
	if err != nil {
		return tls.Certificate{}, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  i.PrivateKey,
		Leaf:        leaf,
	}, nil
}

func Create(path string) (*Identity, error) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	nodeID, err := NodeIDForPublicKey(publicKey)
	if err != nil {
		return nil, err
	}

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
	nodeID, err := NodeIDForPublicKey(publicKey)
	if err != nil {
		return nil, err
	}
	return &Identity{NodeID: nodeID, PrivateKey: pk, PublicKey: publicKey}, nil
}

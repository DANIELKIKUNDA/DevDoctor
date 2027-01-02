package publisher

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"testing"
)

func TestPEM(t *testing.T) {
	block, _ := pem.Decode([]byte(PEM()))
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil || !PublicKey().Equal(key.(ed25519.PublicKey)) {
		t.Fatal(err)
	}
}

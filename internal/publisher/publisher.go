// Package publisher names who publishes DevDoctor: one signature for the keys
// and for the downloads, and one public place for the downloads.
package publisher

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/pem"
)

// Downloads holds the finished programs, never the source code.
const Downloads = "DANIELKIKUNDA/DevDoctor-Telechargements"

// Key is the public half. The private half never enters the project.
const Key = "nNowt3fmlICf7rwHrC2G5HdrBrHs7P+RdpnZdyHVHPs="

func PublicKey() ed25519.PublicKey {
	key, _ := base64.StdEncoding.DecodeString(Key)
	return key
}

// PEM is the same key for OpenSSL (RFC 8410).
func PEM() string {
	der := append([]byte{0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x70, 0x03, 0x21, 0x00}, PublicKey()...)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

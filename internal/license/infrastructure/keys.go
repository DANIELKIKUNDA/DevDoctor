// Package infrastructure reads the computer, the files and the signatures.
package infrastructure

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"unicode"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/domain"
)

const keyPrefix = "DEVDOCTOR-"

var ErrKey = errors.New("this key is not valid; copy it completely / cette clé n’est pas valable ; copiez-la en entier")

// Signature opens keys with the public half of the publisher's key.
type Signature struct{ Public ed25519.PublicKey }

func (s Signature) Open(key string) (domain.Licence, error) {
	// A message or an e-mail may have cut the key into several lines.
	key = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, key)
	body, mark, ok := strings.Cut(strings.TrimPrefix(key, keyPrefix), ".")
	if !ok || !strings.HasPrefix(key, keyPrefix) || len(key) > 4096 || len(s.Public) != ed25519.PublicKeySize {
		return domain.Licence{}, ErrKey
	}
	encoding := base64.RawURLEncoding.Strict()
	data, err1 := encoding.DecodeString(body)
	sig, err2 := encoding.DecodeString(mark)
	var l domain.Licence
	if err1 != nil || err2 != nil || !ed25519.Verify(s.Public, data, sig) || json.Unmarshal(data, &l) != nil || l.Validate() != nil {
		return domain.Licence{}, ErrKey
	}
	return l, nil
}

// Sign is used only by the publisher's own tool.
func Sign(private ed25519.PrivateKey, l domain.Licence) (string, error) {
	l.Machine = domain.NormalizeMachine(l.Machine)
	if err := l.Validate(); err != nil {
		return "", err
	}
	data, err := json.Marshal(l)
	if err != nil {
		return "", err
	}
	encoding := base64.RawURLEncoding
	return keyPrefix + encoding.EncodeToString(data) + "." + encoding.EncodeToString(ed25519.Sign(private, data)), nil
}

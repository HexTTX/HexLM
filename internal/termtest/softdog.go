// Package termtest helps server tests act as terminals where the SDK's test client stops short.
package termtest

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/HexTTX/HexLM/sdk/go/termclient"
	"github.com/HexTTX/HexLM/sdk/go/termcrypto"

	"github.com/tjfoc/gmsm/sm2"
)

// NewSoftDog makes a software dog of any key version the server accepts. The SDK's soft dog covers
// ed25519 and p256; SM2 needs the server's own SM2 library, so it is built here.
func NewSoftDog(keyVer string) (*termclient.SoftDog, error) {
	if keyVer != termcrypto.DogKeySM2 {
		return termclient.NewSoftDog(keyVer)
	}
	key, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	compressed := make([]byte, 33)
	compressed[0] = 2
	if key.Y.Bit(0) == 1 {
		compressed[0] = 3
	}
	key.X.FillBytes(compressed[1:])
	return termclient.NewDog(keyVer, hex.EncodeToString(compressed), func(message []byte) ([]byte, error) {
		// A nil user ID selects the standard default, 1234567812345678.
		r, s, err := sm2.Sm2Sign(key, message, nil, rand.Reader)
		if err != nil {
			return nil, err
		}
		return termclient.FixedRS(r, s), nil
	}), nil
}

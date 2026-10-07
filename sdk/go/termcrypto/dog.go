package termcrypto

import "encoding/binary"

// Dog key versions name the algorithm a hardware key signs with.
const (
	DogKeyEd25519 = "ed25519"
	DogKeyP256    = "p256"
	DogKeySM2     = "sm2"
)

const (
	// DogSignatureSize is the length of a dog's signature in every algorithm: the raw Ed25519
	// signature, or r||s of 32 bytes each for P-256 and SM2.
	DogSignatureSize = 64
	// DogMessageSize is the inner nonce, the reply key and the 8-byte timestamp.
	DogMessageSize = 16 + 32 + 8
)

// DogSignedMessage is what a dog signs for one first authentication: the inner nonce, the reply
// key and the frame header's timestamp, big-endian. A signature caught on the wire is bound to a
// reply key the thief cannot open envelopes for.
func DogSignedMessage(innerNonce, replyPub []byte, timestamp uint64) []byte {
	message := make([]byte, 0, DogMessageSize)
	message = append(message, innerNonce...)
	message = append(message, replyPub...)
	return binary.BigEndian.AppendUint64(message, timestamp)
}

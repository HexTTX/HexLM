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
	// DomainDogAuthV2 separates v2 hardware-key authentication transcripts from legacy v1 and
	// binds them to the software line and version identifiers.
	DomainDogAuthV2 = "hexlm/dog-auth/v2\x00"
)

// DogSignedMessage is what a dog signs for one legacy v1 first authentication: the inner nonce,
// the reply key and the frame header's timestamp, big-endian. A signature caught on the wire is
// bound to a reply key the thief cannot open envelopes for.
func DogSignedMessage(innerNonce, replyPub []byte, timestamp uint64) []byte {
	message := make([]byte, 0, DogMessageSize)
	message = append(message, innerNonce...)
	message = append(message, replyPub...)
	return binary.BigEndian.AppendUint64(message, timestamp)
}

// DogSignedMessageV2 builds the domain-separated v2 hardware-key authentication transcript:
// DomainDogAuthV2 || softwareID || "\x00" || versionID || "\x00" || innerNonce || replyPub || timestamp_be.
// softwareID and versionID must be the exact wire values carried in FirstAuthReq.
func DogSignedMessageV2(softwareID, versionID string, innerNonce, replyPub []byte, timestamp uint64) []byte {
	message := make([]byte, 0, len(DomainDogAuthV2)+len(softwareID)+1+len(versionID)+1+len(innerNonce)+len(replyPub)+8)
	message = append(message, DomainDogAuthV2...)
	message = append(message, softwareID...)
	message = append(message, 0)
	message = append(message, versionID...)
	message = append(message, 0)
	message = append(message, innerNonce...)
	message = append(message, replyPub...)
	return binary.BigEndian.AppendUint64(message, timestamp)
}

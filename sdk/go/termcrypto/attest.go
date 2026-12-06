package termcrypto

import (
	"crypto/ed25519"

	"google.golang.org/protobuf/encoding/protowire"
)

// Domain separators for Ed25519 tokens signed by the version key. Each ends with a NUL byte so
// distinct token types can never collide under the same signing key.
const (
	DomainLease      = "hexlm/lease/v1\x00"
	DomainGrace      = "hexlm/grace/v1\x00"
	DomainFuncCaller = "hexlm/func-caller/v1\x00"
	DomainReject     = "hexlm/reject/v1\x00"
)

// RejectSigField is the protobuf field number of RejectPayload.sig. Verifiers strip this field
// from the received wire bytes without re-marshaling, so it can never be renumbered.
const RejectSigField protowire.Number = 17

func signDomain(priv ed25519.PrivateKey, domain string, parts ...[]byte) []byte {
	size := len(domain)
	for _, p := range parts {
		size += len(p)
	}
	msg := make([]byte, 0, size)
	msg = append(msg, domain...)
	for _, p := range parts {
		msg = append(msg, p...)
	}
	return ed25519.Sign(priv, msg)
}

func verifyDomain(pub ed25519.PublicKey, domain string, sig []byte, parts ...[]byte) bool {
	if len(pub) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return false
	}
	size := len(domain)
	for _, p := range parts {
		size += len(p)
	}
	msg := make([]byte, 0, size)
	msg = append(msg, domain...)
	for _, p := range parts {
		msg = append(msg, p...)
	}
	return ed25519.Verify(pub, msg, sig)
}

// SignLease signs a serialized EntitlementLease under DomainLease with the version signing key.
func SignLease(priv ed25519.PrivateKey, leaseBytes []byte) []byte {
	return signDomain(priv, DomainLease, leaseBytes)
}

// VerifyLease verifies an EntitlementLease signature under DomainLease.
func VerifyLease(pub ed25519.PublicKey, leaseBytes, sig []byte) bool {
	return verifyDomain(pub, DomainLease, sig, leaseBytes)
}

// SignGraceGrant signs a serialized GraceGrant under DomainGrace with the version signing key.
func SignGraceGrant(priv ed25519.PrivateKey, grantBytes []byte) []byte {
	return signDomain(priv, DomainGrace, grantBytes)
}

// VerifyGraceGrant verifies a GraceGrant signature under DomainGrace.
func VerifyGraceGrant(pub ed25519.PublicKey, grantBytes, sig []byte) bool {
	return verifyDomain(pub, DomainGrace, sig, grantBytes)
}

// SignFuncCallerToken signs serialized FuncCallerClaims under DomainFuncCaller.
func SignFuncCallerToken(priv ed25519.PrivateKey, claimsBytes []byte) []byte {
	return signDomain(priv, DomainFuncCaller, claimsBytes)
}

// VerifyFuncCallerToken verifies a FuncCallerClaims signature under DomainFuncCaller.
func VerifyFuncCallerToken(pub ed25519.PublicKey, claimsBytes, sig []byte) bool {
	return verifyDomain(pub, DomainFuncCaller, sig, claimsBytes)
}

// SignReject signs a rejection frame's signed header bytes and RejectPayload wire bytes (without
// field 17) under DomainReject.
func SignReject(priv ed25519.PrivateKey, headerSignedBytes, payloadWithoutSig []byte) []byte {
	return signDomain(priv, DomainReject, headerSignedBytes, payloadWithoutSig)
}

// VerifyReject checks RejectPayload.sig (field 17) over the received wire payload without
// re-marshaling. It returns present=false, valid=false, err=nil when field 17 is absent; an error
// when the wire payload is malformed or field 17 is duplicated/wrong-typed; and present=true with
// the Ed25519 verification result otherwise.
func VerifyReject(pub ed25519.PublicKey, headerSignedBytes, rawPayload []byte) (present, valid bool, err error) {
	rest, sig, err := CutField(rawPayload, RejectSigField)
	if err != nil {
		return false, false, err
	}
	if sig == nil {
		return false, false, nil
	}
	return true, verifyDomain(pub, DomainReject, sig, headerSignedBytes, rest), nil
}

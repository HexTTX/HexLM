#pragma once

/// @file keys.h
/// @brief The client half of the terminal protocol's key handling, byte for byte the Go SDK's
/// termcrypto: session direction keys and IVs, request and response MACs, reissue seals, the
/// HPKE seals of bootstrap, the version public key string, the check of the signature on
/// bootstrap responses, and the message a hardware key signs.
///
/// Every derivation is HKDF-SHA256 with an empty salt over a 32-byte random secret. The shared
/// vectors in sdk/vectors pin all of it. Functions return false on CNG failure or bad input
/// lengths and never throw.

#include <cstddef>
#include <cstdint>
#include <initializer_list>
#include <string>
#include <string_view>

namespace hexlm::crypto {

/// HKDF info labels and HPKE info strings. Changing any of them breaks every client.
inline constexpr std::string_view kLabelKeyC2S = "hexlm/key/c2s/v1";
inline constexpr std::string_view kLabelKeyS2C = "hexlm/key/s2c/v1";
inline constexpr std::string_view kLabelIvC2S = "hexlm/iv/c2s/v1";
inline constexpr std::string_view kLabelIvS2C = "hexlm/iv/s2c/v1";
inline constexpr std::string_view kLabelRespMac = "hexlm/resp-mac/v1";
inline constexpr std::string_view kLabelReissueReq = "hexlm/reissue-req/v1";
inline constexpr std::string_view kLabelReissueResp = "hexlm/reissue-resp/v1";
inline constexpr std::string_view kInfoBoot = "hexlm/boot/v1";
inline constexpr std::string_view kInfoEnvelope = "hexlm/envelope/v1";

/// Length of SessionKey, SignKey and ReissueKey.
inline constexpr size_t kSecretSize = 32;
/// Length of a request or response HMAC.
inline constexpr size_t kMacSize = 32;
/// Records each direction may seal under one session key; sequence numbers stay below it. The
/// client reissues before reaching it and the server invalidates the session.
inline constexpr uint64_t kSeqLimit = uint64_t{1} << 24;
/// Length of a direction or reissue AES-128-GCM key.
inline constexpr size_t kAeadKeySize = 16;
/// Length of a direction write IV and of every AES-GCM nonce.
inline constexpr size_t kIvSize = 12;
/// Length of the inner nonce, the reply key and the timestamp a hardware key signs.
inline constexpr size_t kDogMessageSize = 16 + 32 + 8;
/// Field number of FirstAuthResp.sig. Verifiers cut it out of the received payload, so it can
/// never be renumbered.
inline constexpr uint32_t kSigField = 1;
/// Field number of RejectPayload.sig. Verifiers cut it out of the received rejection payload.
inline constexpr uint32_t kRejectSigField = 17;
/// Marks the format of a version public key string.
inline constexpr std::string_view kPublicKeyPrefix = "hlmv1:";

/// Domain-separated prefixes (including trailing NUL byte) for version-key Ed25519 tokens and
/// hardware-key v2 transcripts.
inline constexpr std::string_view kLeasePrefix("hexlm/lease/v1\0", 15);
inline constexpr std::string_view kGracePrefix("hexlm/grace/v1\0", 15);
inline constexpr std::string_view kFuncCallerPrefix("hexlm/func-caller/v1\0", 21);
inline constexpr std::string_view kRejectPrefix("hexlm/reject/v1\0", 16);
inline constexpr std::string_view kDogAuthV2Prefix("hexlm/dog-auth/v2\0", 18);

/// HKDF-SHA256 of secret with an empty salt and label as info, n bytes long.
bool Derive(std::string_view secret, std::string_view label, size_t n, std::string& out);

/// The per-record nonce: the write IV XOR the big-endian sequence number left-padded to 12
/// bytes. write_iv must be kIvSize bytes.
std::string SequenceIv(std::string_view write_iv, uint64_t seq);

/// The keys derived from one SessionKey: an AES-128-GCM key and write IV per direction, and
/// the response MAC key. Immutable after Create, so safe to share across threads. Wipes its
/// keys on destruction; copying is disabled so no stray copies outlive it.
class Session {
 public:
  /// Derives the keys of session_key, which must be kSecretSize bytes.
  static bool Create(std::string_view session_key, Session& out);

  Session() = default;
  Session(const Session&) = delete;
  Session& operator=(const Session&) = delete;
  Session(Session&& other) noexcept;
  Session& operator=(Session&& other) noexcept;
  ~Session();

  /// Encrypts a client-to-server plaintext at the client's sequence number. Fails at or past
  /// kSeqLimit.
  bool SealRequest(uint64_t seq, std::string_view aad, std::string_view plaintext,
                   std::string& out) const;
  /// Decrypts a server-to-client ciphertext at the sequence number in its header. Fails when
  /// it does not authenticate or seq is at or past kSeqLimit.
  bool OpenResponse(uint64_t seq, std::string_view aad, std::string_view ciphertext,
                    std::string& out) const;
  /// HMAC-SHA256 under the response MAC key over the parts in order.
  bool ResponseMac(std::initializer_list<std::string_view> parts, std::string& mac) const;

 private:
  void Clear();

  std::string c2s_key_, s2c_key_, c2s_iv_, s2c_iv_, resp_mac_key_;
};

/// HMAC-SHA256 under the SignKey over the parts in order.
bool RequestMac(std::string_view sign_key, std::initializer_list<std::string_view> parts,
                std::string& mac);

/// Encrypts the inner nonce of a reissue request under the reissue request key with a
/// per-request 12-byte IV derived from aad and nonce, prepending the IV to the ciphertext.
bool SealReissueNonce(std::string_view reissue_key, std::string_view aad, std::string_view nonce,
                      std::string& out);
/// Decrypts a reissue response envelope with the old reissue key.
bool OpenReissueEnvelope(std::string_view old_reissue_key, std::string_view aad,
                         std::string_view ciphertext, std::string& out);

/// The two halves of a version public key string.
struct VersionKey {
  std::string sign_public;      ///< Ed25519 key that signs bootstrap responses.
  std::string exchange_public;  ///< X25519 key first authentication seals to.
};

/// Splits "hlmv1:" + strict standard base64 of the 32-byte Ed25519 key followed by the 32-byte
/// X25519 key. Returns false for anything else.
bool ParsePublicKey(std::string_view text, VersionKey& out);

/// Seals an IdentityPlain to the version's X25519 key; aad is the bootstrap associated data.
bool SealIdentity(std::string_view exchange_public, std::string_view aad,
                  std::string_view plaintext, std::string& out);
/// Opens a first authentication key envelope with the one-time reply private key.
bool OpenEnvelope(std::string_view reply_private, std::string_view aad, std::string_view envelope,
                  std::string& out);

/// Splits a received payload into its bytes without protobuf length-delimited field_num (in
/// original wire order) and that field's value. Returns false on malformed wire data, a non-bytes
/// wire type for field_num, or duplicate field_num; sets value empty and returns true if absent.
bool CutField(std::string_view payload, uint32_t field_num, std::string& rest, std::string& value);

/// Splits a received payload into its bytes without the sig field, in their original order,
/// and the sig value. Fails on malformed wire data, a sig field that is not length-delimited,
/// a second sig field, and a payload without one.
bool CutSig(std::string_view payload, std::string& rest, std::string& sig);

/// Checks the Ed25519 signature on a bootstrap response payload over the signed header bytes
/// followed by the payload without its sig field, as received and never re-marshaled. Requires
/// exactly one 64-byte sig field.
bool VerifyBootResp(std::string_view sign_public, std::string_view signed_header,
                    std::string_view payload);

/// Verifies an Ed25519 server-signed EntitlementLease over ("hexlm/lease/v1\0" || lease_bytes).
bool VerifyLease(std::string_view sign_public, std::string_view lease_bytes, std::string_view sig);

/// Verifies an Ed25519 server-signed GraceGrant over ("hexlm/grace/v1\0" || grant_bytes).
bool VerifyGraceGrant(std::string_view sign_public, std::string_view grant_bytes,
                      std::string_view sig);

/// Verifies an Ed25519 server-signed FuncCallerClaims over
/// ("hexlm/func-caller/v1\0" || claims_bytes).
bool VerifyFuncCallerToken(std::string_view sign_public, std::string_view claims_bytes,
                           std::string_view sig);

/// Checks an optional RejectPayload.sig (field 17) over
/// ("hexlm/reject/v1\0" || signed_header || raw_payload_without_field_17).
/// If field 17 is absent or empty, sets present = false and returns true. If present, sets
/// present = true and returns whether the Ed25519 signature verifies. Returns false on malformed
/// wire data or duplicate field 17.
bool VerifyReject(std::string_view sign_public, std::string_view signed_header,
                  std::string_view raw_payload, bool& present);

/// What a hardware key signs for one first authentication (legacy v1): the inner nonce, the reply
/// public key and the frame timestamp, big-endian.
std::string DogSignedMessage(std::string_view inner_nonce, std::string_view reply_public,
                             uint64_t timestamp);

/// Domain-separated v2 hardware-key authentication transcript binding wire software_id and
/// version_id: "hexlm/dog-auth/v2\0" || software_id || "\0" || version_id || "\0" ||
/// inner_nonce || reply_public || timestamp_be.
std::string DogSignedMessageV2(std::string_view software_id, std::string_view version_id,
                               std::string_view inner_nonce, std::string_view reply_public,
                               uint64_t timestamp);

}

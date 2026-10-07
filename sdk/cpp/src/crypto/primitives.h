#pragma once

/// @file primitives.h
/// @brief Cryptographic primitives the terminal protocol is built on, backed by Windows CNG.
///
/// Byte strings travel as std::string. Every function returns false when CNG reports a failure
/// or an input has the wrong length; none of them throws. All functions are thread-safe.

#include <cstddef>
#include <initializer_list>
#include <string>
#include <string_view>

namespace hexlm::crypto {

inline constexpr size_t kSha256Size = 32;
inline constexpr size_t kAesGcmTagSize = 16;
inline constexpr size_t kGcmNonceSize = 12;
inline constexpr size_t kX25519Size = 32;
inline constexpr size_t kEd25519PublicKeySize = 32;
inline constexpr size_t kEd25519SignatureSize = 64;

/// Fills out with n bytes from the system preferred RNG.
bool RandomBytes(void* out, size_t n);

bool Sha256(std::string_view data, std::string& digest);

/// SHA-256 over data fed in pieces, for streams too large to hold. Not thread-safe; one stream
/// per object.
class Sha256Stream {
 public:
  Sha256Stream();
  ~Sha256Stream();
  Sha256Stream(const Sha256Stream&) = delete;
  Sha256Stream& operator=(const Sha256Stream&) = delete;
  /// False once CNG failed; every later call fails too.
  bool Update(std::string_view data);
  bool Finish(std::string& digest);

 private:
  void* hash_ = nullptr;
  bool ok_ = false;
};

/// HMAC-SHA256 under key over the parts in order, as if concatenated.
bool HmacSha256(std::string_view key, std::initializer_list<std::string_view> parts,
                std::string& mac);

/// RFC 5869 extract; an empty salt means HashLen zero bytes.
bool HkdfExtract(std::string_view salt, std::string_view ikm, std::string& prk);
/// RFC 5869 expand to n bytes; n must not exceed 255 * 32.
bool HkdfExpand(std::string_view prk, std::string_view info, size_t n, std::string& out);

/// AES-GCM with a 16-byte tag appended to the ciphertext. key is 16 or 32 bytes, nonce 12.
bool AesGcmSeal(std::string_view key, std::string_view nonce, std::string_view aad,
                std::string_view plaintext, std::string& out);
/// Returns false when the ciphertext does not authenticate; out is then left unchanged.
bool AesGcmOpen(std::string_view key, std::string_view nonce, std::string_view aad,
                std::string_view ciphertext, std::string& out);

/// RFC 7748 X25519 public key of a 32-byte private key; the key is clamped as RFC 7748 says.
bool X25519PublicKey(std::string_view private_key, std::string& public_key);
/// RFC 7748 X25519. Fails on a peer key CNG will not import and on an all-zero shared secret,
/// which only a low-order peer key produces.
bool X25519(std::string_view private_key, std::string_view peer_public_key, std::string& shared);

/// Ed25519 (RFC 8032) signature check; false for any malformed or wrong signature.
bool Ed25519Verify(std::string_view public_key, std::string_view message,
                   std::string_view signature);

/// Compares in time independent of where the inputs differ; unequal lengths compare false.
bool ConstantTimeEqual(std::string_view a, std::string_view b);

/// Overwrites the buffer with zeros in a way the optimizer keeps.
void Wipe(std::string& secret);

}

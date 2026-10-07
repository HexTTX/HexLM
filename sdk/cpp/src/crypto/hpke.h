#pragma once

/// @file hpke.h
/// @brief RFC 9180 HPKE, base mode, single shot, in the one suite the protocol uses:
/// DHKEM(X25519, HKDF-SHA256), HKDF-SHA256, AES-128-GCM.
///
/// A sealed message on the wire is the 32-byte encapsulated key followed by the AEAD
/// ciphertext. Thread-safe.

#include <cstddef>
#include <string>
#include <string_view>

namespace hexlm::crypto {

/// Length of a DHKEM(X25519) encapsulated key.
inline constexpr size_t kHpkeEncSize = 32;

/// Seals plaintext to an X25519 public key under a fresh ephemeral key. out receives enc
/// followed by the AEAD ciphertext.
bool HpkeSeal(std::string_view recipient_public_key, std::string_view info, std::string_view aad,
              std::string_view plaintext, std::string& out);

/// Opens what HpkeSeal sealed with the recipient's X25519 private key. Returns false for any
/// ciphertext that does not open; out is then left unchanged.
bool HpkeOpen(std::string_view recipient_private_key, std::string_view info, std::string_view aad,
              std::string_view ciphertext, std::string& out);

}

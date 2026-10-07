#include "crypto/hpke.h"

#include <cstdint>

#include "crypto/primitives.h"

namespace hexlm::crypto {

namespace {

// Suite identifiers from RFC 9180 section 7.
constexpr uint16_t kKemX25519Sha256 = 0x0020;
constexpr uint16_t kKdfHkdfSha256 = 0x0001;
constexpr uint16_t kAeadAes128Gcm = 0x0001;
constexpr size_t kAeadKeySize = 16;
constexpr char kModeBase = 0x00;

void AppendU16(std::string& out, uint16_t v) {
  out.push_back(static_cast<char>(v >> 8));
  out.push_back(static_cast<char>(v & 0xFF));
}

std::string KemSuiteId() {
  std::string id = "KEM";
  AppendU16(id, kKemX25519Sha256);
  return id;
}

std::string HpkeSuiteId() {
  std::string id = "HPKE";
  AppendU16(id, kKemX25519Sha256);
  AppendU16(id, kKdfHkdfSha256);
  AppendU16(id, kAeadAes128Gcm);
  return id;
}

bool LabeledExtract(std::string_view suite_id, std::string_view salt, std::string_view label,
                    std::string_view ikm, std::string& prk) {
  std::string labeled = "HPKE-v1";
  labeled.append(suite_id).append(label).append(ikm);
  bool ok = HkdfExtract(salt, labeled, prk);
  Wipe(labeled);
  return ok;
}

bool LabeledExpand(std::string_view suite_id, std::string_view prk, std::string_view label,
                   std::string_view info, size_t n, std::string& out) {
  std::string labeled;
  AppendU16(labeled, static_cast<uint16_t>(n));
  labeled.append("HPKE-v1").append(suite_id).append(label).append(info);
  return HkdfExpand(prk, labeled, n, out);
}

// ExtractAndExpand of DHKEM: the shared secret binds the DH output to both public keys.
bool KemSharedSecret(std::string_view dh, std::string_view enc, std::string_view recipient_public,
                     std::string& shared_secret) {
  const std::string suite = KemSuiteId();
  std::string kem_context(enc);
  kem_context.append(recipient_public);
  std::string eae_prk;
  bool ok = LabeledExtract(suite, "", "eae_prk", dh, eae_prk) &&
            LabeledExpand(suite, eae_prk, "shared_secret", kem_context, kSha256Size,
                          shared_secret);
  Wipe(eae_prk);
  return ok;
}

// Base-mode key schedule with an empty PSK; the exporter secret is never used, so not derived.
bool KeySchedule(std::string_view shared_secret, std::string_view info, std::string& key,
                 std::string& base_nonce) {
  const std::string suite = HpkeSuiteId();
  std::string psk_id_hash, info_hash, secret;
  bool ok = LabeledExtract(suite, "", "psk_id_hash", "", psk_id_hash) &&
            LabeledExtract(suite, "", "info_hash", info, info_hash);
  if (ok) {
    std::string context(1, kModeBase);
    context.append(psk_id_hash).append(info_hash);
    ok = LabeledExtract(suite, shared_secret, "secret", "", secret) &&
         LabeledExpand(suite, secret, "key", context, kAeadKeySize, key) &&
         LabeledExpand(suite, secret, "base_nonce", context, kGcmNonceSize, base_nonce);
  }
  Wipe(secret);
  return ok;
}

bool SealWithEphemeral(std::string_view ephemeral_private_key,
                       std::string_view recipient_public_key, std::string_view info,
                       std::string_view aad, std::string_view plaintext, std::string& out) {
  std::string enc, dh, shared_secret, key, base_nonce, sealed;
  // Single shot: the first and only message uses sequence 0, so the nonce is base_nonce itself.
  bool ok = X25519PublicKey(ephemeral_private_key, enc) &&
            X25519(ephemeral_private_key, recipient_public_key, dh) &&
            KemSharedSecret(dh, enc, recipient_public_key, shared_secret) &&
            KeySchedule(shared_secret, info, key, base_nonce) &&
            AesGcmSeal(key, base_nonce, aad, plaintext, sealed);
  Wipe(dh);
  Wipe(shared_secret);
  Wipe(key);
  if (!ok) return false;
  out = enc + sealed;
  return true;
}

}

bool HpkeSeal(std::string_view recipient_public_key, std::string_view info, std::string_view aad,
              std::string_view plaintext, std::string& out) {
  std::string ephemeral(kX25519Size, '\0');
  bool ok = RandomBytes(ephemeral.data(), ephemeral.size()) &&
            SealWithEphemeral(ephemeral, recipient_public_key, info, aad, plaintext, out);
  Wipe(ephemeral);
  return ok;
}

bool HpkeOpen(std::string_view recipient_private_key, std::string_view info, std::string_view aad,
              std::string_view ciphertext, std::string& out) {
  if (ciphertext.size() < kHpkeEncSize) return false;
  std::string_view enc = ciphertext.substr(0, kHpkeEncSize);
  std::string recipient_public, dh, shared_secret, key, base_nonce;
  bool ok = X25519PublicKey(recipient_private_key, recipient_public) &&
            X25519(recipient_private_key, enc, dh) &&
            KemSharedSecret(dh, enc, recipient_public, shared_secret) &&
            KeySchedule(shared_secret, info, key, base_nonce) &&
            AesGcmOpen(key, base_nonce, aad, ciphertext.substr(kHpkeEncSize), out);
  Wipe(dh);
  Wipe(shared_secret);
  Wipe(key);
  return ok;
}

}

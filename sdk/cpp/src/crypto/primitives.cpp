#include "crypto/primitives.h"

#include <windows.h>
#include <bcrypt.h>

// The static library carries its system libraries, so a host links nothing extra.
#pragma comment(lib, "bcrypt.lib")

#include <algorithm>
#include <cstdint>
#include <vector>

#include "monocypher-ed25519.h"

namespace hexlm::crypto {

namespace {

bool Ok(NTSTATUS status) { return status >= 0; }

// CNG takes non-const input pointers it never writes through; this keeps the casts in one place.
PUCHAR In(std::string_view s) {
  // A zero-length buffer still needs a valid pointer for some providers.
  static UCHAR empty = 0;
  return s.empty() ? &empty : reinterpret_cast<PUCHAR>(const_cast<char*>(s.data()));
}

ULONG Len(std::string_view s) { return static_cast<ULONG>(s.size()); }

class KeyHandle {
 public:
  KeyHandle() = default;
  KeyHandle(const KeyHandle&) = delete;
  KeyHandle& operator=(const KeyHandle&) = delete;
  ~KeyHandle() {
    if (h_) BCryptDestroyKey(h_);
  }
  BCRYPT_KEY_HANDLE* Out() { return &h_; }
  BCRYPT_KEY_HANDLE get() const { return h_; }

 private:
  BCRYPT_KEY_HANDLE h_ = nullptr;
};

class SecretHandle {
 public:
  SecretHandle() = default;
  SecretHandle(const SecretHandle&) = delete;
  SecretHandle& operator=(const SecretHandle&) = delete;
  ~SecretHandle() {
    if (h_) BCryptDestroySecret(h_);
  }
  BCRYPT_SECRET_HANDLE* Out() { return &h_; }
  BCRYPT_SECRET_HANDLE get() const { return h_; }

 private:
  BCRYPT_SECRET_HANDLE h_ = nullptr;
};

// The ECDH provider has to carry the curve name, which a pseudo-handle cannot, so one provider
// is opened on first use and kept for the life of the process.
BCRYPT_ALG_HANDLE X25519Provider() {
  struct Provider {
    Provider() {
      if (!Ok(BCryptOpenAlgorithmProvider(&alg, BCRYPT_ECDH_ALGORITHM, nullptr, 0))) {
        alg = nullptr;
        return;
      }
      if (!Ok(BCryptSetProperty(alg, BCRYPT_ECC_CURVE_NAME,
                                reinterpret_cast<PUCHAR>(const_cast<wchar_t*>(BCRYPT_ECC_CURVE_25519)),
                                sizeof(BCRYPT_ECC_CURVE_25519), 0))) {
        BCryptCloseAlgorithmProvider(alg, 0);
        alg = nullptr;
      }
    }
    ~Provider() {
      if (alg) BCryptCloseAlgorithmProvider(alg, 0);
    }
    BCRYPT_ALG_HANDLE alg = nullptr;
  };
  static Provider provider;
  return provider.alg;
}

// CNG's Curve25519 blobs hold the RFC 7748 little-endian encodings as they are, but private
// import refuses a scalar that is not already clamped. Clamping first changes nothing about the
// result, since X25519 clamps anyway.
bool ImportX25519Private(std::string_view private_key, KeyHandle& key) {
  if (private_key.size() != kX25519Size) return false;
  BCRYPT_ALG_HANDLE alg = X25519Provider();
  if (!alg) return false;
  std::vector<UCHAR> blob(sizeof(BCRYPT_ECCKEY_BLOB) + 3 * kX25519Size, 0);
  auto* header = reinterpret_cast<BCRYPT_ECCKEY_BLOB*>(blob.data());
  header->dwMagic = BCRYPT_ECDH_PRIVATE_GENERIC_MAGIC;
  header->cbKey = kX25519Size;
  // X and Y stay zero: CNG derives the public half from d.
  UCHAR* d = blob.data() + sizeof(BCRYPT_ECCKEY_BLOB) + 2 * kX25519Size;
  std::copy(private_key.begin(), private_key.end(), d);
  d[0] &= 248;
  d[31] &= 127;
  d[31] |= 64;
  bool ok = Ok(BCryptImportKeyPair(alg, nullptr, BCRYPT_ECCPRIVATE_BLOB, key.Out(), blob.data(),
                                   static_cast<ULONG>(blob.size()), 0));
  SecureZeroMemory(blob.data(), blob.size());
  return ok;
}

bool ImportX25519Public(std::string_view public_key, KeyHandle& key) {
  if (public_key.size() != kX25519Size) return false;
  BCRYPT_ALG_HANDLE alg = X25519Provider();
  if (!alg) return false;
  std::vector<UCHAR> blob(sizeof(BCRYPT_ECCKEY_BLOB) + 2 * kX25519Size, 0);
  auto* header = reinterpret_cast<BCRYPT_ECCKEY_BLOB*>(blob.data());
  header->dwMagic = BCRYPT_ECDH_PUBLIC_GENERIC_MAGIC;
  header->cbKey = kX25519Size;
  std::copy(public_key.begin(), public_key.end(), blob.data() + sizeof(BCRYPT_ECCKEY_BLOB));
  return Ok(BCryptImportKeyPair(alg, nullptr, BCRYPT_ECCPUBLIC_BLOB, key.Out(), blob.data(),
                                static_cast<ULONG>(blob.size()), 0));
}

bool GcmKey(std::string_view key, KeyHandle& handle) {
  if (key.size() != 16 && key.size() != 32) return false;
  return Ok(BCryptGenerateSymmetricKey(BCRYPT_AES_GCM_ALG_HANDLE, handle.Out(), nullptr, 0,
                                       In(key), Len(key), 0));
}

}

bool RandomBytes(void* out, size_t n) {
  return Ok(BCryptGenRandom(nullptr, static_cast<PUCHAR>(out), static_cast<ULONG>(n),
                            BCRYPT_USE_SYSTEM_PREFERRED_RNG));
}

Sha256Stream::Sha256Stream() {
  BCRYPT_HASH_HANDLE hash = nullptr;
  ok_ = Ok(BCryptCreateHash(BCRYPT_SHA256_ALG_HANDLE, &hash, nullptr, 0, nullptr, 0, 0));
  hash_ = hash;
}

Sha256Stream::~Sha256Stream() {
  if (hash_) BCryptDestroyHash(static_cast<BCRYPT_HASH_HANDLE>(hash_));
}

bool Sha256Stream::Update(std::string_view data) {
  if (ok_ && !data.empty()) {
    ok_ = Ok(BCryptHashData(static_cast<BCRYPT_HASH_HANDLE>(hash_), In(data), Len(data), 0));
  }
  return ok_;
}

bool Sha256Stream::Finish(std::string& digest) {
  if (!ok_) return false;
  std::string out(kSha256Size, '\0');
  ok_ = Ok(BCryptFinishHash(static_cast<BCRYPT_HASH_HANDLE>(hash_),
                            reinterpret_cast<PUCHAR>(out.data()), Len(out), 0));
  // A finished CNG hash takes no more data.
  const bool finished = ok_;
  ok_ = false;
  if (finished) digest = std::move(out);
  return finished;
}

bool Sha256(std::string_view data, std::string& digest) {
  std::string out(kSha256Size, '\0');
  if (!Ok(BCryptHash(BCRYPT_SHA256_ALG_HANDLE, nullptr, 0, In(data), Len(data),
                     reinterpret_cast<PUCHAR>(out.data()), Len(out)))) {
    return false;
  }
  digest = std::move(out);
  return true;
}

bool HmacSha256(std::string_view key, std::initializer_list<std::string_view> parts,
                std::string& mac) {
  BCRYPT_HASH_HANDLE hash = nullptr;
  // An empty HMAC key equals HashLen zero bytes, and CNG is happier with the latter.
  static const char kZeroKey[kSha256Size] = {};
  std::string_view k = key.empty() ? std::string_view(kZeroKey, sizeof kZeroKey) : key;
  if (!Ok(BCryptCreateHash(BCRYPT_HMAC_SHA256_ALG_HANDLE, &hash, nullptr, 0, In(k), Len(k), 0))) {
    return false;
  }
  bool ok = true;
  for (std::string_view part : parts) {
    if (!part.empty() && !Ok(BCryptHashData(hash, In(part), Len(part), 0))) {
      ok = false;
      break;
    }
  }
  std::string out(kSha256Size, '\0');
  if (ok) {
    ok = Ok(BCryptFinishHash(hash, reinterpret_cast<PUCHAR>(out.data()), Len(out), 0));
  }
  BCryptDestroyHash(hash);
  if (ok) mac = std::move(out);
  return ok;
}

bool HkdfExtract(std::string_view salt, std::string_view ikm, std::string& prk) {
  return HmacSha256(salt, {ikm}, prk);
}

bool HkdfExpand(std::string_view prk, std::string_view info, size_t n, std::string& out) {
  if (n > 255 * kSha256Size) return false;
  std::string result;
  result.reserve(n);
  std::string block;
  for (uint8_t counter = 1; result.size() < n; counter++) {
    const char c = static_cast<char>(counter);
    if (!HmacSha256(prk, {block, info, std::string_view(&c, 1)}, block)) {
      Wipe(result);
      return false;
    }
    result.append(block, 0, std::min(block.size(), n - result.size()));
  }
  Wipe(block);
  out = std::move(result);
  return true;
}

bool AesGcmSeal(std::string_view key, std::string_view nonce, std::string_view aad,
                std::string_view plaintext, std::string& out) {
  if (nonce.size() != kGcmNonceSize) return false;
  KeyHandle handle;
  if (!GcmKey(key, handle)) return false;
  std::string sealed(plaintext.size() + kAesGcmTagSize, '\0');
  BCRYPT_AUTHENTICATED_CIPHER_MODE_INFO info;
  BCRYPT_INIT_AUTH_MODE_INFO(info);
  info.pbNonce = In(nonce);
  info.cbNonce = Len(nonce);
  info.pbAuthData = aad.empty() ? nullptr : In(aad);
  info.cbAuthData = Len(aad);
  info.pbTag = reinterpret_cast<PUCHAR>(sealed.data() + plaintext.size());
  info.cbTag = kAesGcmTagSize;
  ULONG written = 0;
  UCHAR scratch = 0;
  PUCHAR output = plaintext.empty() ? &scratch : reinterpret_cast<PUCHAR>(sealed.data());
  if (!Ok(BCryptEncrypt(handle.get(), In(plaintext), Len(plaintext), &info, nullptr, 0, output,
                        plaintext.empty() ? 0 : Len(plaintext), &written, 0)) ||
      written != plaintext.size()) {
    return false;
  }
  out = std::move(sealed);
  return true;
}

bool AesGcmOpen(std::string_view key, std::string_view nonce, std::string_view aad,
                std::string_view ciphertext, std::string& out) {
  if (nonce.size() != kGcmNonceSize || ciphertext.size() < kAesGcmTagSize) return false;
  KeyHandle handle;
  if (!GcmKey(key, handle)) return false;
  const size_t body = ciphertext.size() - kAesGcmTagSize;
  std::string tag(ciphertext.substr(body));
  std::string opened(body, '\0');
  BCRYPT_AUTHENTICATED_CIPHER_MODE_INFO info;
  BCRYPT_INIT_AUTH_MODE_INFO(info);
  info.pbNonce = In(nonce);
  info.cbNonce = Len(nonce);
  info.pbAuthData = aad.empty() ? nullptr : In(aad);
  info.cbAuthData = Len(aad);
  info.pbTag = reinterpret_cast<PUCHAR>(tag.data());
  info.cbTag = kAesGcmTagSize;
  ULONG written = 0;
  UCHAR scratch = 0;
  PUCHAR output = body == 0 ? &scratch : reinterpret_cast<PUCHAR>(opened.data());
  if (!Ok(BCryptDecrypt(handle.get(), In(ciphertext.substr(0, body)), static_cast<ULONG>(body),
                        &info, nullptr, 0, output, static_cast<ULONG>(body), &written, 0)) ||
      written != body) {
    Wipe(opened);
    return false;
  }
  out = std::move(opened);
  return true;
}

bool X25519PublicKey(std::string_view private_key, std::string& public_key) {
  KeyHandle key;
  if (!ImportX25519Private(private_key, key)) return false;
  UCHAR blob[sizeof(BCRYPT_ECCKEY_BLOB) + 2 * kX25519Size];
  ULONG size = 0;
  if (!Ok(BCryptExportKey(key.get(), nullptr, BCRYPT_ECCPUBLIC_BLOB, blob, sizeof blob, &size,
                          0)) ||
      size != sizeof blob) {
    return false;
  }
  const char* x = reinterpret_cast<const char*>(blob + sizeof(BCRYPT_ECCKEY_BLOB));
  public_key.assign(x, kX25519Size);
  return true;
}

bool X25519(std::string_view private_key, std::string_view peer_public_key,
            std::string& shared) {
  KeyHandle mine, peer;
  if (!ImportX25519Private(private_key, mine) || !ImportX25519Public(peer_public_key, peer)) {
    return false;
  }
  SecretHandle secret;
  if (!Ok(BCryptSecretAgreement(mine.get(), peer.get(), secret.Out(), 0))) return false;
  std::string raw(kX25519Size, '\0');
  ULONG size = 0;
  if (!Ok(BCryptDeriveKey(secret.get(), BCRYPT_KDF_RAW_SECRET, nullptr,
                          reinterpret_cast<PUCHAR>(raw.data()), Len(raw), &size, 0)) ||
      size != kX25519Size) {
    Wipe(raw);
    return false;
  }
  // The raw secret comes back byte-reversed relative to the RFC 7748 encoding.
  std::reverse(raw.begin(), raw.end());
  unsigned char any = 0;
  for (char c : raw) any |= static_cast<unsigned char>(c);
  if (any == 0) return false;
  shared = std::move(raw);
  return true;
}

bool Ed25519Verify(std::string_view public_key, std::string_view message,
                   std::string_view signature) {
  if (public_key.size() != kEd25519PublicKeySize ||
      signature.size() != kEd25519SignatureSize) {
    return false;
  }
  return hexlm_monocypher::crypto_ed25519_check(
             reinterpret_cast<const uint8_t*>(signature.data()),
             reinterpret_cast<const uint8_t*>(public_key.data()),
             reinterpret_cast<const uint8_t*>(message.data()), message.size()) == 0;
}

bool ConstantTimeEqual(std::string_view a, std::string_view b) {
  if (a.size() != b.size()) return false;
  unsigned char diff = 0;
  for (size_t i = 0; i < a.size(); i++) {
    diff |= static_cast<unsigned char>(a[i] ^ b[i]);
  }
  return diff == 0;
}

void Wipe(std::string& secret) {
  if (!secret.empty()) SecureZeroMemory(secret.data(), secret.size());
  secret.clear();
}

}

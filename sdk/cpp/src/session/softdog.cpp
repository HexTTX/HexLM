#include "session/softdog.h"

#include <windows.h>
#include <bcrypt.h>

#pragma comment(lib, "bcrypt.lib")

#include <cstring>

#include "crypto/primitives.h"
#include "monocypher-ed25519.h"

namespace hexlm {

namespace {

std::string Hex(std::string_view bytes) {
  static const char kDigits[] = "0123456789abcdef";
  std::string out;
  for (unsigned char c : bytes) {
    out.push_back(kDigits[c >> 4]);
    out.push_back(kDigits[c & 15]);
  }
  return out;
}

class Ed25519Dog final : public Dog {
 public:
  explicit Ed25519Dog(const uint8_t seed[32]) {
    uint8_t copy[32];
    std::memcpy(copy, seed, sizeof copy);
    // Monocypher wipes the seed it is given, hence the copy.
    hexlm_monocypher::crypto_ed25519_key_pair(secret_, public_, copy);
  }
  ~Ed25519Dog() override { SecureZeroMemory(secret_, sizeof secret_); }

  std::string KeyVer() const override { return "ed25519"; }
  std::string PublicKey() const override {
    return Hex(std::string_view(reinterpret_cast<const char*>(public_), sizeof public_));
  }
  bool Sign(const std::string& message, std::string& signature) override {
    signature.assign(64, '\0');
    hexlm_monocypher::crypto_ed25519_sign(reinterpret_cast<uint8_t*>(signature.data()), secret_,
                                          reinterpret_cast<const uint8_t*>(message.data()),
                                          message.size());
    return true;
  }

 private:
  uint8_t secret_[64] = {};
  uint8_t public_[32] = {};
};

// CNG signs P-256 as r||s of 32 bytes each, which is the dog encoding already.
class P256Dog final : public Dog {
 public:
  ~P256Dog() override {
    if (key_) BCryptDestroyKey(key_);
  }

  bool Init() {
    if (BCryptGenerateKeyPair(BCRYPT_ECDSA_P256_ALG_HANDLE, &key_, 256, 0) < 0 ||
        BCryptFinalizeKeyPair(key_, 0) < 0) {
      return false;
    }
    UCHAR blob[sizeof(BCRYPT_ECCKEY_BLOB) + 64];
    ULONG size = 0;
    if (BCryptExportKey(key_, nullptr, BCRYPT_ECCPUBLIC_BLOB, blob, sizeof blob, &size, 0) < 0 ||
        size != sizeof blob) {
      return false;
    }
    // Compressed point: 02 or 03 by the parity of y, then x; CNG writes x and y big-endian.
    const UCHAR* x = blob + sizeof(BCRYPT_ECCKEY_BLOB);
    const UCHAR* y = x + 32;
    std::string point(1, static_cast<char>(2 + (y[31] & 1)));
    point.append(reinterpret_cast<const char*>(x), 32);
    public_ = Hex(point);
    return true;
  }

  std::string KeyVer() const override { return "p256"; }
  std::string PublicKey() const override { return public_; }
  bool Sign(const std::string& message, std::string& signature) override {
    std::string digest;
    if (!crypto::Sha256(message, digest)) return false;
    signature.assign(64, '\0');
    ULONG size = 0;
    return BCryptSignHash(key_, nullptr, reinterpret_cast<PUCHAR>(digest.data()),
                          static_cast<ULONG>(digest.size()),
                          reinterpret_cast<PUCHAR>(signature.data()), 64, &size, 0) >= 0 &&
           size == 64;
  }

 private:
  BCRYPT_KEY_HANDLE key_ = nullptr;
  std::string public_;
};

}

Error NewSoftDog(std::string_view key_ver, std::string_view seed, std::shared_ptr<Dog>& out) {
  if (key_ver == "ed25519") {
    uint8_t raw[32];
    if (seed.empty()) {
      if (!crypto::RandomBytes(raw, sizeof raw)) return Error::Of(ErrorCode::kSystem, "no randomness");
    } else if (seed.size() == sizeof raw) {
      std::memcpy(raw, seed.data(), sizeof raw);
    } else {
      return Error::Of(ErrorCode::kInvalidArgument, "a soft dog seed is 32 bytes");
    }
    out = std::make_shared<Ed25519Dog>(raw);
    SecureZeroMemory(raw, sizeof raw);
    return Error{};
  }
  if (key_ver == "p256") {
    if (!seed.empty()) {
      return Error::Of(ErrorCode::kInvalidArgument, "a P-256 soft dog is always random");
    }
    auto dog = std::make_shared<P256Dog>();
    if (!dog->Init()) return Error::Of(ErrorCode::kSystem, "making a P-256 key failed");
    out = std::move(dog);
    return Error{};
  }
  return Error::Of(ErrorCode::kInvalidArgument, "soft dogs are ed25519 or p256");
}

}

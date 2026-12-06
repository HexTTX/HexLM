#include "crypto/keys.h"

#include <utility>

#include "crypto/hpke.h"
#include "crypto/primitives.h"
#include "pb/wire.h"
#include "util/base64.h"

namespace hexlm::crypto {

namespace {

// A reissue response envelope is sealed once per old reissue key, so it uses a zero nonce.
const std::string kZeroIv(kIvSize, '\0');
constexpr char kReissueReqIvPrefix[] = "hexlm/reissue-req-iv/v1";

bool SealAt(std::string_view key, std::string_view write_iv, uint64_t seq, std::string_view aad,
            std::string_view plaintext, std::string& out) {
  if (seq >= kSeqLimit) return false;
  return AesGcmSeal(key, SequenceIv(write_iv, seq), aad, plaintext, out);
}

bool OpenAt(std::string_view key, std::string_view write_iv, uint64_t seq, std::string_view aad,
            std::string_view ciphertext, std::string& out) {
  if (seq >= kSeqLimit) return false;
  return AesGcmOpen(key, SequenceIv(write_iv, seq), aad, ciphertext, out);
}

bool ZeroIvOpen(std::string_view reissue_key, std::string_view label, std::string_view aad,
                std::string_view ciphertext, std::string& out) {
  if (reissue_key.size() != kSecretSize) return false;
  std::string key;
  bool ok = Derive(reissue_key, label, kAeadKeySize, key) &&
            AesGcmOpen(key, kZeroIv, aad, ciphertext, out);
  Wipe(key);
  return ok;
}

void AppendU32(std::string& out, uint32_t v) {
  for (int shift = 24; shift >= 0; shift -= 8) {
    out.push_back(static_cast<char>((v >> shift) & 0xFF));
  }
}

void AppendU64(std::string& out, uint64_t v) {
  for (int shift = 56; shift >= 0; shift -= 8) {
    out.push_back(static_cast<char>((v >> shift) & 0xFF));
  }
}

// Derives a unique 12-byte GCM IV per reissue request so retries under the same reissue key
// never reuse an IV.
bool ReissueReqIv(std::string_view aad, std::string_view nonce, std::string& iv) {
  if (aad.size() > UINT32_MAX) return false;
  std::string input;
  input.reserve(sizeof(kReissueReqIvPrefix) + 4 + aad.size() + nonce.size());
  input.append(kReissueReqIvPrefix, sizeof(kReissueReqIvPrefix));
  AppendU32(input, static_cast<uint32_t>(aad.size()));
  input.append(aad);
  input.append(nonce);
  std::string digest;
  if (!Sha256(input, digest) || digest.size() < kIvSize) return false;
  iv.assign(digest.data(), kIvSize);
  return true;
}

bool CutFieldImpl(std::string_view payload, uint32_t field_num, std::string& rest,
                  std::string& value, bool& found) {
  const auto* begin = reinterpret_cast<const uint8_t*>(payload.data());
  pb::Reader reader(begin, payload.size());
  std::string kept;
  kept.reserve(payload.size());
  std::string extracted;
  found = false;
  pb::Field field;
  for (const uint8_t* start = reader.Position(); reader.Next(field); start = reader.Position()) {
    if (field.number != field_num) {
      kept.append(reinterpret_cast<const char*>(start),
                  static_cast<size_t>(reader.Position() - start));
      continue;
    }
    if (found || field.wire != 2) return false;
    extracted.assign(reinterpret_cast<const char*>(field.bytes), field.length);
    found = true;
  }
  if (!reader.Ok()) return false;
  rest = std::move(kept);
  value = std::move(extracted);
  return true;
}

bool VerifyPrefixedToken(std::string_view sign_public, std::string_view prefix,
                         std::string_view payload, std::string_view sig) {
  std::string message;
  message.reserve(prefix.size() + payload.size());
  message.append(prefix);
  message.append(payload);
  return Ed25519Verify(sign_public, message, sig);
}

}

bool Derive(std::string_view secret, std::string_view label, size_t n, std::string& out) {
  std::string prk;
  bool ok = HkdfExtract("", secret, prk) && HkdfExpand(prk, label, n, out);
  Wipe(prk);
  return ok;
}

std::string SequenceIv(std::string_view write_iv, uint64_t seq) {
  std::string iv(kIvSize, '\0');
  for (size_t i = 0; i < 8; i++) {
    iv[kIvSize - 1 - i] = static_cast<char>((seq >> (8 * i)) & 0xFF);
  }
  for (size_t i = 0; i < kIvSize && i < write_iv.size(); i++) {
    iv[i] = static_cast<char>(iv[i] ^ write_iv[i]);
  }
  return iv;
}

bool Session::Create(std::string_view session_key, Session& out) {
  if (session_key.size() != kSecretSize) return false;
  Session s;
  if (!Derive(session_key, kLabelKeyC2S, kAeadKeySize, s.c2s_key_) ||
      !Derive(session_key, kLabelKeyS2C, kAeadKeySize, s.s2c_key_) ||
      !Derive(session_key, kLabelIvC2S, kIvSize, s.c2s_iv_) ||
      !Derive(session_key, kLabelIvS2C, kIvSize, s.s2c_iv_) ||
      !Derive(session_key, kLabelRespMac, kMacSize, s.resp_mac_key_)) {
    return false;
  }
  out = std::move(s);
  return true;
}

Session::Session(Session&& other) noexcept { *this = std::move(other); }

Session& Session::operator=(Session&& other) noexcept {
  if (this != &other) {
    Clear();
    c2s_key_ = std::move(other.c2s_key_);
    s2c_key_ = std::move(other.s2c_key_);
    c2s_iv_ = std::move(other.c2s_iv_);
    s2c_iv_ = std::move(other.s2c_iv_);
    resp_mac_key_ = std::move(other.resp_mac_key_);
    // A moved-from string may keep its buffer under the small-string optimization.
    other.Clear();
  }
  return *this;
}

Session::~Session() { Clear(); }

void Session::Clear() {
  Wipe(c2s_key_);
  Wipe(s2c_key_);
  Wipe(c2s_iv_);
  Wipe(s2c_iv_);
  Wipe(resp_mac_key_);
}

bool Session::SealRequest(uint64_t seq, std::string_view aad, std::string_view plaintext,
                          std::string& out) const {
  return SealAt(c2s_key_, c2s_iv_, seq, aad, plaintext, out);
}

bool Session::OpenResponse(uint64_t seq, std::string_view aad, std::string_view ciphertext,
                           std::string& out) const {
  return OpenAt(s2c_key_, s2c_iv_, seq, aad, ciphertext, out);
}

bool Session::ResponseMac(std::initializer_list<std::string_view> parts, std::string& mac) const {
  return HmacSha256(resp_mac_key_, parts, mac);
}

bool RequestMac(std::string_view sign_key, std::initializer_list<std::string_view> parts,
                std::string& mac) {
  return HmacSha256(sign_key, parts, mac);
}

bool SealReissueNonce(std::string_view reissue_key, std::string_view aad, std::string_view nonce,
                      std::string& out) {
  if (reissue_key.size() != kSecretSize) return false;
  std::string key, iv, sealed;
  bool ok = Derive(reissue_key, kLabelReissueReq, kAeadKeySize, key) &&
            ReissueReqIv(aad, nonce, iv) && AesGcmSeal(key, iv, aad, nonce, sealed);
  Wipe(key);
  if (!ok) return false;
  out = std::move(iv);
  out.append(sealed);
  return true;
}

bool OpenReissueEnvelope(std::string_view old_reissue_key, std::string_view aad,
                         std::string_view ciphertext, std::string& out) {
  return ZeroIvOpen(old_reissue_key, kLabelReissueResp, aad, ciphertext, out);
}

bool ParsePublicKey(std::string_view text, VersionKey& out) {
  if (text.substr(0, kPublicKeyPrefix.size()) != kPublicKeyPrefix) return false;
  std::string raw;
  if (!util::Base64Decode(std::string(text.substr(kPublicKeyPrefix.size())), raw) ||
      raw.size() != kEd25519PublicKeySize + kX25519Size) {
    return false;
  }
  out.sign_public = raw.substr(0, kEd25519PublicKeySize);
  out.exchange_public = raw.substr(kEd25519PublicKeySize);
  return true;
}

bool SealIdentity(std::string_view exchange_public, std::string_view aad,
                  std::string_view plaintext, std::string& out) {
  return HpkeSeal(exchange_public, kInfoBoot, aad, plaintext, out);
}

bool OpenEnvelope(std::string_view reply_private, std::string_view aad, std::string_view envelope,
                  std::string& out) {
  return HpkeOpen(reply_private, kInfoEnvelope, aad, envelope, out);
}

bool CutField(std::string_view payload, uint32_t field_num, std::string& rest, std::string& value) {
  bool found = false;
  return CutFieldImpl(payload, field_num, rest, value, found);
}

bool CutSig(std::string_view payload, std::string& rest, std::string& sig) {
  bool found = false;
  return CutFieldImpl(payload, kSigField, rest, sig, found) && found;
}

bool VerifyBootResp(std::string_view sign_public, std::string_view signed_header,
                    std::string_view payload) {
  std::string rest, sig;
  if (!CutSig(payload, rest, sig) || sig.size() != kEd25519SignatureSize) return false;
  std::string message(signed_header);
  message.append(rest);
  return Ed25519Verify(sign_public, message, sig);
}

bool VerifyLease(std::string_view sign_public, std::string_view lease_bytes, std::string_view sig) {
  return VerifyPrefixedToken(sign_public, kLeasePrefix, lease_bytes, sig);
}

bool VerifyGraceGrant(std::string_view sign_public, std::string_view grant_bytes,
                      std::string_view sig) {
  return VerifyPrefixedToken(sign_public, kGracePrefix, grant_bytes, sig);
}

bool VerifyFuncCallerToken(std::string_view sign_public, std::string_view claims_bytes,
                           std::string_view sig) {
  return VerifyPrefixedToken(sign_public, kFuncCallerPrefix, claims_bytes, sig);
}

bool VerifyReject(std::string_view sign_public, std::string_view signed_header,
                  std::string_view raw_payload, bool& present) {
  present = false;
  std::string rest, sig;
  if (!CutField(raw_payload, kRejectSigField, rest, sig)) return false;
  if (sig.empty()) return true;
  present = true;
  std::string message;
  message.reserve(kRejectPrefix.size() + signed_header.size() + rest.size());
  message.append(kRejectPrefix).append(signed_header).append(rest);
  return Ed25519Verify(sign_public, message, sig);
}

std::string DogSignedMessage(std::string_view inner_nonce, std::string_view reply_public,
                             uint64_t timestamp) {
  std::string message;
  message.reserve(kDogMessageSize);
  message.append(inner_nonce).append(reply_public);
  AppendU64(message, timestamp);
  return message;
}

std::string DogSignedMessageV2(std::string_view software_id, std::string_view version_id,
                               std::string_view inner_nonce, std::string_view reply_public,
                               uint64_t timestamp) {
  std::string message;
  message.reserve(kDogAuthV2Prefix.size() + software_id.size() + 1 + version_id.size() + 1 +
                  inner_nonce.size() + reply_public.size() + 8);
  message.append(kDogAuthV2Prefix);
  message.append(software_id);
  message.push_back('\0');
  message.append(version_id);
  message.push_back('\0');
  message.append(inner_nonce);
  message.append(reply_public);
  AppendU64(message, timestamp);
  return message;
}

}

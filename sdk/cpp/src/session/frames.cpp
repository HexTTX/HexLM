#include "session/frames.h"

#include <algorithm>
#include <utility>

#include "crypto/primitives.h"

namespace hexlm::frames {

namespace {

uint64_t UnixMs(int64_t ms) { return ms < 0 ? 0 : static_cast<uint64_t>(ms); }

std::string NonceBytes(const wire::Nonce& nonce) {
  return std::string(reinterpret_cast<const char*>(nonce.data()), nonce.size());
}

Error Bad(std::string detail) { return Error::Of(ErrorCode::kBadResponse, std::move(detail)); }

bool HasNonZeroSig(const wire::Signature& sig) {
  return std::any_of(sig.begin(), sig.end(), [](uint8_t b) { return b != 0; });
}

// Verifies RejectPayload.sig (field 17) when present. Fails closed if wire data is malformed or
// if a signature is present and does not verify under the version key.
Error VerifyRejectSig(std::string_view sign_public, const wire::ResponseHeader& header,
                      std::string_view payload, Result& out) {
  if (sign_public.empty()) return Error{};
  bool present = false;
  if (!crypto::VerifyReject(sign_public, header.SignedBytes(), payload, present)) {
    return Bad("reject signature does not verify");
  }
  if (present) out.authenticated = true;
  return Error{};
}

// Parses a response and runs the checks every response must pass: the frame format and the
// nonce echo. A rejection's payload is read here, since it carries no MAC.
Error ReadCommon(const Request& req, std::string_view frame, wire::ResponseHeader& header,
                 std::string_view& payload, Result& out) {
  switch (wire::ParseResponse(frame, header, payload)) {
    case wire::ParseResult::kOk:
      break;
    case wire::ParseResult::kNotFrame:
      return Bad("response is not a frame");
    case wire::ParseResult::kVersion:
      return Bad("response frame version is not supported");
  }
  if (header.nonce_echo != req.header.nonce) {
    return Bad("response does not echo the request nonce");
  }
  out = Result{};
  out.status = static_cast<pb::Status>(header.status);
  out.srv_time_ms = static_cast<int64_t>(header.srv_time);
  out.seq = header.seq;
  if (out.status != pb::Status::kSuccess) {
    pb::RejectPayload reject;
    if (!reject.Decode(reinterpret_cast<const uint8_t*>(payload.data()), payload.size())) {
      return Bad("reject payload does not decode");
    }
    out.reject = std::move(reject);
  }
  return Error{};
}

// A bootstrap response: on success the version key's signature over header and payload must
// verify before the envelope is opened.
template <class Open>
Error ReadBoot(const Request& req, std::string_view sign_public, std::string_view frame,
               Result& out, Bootstrap& boot, Open open) {
  wire::ResponseHeader header;
  std::string_view payload;
  if (Error err = ReadCommon(req, frame, header, payload, out); !err.ok()) return err;
  if (out.status != pb::Status::kSuccess) {
    return VerifyRejectSig(sign_public, header, payload, out);
  }
  const std::string signed_header = header.SignedBytes();
  if (!crypto::VerifyBootResp(sign_public, signed_header, payload)) {
    return Bad("bootstrap response signature does not verify");
  }
  pb::FirstAuthResp body;
  if (!body.Decode(reinterpret_cast<const uint8_t*>(payload.data()), payload.size())) {
    return Bad("bootstrap response does not decode");
  }
  std::string raw;
  if (!open(signed_header, body.key_envelope, raw)) return Bad("key envelope does not open");
  pb::KeyEnvelopePlain plain;
  const bool decoded = plain.Decode(reinterpret_cast<const uint8_t*>(raw.data()), raw.size());
  crypto::Wipe(raw);
  if (!decoded) return Bad("key envelope does not decode");
  if (plain.session_key.size() != crypto::kSecretSize ||
      plain.sign_key.size() != crypto::kSecretSize) {
    return Bad("key envelope carries keys of the wrong size");
  }
  boot = Bootstrap{};
  boot.session_id = std::move(plain.session_id);
  boot.session_key = std::move(plain.session_key);
  boot.sign_key = std::move(plain.sign_key);
  boot.reissue_key_id = std::move(plain.new_reissue_key_id);
  boot.reissue_key = std::move(plain.new_reissue_key);
  boot.rights = std::move(plain.rights_snapshot);
  boot.promo_opt_out = plain.promo_opt_out;
  boot.grace_window_ms = plain.grace_window_ms;
  if (plain.heartbeat_interval_ms) boot.heartbeat_ms = plain.heartbeat_interval_ms;
  if (plain.session_ttl_ms) boot.session_ttl_ms = plain.session_ttl_ms;
  boot.lease = std::move(plain.lease);
  boot.lease_sig = std::move(plain.lease_sig);
  boot.grace_grant = std::move(plain.grace_grant);
  boot.grace_grant_sig = std::move(plain.grace_grant_sig);
  if (!body.latest_version_id.empty()) {
    pb::ReleaseOffer release;
    release.latest_version_id = body.latest_version_id;
    release.download_url = body.download_url;
    release.manifest = body.manifest;
    release.manifest_sig = body.manifest_sig;
    release.latest_title = body.latest_title;
    release.latest_notes = body.latest_notes;
    boot.release = std::move(release);
  }
  return Error{};
}

}

std::string WireId(std::string_view stored) {
  std::string out;
  out.reserve(stored.size());
  for (char c : stored) {
    if (c != '-') out.push_back(c);
  }
  return out;
}

wire::Nonce NewNonce() {
  wire::Nonce nonce{};
  // Without randomness no frame can be safe; the request then fails its replay checks.
  crypto::RandomBytes(nonce.data(), nonce.size());
  return nonce;
}

Error Session::Create(std::string id, std::string_view session_key, std::string_view sign_key,
                      Session& out, std::string_view version_sign_public) {
  Session s;
  if (!crypto::Session::Create(session_key, s.keys_)) {
    return Error::Of(ErrorCode::kBadResponse, "session key is not 32 bytes");
  }
  s.id_ = std::move(id);
  s.sign_key_.assign(sign_key);
  s.version_sign_public_.assign(version_sign_public);
  out = std::move(s);
  return Error{};
}

Session& Session::operator=(Session&& other) noexcept {
  if (this != &other) {
    crypto::Wipe(sign_key_);
    id_ = std::move(other.id_);
    sign_key_ = std::move(other.sign_key_);
    version_sign_public_ = std::move(other.version_sign_public_);
    keys_ = std::move(other.keys_);
    crypto::Wipe(other.sign_key_);
  }
  return *this;
}

Session::~Session() { crypto::Wipe(sign_key_); }

Error Session::Sign(wire::RequestHeader& header, std::string_view payload, Request& out) const {
  std::string mac;
  if (!crypto::RequestMac(sign_key_, {header.SignedBytes(), payload}, mac)) {
    return Error::Of(ErrorCode::kSystem, "request MAC failed");
  }
  std::copy(mac.begin(), mac.end(), header.signature.begin());
  out.frame = wire::EncodeRequest(header, payload);
  out.header = header;
  return Error{};
}

Error Session::Heartbeat(int64_t now_ms, Request& out) const {
  pb::HeartbeatReq body;
  body.session_id = id_;
  wire::RequestHeader header;
  header.flag = wire::kFlagPing;
  header.timestamp = UnixMs(now_ms);
  header.nonce = NewNonce();
  return Sign(header, pb::Serialize(body), out);
}

Error Session::Daily(int64_t now_ms, uint64_t seq, std::string_view plaintext,
                     Request& out) const {
  wire::RequestHeader header;
  header.timestamp = UnixMs(now_ms);
  header.nonce = NewNonce();
  header.seq = seq;
  pb::DailyReq body;
  body.session_id = id_;
  if (!keys_.SealRequest(seq, header.SignedBytes(), plaintext, body.cipher)) {
    return Error::Of(ErrorCode::kInvalidArgument, "sequence number past the session's limit");
  }
  return Sign(header, pb::Serialize(body), out);
}

Error Session::Verify(const wire::ResponseHeader& header, std::string_view payload) const {
  std::string want;
  if (!keys_.ResponseMac({header.SignedBytes(), payload}, want)) {
    return Error::Of(ErrorCode::kSystem, "response MAC failed");
  }
  const std::string got(reinterpret_cast<const char*>(header.signature.data()),
                        header.signature.size());
  if (!crypto::ConstantTimeEqual(want, got)) return Bad("response MAC does not verify");
  return Error{};
}

Error Session::VerifyInSessionReject(const wire::ResponseHeader& header, std::string_view payload,
                                     Result& out) const {
  if (Error err = VerifyRejectSig(version_sign_public_, header, payload, out); !err.ok()) {
    return err;
  }
  if (HasNonZeroSig(header.signature)) {
    if (Error err = Verify(header, payload); !err.ok()) return err;
    out.authenticated = true;
  }
  return Error{};
}

Error Session::ReadHeartbeat(const Request& req, std::string_view frame, Result& out) const {
  wire::ResponseHeader header;
  std::string_view payload;
  if (Error err = ReadCommon(req, frame, header, payload, out); !err.ok()) return err;
  if (out.status != pb::Status::kSuccess) return VerifyInSessionReject(header, payload, out);
  if (Error err = Verify(header, payload); !err.ok()) return err;
  pb::HeartbeatResp body;
  if (!body.Decode(reinterpret_cast<const uint8_t*>(payload.data()), payload.size())) {
    return Bad("heartbeat response does not decode");
  }
  out.hint_flag = body.hint_flag;
  out.grace_grant = std::move(body.grace_grant);
  out.grace_grant_sig = std::move(body.grace_grant_sig);
  return Error{};
}

Error Session::ReadDaily(const Request& req, std::string_view frame, Result& out) const {
  wire::ResponseHeader header;
  std::string_view payload;
  if (Error err = ReadCommon(req, frame, header, payload, out); !err.ok()) return err;
  if (out.status != pb::Status::kSuccess) return VerifyInSessionReject(header, payload, out);
  if (Error err = Verify(header, payload); !err.ok()) return err;
  pb::DailyResp body;
  if (!body.Decode(reinterpret_cast<const uint8_t*>(payload.data()), payload.size())) {
    return Bad("daily response does not decode");
  }
  if (!keys_.OpenResponse(header.seq, header.SignedBytes(), body.cipher, out.plaintext)) {
    return Bad("daily response does not open");
  }
  return Error{};
}

Error Session::ReadAct(const Request& req, std::string_view frame, Result& out,
                       pb::DailyResult& body) const {
  if (Error err = ReadDaily(req, frame, out); !err.ok()) return err;
  if (out.status != pb::Status::kSuccess) return Error{};
  body = pb::DailyResult{};
  if (!body.Decode(reinterpret_cast<const uint8_t*>(out.plaintext.data()),
                   out.plaintext.size())) {
    return Bad("daily result does not decode");
  }
  return Error{};
}

void Bootstrap::Wipe() {
  crypto::Wipe(session_key);
  crypto::Wipe(sign_key);
  crypto::Wipe(reissue_key);
}

Error FirstAuth::Create(const Version& version, const pb::IdentityPlain& identity,
                        int64_t now_ms, const DogSigner& sign_dog, FirstAuth& out) {
  crypto::VersionKey key;
  if (!crypto::ParsePublicKey(version.public_key, key)) {
    return Error::Of(ErrorCode::kInvalidArgument, "not a version public key string");
  }
  FirstAuth auth;
  auth.reply_private_.assign(crypto::kX25519Size, '\0');
  std::string reply_public;
  if (!crypto::RandomBytes(auth.reply_private_.data(), auth.reply_private_.size()) ||
      !crypto::X25519PublicKey(auth.reply_private_, reply_public)) {
    return Error::Of(ErrorCode::kSystem, "making the reply key failed");
  }
  wire::RequestHeader header;
  header.flag = wire::kFlagBoot;
  header.timestamp = UnixMs(now_ms);
  header.nonce = NewNonce();
  pb::IdentityPlain plain = identity;
  plain.inner_nonce = NonceBytes(header.nonce);
  plain.reply_pub = reply_public;
  if (plain.hard_key && sign_dog) {
    plain.hard_key->sig_version = 2;
    if (!sign_dog(crypto::DogSignedMessageV2(version.software_id, version.version_id,
                                             plain.inner_nonce, plain.reply_pub, header.timestamp),
                  plain.hard_key->dog_sig)) {
      return Error::Of(ErrorCode::kSystem, "the hardware key did not sign");
    }
  }
  std::string raw = pb::Serialize(plain);
  std::string aad;
  pb::FirstAuthReq body;
  body.software_id = version.software_id;
  body.version_id = version.version_id;
  const bool sealed =
      wire::BootAad(header.SignedBytes(), version.software_id, version.version_id, aad) &&
      crypto::SealIdentity(key.exchange_public, aad, raw, body.identity_cipher);
  crypto::Wipe(raw);
  if (!sealed) return Error::Of(ErrorCode::kSystem, "sealing the identity failed");
  auth.request_.frame = wire::EncodeRequest(header, pb::Serialize(body));
  auth.request_.header = header;
  auth.sign_public_ = std::move(key.sign_public);
  out = std::move(auth);
  return Error{};
}

FirstAuth::~FirstAuth() { crypto::Wipe(reply_private_); }

Error FirstAuth::Read(std::string_view frame, Result& out, Bootstrap& boot) const {
  return ReadBoot(request_, sign_public_, frame, out, boot,
                  [this](const std::string& signed_header, const std::string& envelope,
                         std::string& raw) {
                    return crypto::OpenEnvelope(reply_private_, signed_header, envelope, raw);
                  });
}

Error Reissue::Create(const Version& version, std::string key_id, std::string_view key,
                      int64_t now_ms, Reissue& out, std::string device_id,
                      std::optional<wire::Nonce> fixed_nonce) {
  crypto::VersionKey version_key;
  if (!crypto::ParsePublicKey(version.public_key, version_key)) {
    return Error::Of(ErrorCode::kInvalidArgument, "not a version public key string");
  }
  wire::RequestHeader header;
  header.flag = wire::kFlagBoot | wire::kFlagReis;
  header.timestamp = UnixMs(now_ms);
  header.nonce = fixed_nonce.value_or(NewNonce());
  std::string aad;
  pb::ReissueReq body;
  body.software_id = version.software_id;
  body.version_id = version.version_id;
  body.reissue_key_id = std::move(key_id);
  body.device_id = std::move(device_id);
  if (!wire::BootAad(header.SignedBytes(), version.software_id, version.version_id, aad) ||
      !crypto::SealReissueNonce(key, aad, NonceBytes(header.nonce), body.nonce_cipher)) {
    return Error::Of(ErrorCode::kInvalidArgument, "the stored reissue key cannot seal");
  }
  Reissue r;
  r.request_.frame = wire::EncodeRequest(header, pb::Serialize(body));
  r.request_.header = header;
  r.key_.assign(key);
  r.sign_public_ = std::move(version_key.sign_public);
  out = std::move(r);
  return Error{};
}

Reissue::~Reissue() { crypto::Wipe(key_); }

Error Reissue::Read(std::string_view frame, Result& out, Bootstrap& boot) const {
  return ReadBoot(request_, sign_public_, frame, out, boot,
                  [this](const std::string& signed_header, const std::string& envelope,
                         std::string& raw) {
                    return crypto::OpenReissueEnvelope(key_, signed_header, envelope, raw);
                  });
}

}

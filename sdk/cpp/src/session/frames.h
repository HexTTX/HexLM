#pragma once

/// @file frames.h
/// @brief The terminal protocol from the client side, one frame at a time: building request
/// frames and checking their responses. The port of the Go SDK's termclient.

#include <cstdint>
#include <functional>
#include <optional>
#include <string>
#include <string_view>

#include "crypto/keys.h"
#include "pb/term_pb.h"
#include "session/error.h"
#include "wire/frame.h"

namespace hexlm::frames {

/// Media type of request and response bodies on POST /term.
inline constexpr std::string_view kContentType = "application/x-hexlm-frame";
/// The pace a terminal keeps when the key envelope leaves it out.
inline constexpr uint64_t kDefaultHeartbeatMs = 120'000;
inline constexpr uint64_t kDefaultSessionTtlMs = 360'000;

/// What a build embeds about itself, IDs in their wire form (hyphens dropped).
struct Version {
  std::string software_id;
  std::string version_id;
  std::string public_key;
};

/// An ID as the protocol carries it: the stored form without its hyphens.
std::string WireId(std::string_view stored);

/// A frame the client built, kept to check its response against.
struct Request {
  std::string frame;
  wire::RequestHeader header;
};

/// A response that passed its checks.
struct Result {
  pb::Status status{};
  int64_t srv_time_ms = 0;
  uint64_t seq = 0;
  std::optional<pb::RejectPayload> reject;  ///< Set for a non-zero status.
  bool authenticated = false;               ///< Verified RejectPayload.sig or ResponseMAC on refusal.
  uint32_t hint_flag = 0;                   ///< Hint of a successful heartbeat.
  std::string grace_grant;                  ///< Optional refreshed GraceGrant from HeartbeatResp.
  std::string grace_grant_sig;              ///< Ed25519 signature over grace_grant.
  std::string plaintext;                    ///< Opened result of a successful daily request.
};

/// A terminal session as the client holds it. Immutable after Create; safe to share across
/// threads. Wipes its keys on destruction.
class Session {
 public:
  static Error Create(std::string id, std::string_view session_key, std::string_view sign_key,
                      Session& out, std::string_view version_sign_public = {});
  Session() = default;
  Session(Session&&) noexcept = default;
  Session& operator=(Session&&) noexcept;
  ~Session();

  const std::string& id() const { return id_; }

  /// A signed heartbeat frame stamped with now_ms.
  Error Heartbeat(int64_t now_ms, Request& out) const;
  /// Seals plaintext at a chosen sequence number with a fresh nonce.
  Error Daily(int64_t now_ms, uint64_t seq, std::string_view plaintext, Request& out) const;
  /// Checks a heartbeat response; hint_flag is set on success.
  Error ReadHeartbeat(const Request& req, std::string_view frame, Result& out) const;
  /// Checks a daily response and opens its result on success.
  Error ReadDaily(const Request& req, std::string_view frame, Result& out) const;
  /// ReadDaily, then decodes a successful result.
  Error ReadAct(const Request& req, std::string_view frame, Result& out,
                pb::DailyResult& body) const;

 private:
  Error Sign(wire::RequestHeader& header, std::string_view payload, Request& out) const;
  Error Verify(const wire::ResponseHeader& header, std::string_view payload) const;
  Error VerifyInSessionReject(const wire::ResponseHeader& header, std::string_view payload,
                              Result& out) const;

  std::string id_;
  std::string sign_key_;
  std::string version_sign_public_;
  crypto::Session keys_;
};

/// Session material a successful bootstrap delivers.
struct Bootstrap {
  std::string session_id;
  std::string session_key;  ///< Raw, for sharing between processes; never on disk.
  std::string sign_key;
  std::string reissue_key_id;
  std::string reissue_key;
  std::optional<pb::RightsSnapshot> rights;
  bool promo_opt_out = false;
  uint64_t grace_window_ms = 0;
  uint64_t heartbeat_ms = kDefaultHeartbeatMs;
  uint64_t session_ttl_ms = kDefaultSessionTtlMs;
  std::string lease;
  std::string lease_sig;
  std::string grace_grant;
  std::string grace_grant_sig;
  std::optional<pb::ReleaseOffer> release;  ///< Newest build the version key signed, if any.

  void Wipe();
};

/// Signs the message a hardware key signs; returns false on failure.
using DogSigner = std::function<bool(const std::string& message, std::string& signature)>;

/// A first authentication request, with the one-time reply key its response is sealed to.
class FirstAuth {
 public:
  /// Builds the frame stamped with now_ms; the inner nonce and reply key are filled in here.
  /// A hardware key identity signs through sign_dog when it is set.
  static Error Create(const Version& version, const pb::IdentityPlain& identity, int64_t now_ms,
                      const DogSigner& sign_dog, FirstAuth& out);
  FirstAuth() = default;
  FirstAuth(FirstAuth&&) noexcept = default;
  FirstAuth& operator=(FirstAuth&&) noexcept = default;
  ~FirstAuth();

  const Request& request() const { return request_; }
  /// Checks the response: the version key's signature first, then the key envelope.
  Error Read(std::string_view frame, Result& out, Bootstrap& boot) const;

 private:
  Request request_;
  std::string reply_private_;
  std::string sign_public_;
};

/// A session rebuild request, with the key it proves, which also opens its response.
class Reissue {
 public:
  static Error Create(const Version& version, std::string key_id, std::string_view key,
                      int64_t now_ms, Reissue& out, std::string device_id = {},
                      std::optional<wire::Nonce> fixed_nonce = std::nullopt);
  Reissue() = default;
  Reissue(Reissue&&) noexcept = default;
  Reissue& operator=(Reissue&&) noexcept = default;
  ~Reissue();

  const Request& request() const { return request_; }
  Error Read(std::string_view frame, Result& out, Bootstrap& boot) const;

 private:
  Request request_;
  std::string key_;
  std::string sign_public_;
};

/// A fresh random header nonce.
wire::Nonce NewNonce();

}

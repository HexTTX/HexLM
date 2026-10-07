#pragma once

/// @file client.h
/// @brief The session runtime: one Client per software line signs in or resumes the stored
/// device chain, sends daily requests, keeps the session alive with heartbeats, rebuilds it when
/// the server drops it, shares it with every instance of the line on the Windows logon (Go SDK
/// instances included), and hands messages and session ends to the host. It draws no interface.
///
/// The rules are the Go SDK's (sdk/go/hexlm), rule for rule.

#include <atomic>
#include <cstdint>
#include <filesystem>
#include <functional>
#include <memory>
#include <mutex>
#include <optional>
#include <set>
#include <string>
#include <thread>

#include "pb/term_pb.h"
#include "session/cancel.h"
#include "session/error.h"
#include "session/frames.h"
#include "session/shared_area.h"
#include "session/store.h"
#include "session/transport.h"

namespace hexlm {

/// The SDK's version; all four SDKs share one number.
inline constexpr const char* kSdkVersion = "1.0.0";

/// Signs as a hardware key. Implementations must be thread-safe.
class Dog {
 public:
  virtual ~Dog() = default;
  /// The key version: ed25519, p256 or sm2.
  virtual std::string KeyVer() const = 0;
  /// The public key as the dog encodes it, in hex.
  virtual std::string PublicKey() const = 0;
  /// Signs message with a 64-byte signature; returns false when the dog refuses or is gone.
  virtual bool Sign(const std::string& message, std::string& signature) = 0;
};

/// A message the server held for the identity, for the host to show.
struct Message {
  std::string id;
  uint32_t style_id = 0;  ///< How to show it; 0 is plain text and unknown values fall back to it.
  std::string content;
  pb::MsgPriority priority{};
  std::string record_id;  ///< The enforcement record an enforcement notice is about.
};

/// Why the session is gone.
struct SessionEnd {
  /// 20 revoked version, 21 gate closed, 29 kicked by a newer sign-in, 62 frozen, 67 dropped by
  /// risk control, 23 when the chain cannot be rebuilt.
  pb::Status status{};
  std::optional<pb::RejectPayload> reject;  ///< On 20 it names the build to move to.
  bool sign_in_required = false;            ///< Only a new sign-in brings the session back.
};

/// Whether the identity may keep working while the server cannot be reached.
struct Grace {
  bool allowed = false;      ///< Inside the offline window the server granted.
  int64_t until_ms = 0;      ///< When the window closes on the local clock; 0 without one.
  bool rolled_back = false;  ///< The clock went back or stood still; the window is used up.
};

/// What a host fills in when it builds its client. IDs and keys come from the version row in
/// the console and are fixed for a build.
struct Config {
  std::string server_url;   ///< Such as https://lm.example.com; /term is appended.
  std::string software_id;  ///< As the console shows it; hyphens are dropped before sending.
  std::string version_id;
  std::string version_key;  ///< hlmv1: followed by base64.
  /// This build's version as people read it; the default device name is the system and this.
  std::string app_version;

  std::string device_id;         ///< Overrides the identifier derived from the machine.
  std::shared_ptr<Store> store;  ///< Null keeps the chain in a DPAPI-sealed file.
  std::filesystem::path store_dir;  ///< Empty uses %LOCALAPPDATA%\HexLM\<line>.
  /// Signs for a hardware key identity, so the SDK can sign in again on its own when the device
  /// chain can no longer be rebuilt; null leaves that to the host.
  std::shared_ptr<Dog> dog;
  std::shared_ptr<Transport> transport;  ///< Null uses WinHTTP.

  /// Receives each message once per process; it counts as shown when the callback returns.
  /// Null drops messages, still acknowledging them. Runs on an SDK or caller thread, never under
  /// an SDK lock, so it may call back into the client.
  std::function<void(const Message&)> on_message;
  /// Hears that the server ended the session or refused to rebuild it. Same threading.
  std::function<void(const SessionEnd&)> on_session_end;

  /// Bounds the random wait before the first bootstrap after start; 0 means 3000 ms and a
  /// negative value none.
  int64_t start_jitter_ms = 0;
};

/// One instance of the host's software talking to the server. Thread-safe. Instances of one
/// line on a Windows logon share a single session through the instance lock.
class Client {
 public:
  /// Checks cfg, opens the shared area and counts this instance in.
  static Error Create(Config cfg, std::unique_ptr<Client>& out);
  /// Closes the client if Close was not called.
  ~Client();
  Client(const Client&) = delete;
  Client& operator=(const Client&) = delete;

  const std::string& device_id() const { return device_id_; }

  /// Joins the session another instance holds, or rebuilds one from the stored chain.
  /// kSignInRequired means the host has to sign in.
  Error Resume(int64_t timeout_ms);
  /// Opens a new device chain with identity and makes its session every instance's. A hardware
  /// key identity signs through Config::dog. A refusal is kRefused with what the host needs
  /// next in reject, such as a human check or a third-party ticket.
  Error SignIn(const pb::IdentityPlain& identity, int64_t timeout_ms);
  /// Sends one daily request: numbers it, carries the pending message receipt, retries network
  /// failures, rebuilds a dropped session, and hands any message to on_message. Write actions
  /// need an op_id, which stays the same across retries.
  Error Do(pb::DailyPlain plain, pb::DailyResult& out, int64_t timeout_ms);
  /// The last entitlement snapshot the server sent, for display only.
  std::optional<pb::RightsSnapshot> Rights() const;
  /// The newest build the server offered at the last bootstrap.
  std::optional<pb::ReleaseOffer> Release() const;
  /// Stops this instance. The last instance to close ends the session on the server, which
  /// frees an organization seat at once; the chain stays for the next Resume. Idempotent. It
  /// may be called from a callback, but the client must then be destroyed outside callbacks.
  Error Close();
  /// Ends the session for every instance and forgets the chain on this machine.
  Error SignOut(int64_t timeout_ms);
  /// The three offline grace rules applied to the stored chain. Only hardware key identities
  /// are granted a window.
  Error Offline(Grace& out, int64_t timeout_ms);

 private:
  Client() = default;

  bool IsClosed() const;
  int64_t Now() const;  // Local clock moved by the server offset, Unix ms.
  Error Post(const Ctx& ctx, const std::string& frame, std::string& body);
  Error DoCtx(const Ctx& ctx, pb::DailyPlain plain, pb::DailyResult& out);
  Error Next(const Ctx& ctx, std::shared_ptr<const frames::Session>& session, uint64_t& gen,
             uint64_t& seq);
  Error AdoptLocked(SharedState st);
  std::shared_ptr<const frames::Session> CurrentSession() const;
  void DropSession();
  Error IdentityKind(pb::IdentityPlain& plain, std::string& kind);
  Error FirstAuthLocked(const Ctx& ctx, SharedState st, const pb::IdentityPlain& identity);
  Error ReissueLocked(const Ctx& ctx, SharedState st, const ChainRecord& record);
  Error PublishLocked(SharedState st, int64_t srv_time_ms, frames::Bootstrap& boot,
                      const std::string& kind);
  Error Rebuild(const Ctx& ctx, uint64_t gen);
  Error RebuildLocked(const Ctx& ctx, SharedState st, uint64_t gen);
  void EndSession(uint64_t gen, pb::Status status, std::optional<pb::RejectPayload> reject,
                  bool sign_in);
  void EndSessionLocked(SharedState st, uint64_t gen, pb::Status status,
                        std::optional<pb::RejectPayload> reject, bool sign_in);
  void Report();
  void SendEnd(const Ctx& ctx, const frames::Session& session, uint64_t seq);
  void Observe(int64_t srv_time_ms);
  void Calibrate(int64_t srv_time_ms);
  void SaveAnchorsLocked(bool force);
  void Absorb(const pb::DailyResult& out);
  void Deliver(const pb::PendingMsg& msg);
  std::string PendingAck() const;
  void SettleAck(const std::string& ack);
  void FetchMessages(const Ctx& ctx);
  Error StartJitter(const Ctx& ctx);
  void StartBeating();
  void BeatLoop();
  void Beat(const Ctx& parent);

  Config cfg_;
  frames::Version version_;
  std::shared_ptr<Transport> transport_;
  std::shared_ptr<Store> store_;
  SharedArea area_;
  std::string device_id_;
  int64_t jitter_ms_ = 0;
  std::atomic<int64_t> offset_ms_{0};  // Server time minus local time, from the last response.
  Canceller stop_;                     // Ends the heartbeat loop.
  std::thread beater_;

  mutable std::mutex mu_;
  // Everything below is this process's view, guarded by mu_.
  bool closed_ = false;
  uint64_t gen_ = 0;  // Generation of the shared session the view was built from.
  std::shared_ptr<const frames::Session> session_;
  uint64_t heartbeat_ms_ = 0;
  std::string ack_;  // Message to acknowledge on the next request.
  std::set<std::string> shown_;
  std::optional<pb::RightsSnapshot> rights_;
  std::optional<pb::ReleaseOffer> release_;
  uint64_t reported_ = 0;  // Generation whose end the host has heard about.
  std::optional<SessionEnd> ending_;
  bool jittered_ = false;
  bool beating_ = false;
  bool anchor_due_ = false;  // A verified server time awaits being written to the chain.
  std::chrono::steady_clock::time_point saved_at_{};
};

}

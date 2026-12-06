#pragma once

/// @file client.h
/// @brief The session runtime: one Client per software line signs in or resumes the stored
/// device chain, sends daily requests, keeps the session alive with heartbeats, rebuilds it when
/// the server drops it, shares it with every instance of the line on the Windows logon (Go SDK
/// instances included), and hands messages and session ends to the host. It draws no interface.
///
/// The rules are the Go SDK's (sdk/go/hexlm), rule for rule.

#include <atomic>
#include <condition_variable>
#include <cstdint>
#include <deque>
#include <filesystem>
#include <functional>
#include <memory>
#include <map>
#include <mutex>
#include <optional>
#include <set>
#include <string>
#include <thread>
#include <vector>

#include "pb/term_pb.h"
#include "session/cancel.h"
#include "session/certpin.h"
#include "session/codesign.h"
#include "session/error.h"
#include "session/frames.h"
#include "session/shared_area.h"
#include "session/store.h"
#include "session/transport.h"

namespace hexlm {

/// The SDK's version; all four SDKs share one number.
inline constexpr const char* kSdkVersion = "1.0.1";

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

/// A verified server-signed entitlement lease returned by Attest or cached from bootstrap.
struct AttestResult {
  std::string lease;
  std::string lease_sig;
  pb::EntitlementLease parsed;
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
  /// This build's platform as the server names it (all, windows, macos, linux, android or ios)
  /// and its version code; an upgrade must name the same platform (or "all") and a larger code.
  std::string platform;
  int64_t version_code = 0;
  /// The line's code signing public key, standard base64 of 32 bytes, which every upgrade
  /// manifest must be signed with. Empty turns upgrade checks off.
  std::string code_sign_key;
  /// Lowest revocation epoch an upgrade manifest may carry. When positive, only hexlm-manifest-2
  /// manifests with min_epoch >= min_manifest_epoch are accepted, and legacy hexlm-manifest-1
  /// manifests (which carry no epoch) are rejected.
  int64_t min_manifest_epoch = 0;
  /// The ProviderID of each enterprise single sign-on the line offers, mapped to the
  /// authorization endpoint of its identity provider as the organization configured it.
  std::map<std::string, std::string> sso;
  /// The expected server certificates, each the SHA-256 hash of a certificate's
  /// SubjectPublicKeyInfo in standard base64, with or without "sha256/". A connection passes
  /// when any certificate of the server's chain matches any pin. In "strict" mode (default when
  /// cert_pins is non-empty), a mismatch aborts the request before sending protocol bytes
  /// (ErrorCode::kPinMismatch). In "report" mode, the leaf's pin is reported on the next sign-in.
  std::vector<std::string> cert_pins;
  /// "strict" (default when cert_pins is non-empty) or "report".
  std::string pin_mode;
  /// Allow plain http:// server_url on non-loopback hosts (default false).
  bool allow_insecure_http = false;
  /// Allow legacy unauthenticated rejections to trigger destructive actions (default false).
  bool allow_unauthenticated_rejects = false;
  /// Use a purely process-local session area without creating Windows named IPC objects.
  bool isolate_session = false;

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

/// What any sign-in may add to its identity.
struct SignInOptions {
  /// Consent to take the oldest device's slot when the device quota is full; ask first, after a
  /// sign-in failed with 30.
  bool rebind_confirm = false;
  std::string rebind_code;   ///< A rebind card, which also confirms the switch.
  std::string device_label;  ///< Empty names the device by system and app_version.
  /// Whose invitation a new identity came through; read only when the sign-in creates one.
  std::string invite_code;
};

/// The answer to the picture check: its ID and what the user read in the picture.
struct HumanAnswer {
  std::string id;
  std::string text;
};

/// A code is on its way.
struct CodeSent {
  int64_t retry_after_ms = 0;  ///< The earliest time another code may be asked for, Unix ms.
  std::string agreement_url;
};

/// What the host shows while a third-party sign-in waits for the user.
struct OAuthPrompt {
  std::string provider_id;
  std::string url;  ///< The provider's authorization page.
  /// Enterprise single sign-on opens in the system browser; the personal providers show their
  /// QR code in an embedded page.
  bool browser = false;
  std::string agreement_url;
};

/// The host's part in a third-party sign-in. Both run on the calling thread.
struct OAuthHandlers {
  std::function<void(const OAuthPrompt&)> show;  ///< Displays the page once a ticket exists.
  /// Asks whether to take the oldest device's slot when the quota turns out full after
  /// authorizing; null declines.
  std::function<bool()> confirm_rebind;
};

/// One thing the host reports.
struct Event {
  std::string type;
  std::string feat_code;
  int64_t at_ms = 0;  ///< When it happened, Unix ms; 0 means now.
  std::map<std::string, std::string> extra;
};

/// An upgrade whose signed manifest passed every check.
struct VerifiedRelease {
  codesign::Manifest manifest;
  /// Only trustworthy when the offer came with a session or a bootstrap; the offer of a revoked
  /// version carries none.
  std::string title;
  std::string notes;
};

/// Personal third-party providers.
inline constexpr const char* kProviderWechat = "wechat";
inline constexpr const char* kProviderQq = "qq";
inline constexpr const char* kProviderDouyin = "douyin";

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
  /// The hardware key this client signs with, or null.
  const std::shared_ptr<Dog>& dog() const { return cfg_.dog; }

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
  /// The latest verified server-signed EntitlementLease from bootstrap or Attest, if any.
  std::optional<AttestResult> Lease() const;
  /// Requests a fresh server-signed EntitlementLease bound to host_nonce, verifies its Ed25519
  /// signature and fields (software_id, version_id, host_nonce, expiry), and caches it.
  Error Attest(const std::string& host_nonce, AttestResult& out, int64_t timeout_ms);
  /// Verifies a raw EntitlementLease and signature against this client's version key, line,
  /// version, expiry, and optional expected_nonce.
  Error VerifyLease(std::string_view lease_bytes, std::string_view lease_sig,
                    const std::optional<std::string>& expected_nonce,
                    pb::EntitlementLease& out) const;
  /// Stops this instance. The last instance to close ends the session on the server, which
  /// frees an organization seat at once; the chain stays for the next Resume. Idempotent. It
  /// may be called from a callback, but the client must then be destroyed outside callbacks.
  Error Close();
  /// Ends the session for every instance and forgets the chain on this machine.
  Error SignOut(int64_t timeout_ms);
  /// The three offline grace rules applied to the stored chain. Only hardware key identities
  /// are granted a window.
  Error Offline(Grace& out, int64_t timeout_ms);

  /// Signs in with a user name, an email address or a phone number, and a password.
  Error SignInAccount(const std::string& user_name, const std::string& password,
                      const SignInOptions& opts, int64_t timeout_ms);
  /// Signs in with a card; a valid card the server has never seen opens a new identity.
  Error SignInCard(const std::string& card, const SignInOptions& opts, int64_t timeout_ms);
  /// Signs in with the hardware key behind Config::dog.
  Error SignInDog(const SignInOptions& opts, int64_t timeout_ms);
  /// Asks for a code to open an account under user_name. The first call usually ends in
  /// kHumanCheck; answer the check and call again.
  Error RequestSignUpCode(const std::string& user_name, const HumanAnswer& answer, CodeSent& out,
                          int64_t timeout_ms);
  /// Asks for a code to set a new password on the account under user_name.
  Error RequestRecoverCode(const std::string& user_name, const HumanAnswer& answer,
                           CodeSent& out, int64_t timeout_ms);
  /// Opens the account with the code that was sent and signs it in.
  Error SignUp(const std::string& user_name, const std::string& code,
               const std::string& password, const SignInOptions& opts, int64_t timeout_ms);
  /// Sets a new password with the code that was sent and signs in; the identity's other
  /// sessions end.
  Error Recover(const std::string& user_name, const std::string& code,
                const std::string& password, const SignInOptions& opts, int64_t timeout_ms);
  /// Signs in through wechat, qq, douyin, or an enterprise single sign-on listed in Config::sso:
  /// shows the page through the handlers, then polls at the server's pace until the user
  /// authorized, the ticket expired (28), the provider refused (33), the identity provider was
  /// unreachable (31), or the timeout passed.
  Error SignInOAuth(const std::string& provider_id, const OAuthHandlers& handlers,
                    const SignInOptions& opts, int64_t timeout_ms);
  /// Adds a third-party key to the signed-in identity, polling like SignInOAuth.
  Error BindOAuth(const std::string& provider_id, const OAuthHandlers& handlers,
                  int64_t timeout_ms);
  /// Sends one action. A write action carries op_id across all its retries; an empty op_id
  /// draws a fresh one, and a host that keeps its own across restarts gets the first outcome
  /// again instead of a second run.
  Error Act(pb::DailyPlain plain, bool write, const std::string& op_id, pb::DailyResult& out,
            int64_t timeout_ms);
  /// Takes the messages the server holds now, handing each to on_message.
  void CheckMessages(int64_t timeout_ms);
  /// Queues an event and returns without waiting on the network. Once 100 events are queued and
  /// a session is up, a batch of 100 goes out in the background, one send at a time; a failed
  /// send keeps its events and further batches wait for the next heartbeat. Whatever is left
  /// goes out on each heartbeat and at Close. The queue keeps the 1000 newest events in memory.
  /// kEventInvalid for an event the server would refuse: an empty type, a type or feature code
  /// over 64 characters, more than 20 extra fields, or an extra field over 256.
  Error Track(Event event);
  /// Sends every queued event now; a batch that fails goes back to the front of the queue. A
  /// batch the background send already took is not waited for.
  Error Flush(int64_t timeout_ms);
  /// Hosts data under key, replacing what the key held.
  Error Upload(const std::string& key, std::string_view data, int64_t timeout_ms);
  /// Hands the hosted file under key to sink; written counts the bytes.
  Error Download(const std::string& key, const BodySink& sink, int64_t& written,
                 int64_t timeout_ms);
  /// Checks an offer before the host shows it: the manifest signature against the build's code
  /// signing key, then this line, this platform, a newer version code, and one this build may
  /// install over. kReleaseRejected names the failed check; kInvalidArgument when no code
  /// signing key is configured.
  Error VerifyRelease(const pb::ReleaseOffer& offer, VerifiedRelease& out) const;
  /// Fetches the package to path, writing beside it while hashing and renaming into place only
  /// when size and digest match; a mismatch leaves nothing.
  Error DownloadRelease(const VerifiedRelease& release, const std::filesystem::path& path,
                        int64_t timeout_ms);

 private:
  Client() = default;

  bool IsClosed() const;
  int64_t Now() const;  // Local clock moved by the server offset, Unix ms.
  Error Post(const Ctx& ctx, const std::string& frame, std::string& body);
  void ProbePins(const Ctx& ctx);
  Error DoCtx(const Ctx& ctx, pb::DailyPlain plain, pb::DailyResult& out);
  Error Next(const Ctx& ctx, std::shared_ptr<const frames::Session>& session, uint64_t& gen,
             uint64_t& seq);
  Error AdoptLocked(SharedState st);
  Error VerifyAdoptedSession(const Ctx& ctx, const frames::Session& session, uint64_t gen);
  void AbsorbGraceGrant(std::string_view grant_bytes, std::string_view grant_sig);
  void RefreshFromSharedBeatLocked(SharedState st, int64_t now_ms);
  bool SessionExpired() const;
  bool RemainingTtlMs(int64_t& out_ms) const;
  void ExpireIfOverdue(uint64_t gen);
  void RecordSharedBeat(const Ctx& ctx, uint64_t gen, int64_t now_ms);
  std::shared_ptr<const frames::Session> CurrentSession() const;
  void DropSession();
  Error IdentityKind(pb::IdentityPlain& plain, std::string& kind);
  Error FirstAuthLocked(const Ctx& ctx, SharedState st, const pb::IdentityPlain& identity);
  Error ReissueLocked(const Ctx& ctx, SharedState st, ChainRecord record);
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
  int64_t RetryWaitMs(const std::optional<pb::RejectPayload>& reject, int64_t srv_time_ms);
  bool SleepRetryAfter(const Ctx& ctx, const std::optional<pb::RejectPayload>& reject,
                       int64_t srv_time_ms, int attempt);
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
  void JoinBeater();
  void StopBeating();
  void BeatLoop();
  void Beat(const Ctx& parent);
  Error RequestCode(pb::AcctIntent intent, const std::string& user_name,
                    const HumanAnswer& answer, CodeSent& out, int64_t timeout_ms);
  Error PollOAuth(const Ctx& ctx, const std::string& provider_id, const OAuthHandlers& handlers,
                  const std::function<Error()>& attempt,
                  const std::function<void(const std::string&)>& use_ticket,
                  const std::function<bool()>& rebind);
  Error OAuthPromptFor(const std::string& provider_id, const pb::RejectPayload& reject,
                       OAuthPrompt& out) const;
  /// Sends the queue in batches of 100; full_only leaves a last batch shorter than that queued.
  Error FlushCtx(const Ctx& ctx, bool full_only);
  Error SendFullBatches();
  Error Presign(const Ctx& ctx, const std::string& key, bool upload, uint64_t size,
                std::string& url);
  Error Transfer(const Ctx& ctx, std::string_view method, const std::string& url,
                 std::string_view body, const BodySink& sink, HttpResponse& out);

  Config cfg_;
  frames::Version version_;
  crypto::VersionKey version_key_;
  std::shared_ptr<Transport> transport_;
  std::shared_ptr<PinnedTransport> pins_;  // transport_ itself with cert_pins; else null.
  std::shared_ptr<Store> store_;
  SharedArea area_;
  std::string device_id_;
  int64_t jitter_ms_ = 0;
  Canceller stop_;                     // Ends the heartbeat loop.
  std::mutex join_mu_;                 // Serializes joining beater_.
  std::thread beater_;

  mutable std::mutex mu_;
  // Everything below is this process's view, guarded by mu_.
  bool closed_ = false;
  bool closing_ = false;     // Close has begun; no heartbeat loop starts any more.
  bool close_done_ = false;  // Close has finished teardown; concurrent callers wait on closed_cv_.
  std::condition_variable closed_cv_;
  std::thread::id beater_id_;
  uint64_t gen_ = 0;  // Generation of the shared session the view was built from.
  std::shared_ptr<const frames::Session> session_;
  uint64_t heartbeat_ms_ = 0;
  uint64_t session_ttl_ms_ = 0;
  std::chrono::steady_clock::time_point last_verified_mono_{};  // Monotonic last verified contact.
  int64_t seen_beat_ms_ = 0;          // Last shared-area beat timestamp already accounted for.
  int64_t verified_offset_ms_ = 0;    // Server minus local ms from the last verified response.
  int64_t verified_srv_time_ms_ = 0;  // Exact server Unix ms from the last verified response.
  int64_t verified_local_ms_ = 0;     // Local Unix ms captured alongside verified_srv_time_ms_.
  int64_t skew_hint_ms_ = 0;          // Transient unauthenticated offset hint; never persisted.
  bool has_skew_hint_ = false;
  std::string ack_;  // Message to acknowledge on the next request.
  std::set<std::string> shown_;
  std::optional<pb::RightsSnapshot> rights_;
  std::optional<pb::ReleaseOffer> release_;
  std::optional<AttestResult> lease_;
  std::string pending_grace_grant_;
  std::string pending_grace_grant_sig_;
  bool grace_grant_due_ = false;
  uint64_t reported_ = 0;  // Generation whose end the host has heard about.
  std::optional<SessionEnd> ending_;
  bool jittered_ = false;
  bool beating_ = false;
  bool tele_due_ = false;          // A full telemetry batch is queued; wakes the heartbeat loop.
  std::condition_variable wake_;  // Signals tele_due_ and the stop of the heartbeat loop.
  bool anchor_due_ = false;  // A verified server time awaits being written to the chain.
  std::chrono::steady_clock::time_point saved_at_{};
  std::deque<pb::TelemetryEvent> events_;  // Telemetry waiting for the next batch.
};

}

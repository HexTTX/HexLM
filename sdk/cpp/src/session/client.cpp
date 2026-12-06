#include "session/client.h"

#include <algorithm>
#include <chrono>
#include <limits>
#include <utility>

#include "crypto/keys.h"
#include "crypto/primitives.h"
#include "session/clock.h"
#include "session/device.h"
#include "wire/frame.h"

namespace hexlm {

namespace {

// Network pacing from the SDK rules: per-request and connect timeouts, and the backoff of
// retries after network errors. Same values as the Go SDK.
constexpr int64_t kConnectTimeoutMs = 10'000;
constexpr int64_t kRequestTimeoutMs = 30'000;
constexpr int64_t kBackoffBaseMs = 1'000;
constexpr int64_t kBackoffCapMs = 60'000;
constexpr int64_t kDefaultJitterMs = 3'000;
constexpr int64_t kReissueReplayMs = 60'000;
constexpr uint64_t kSeqHeadroom = 1024;
constexpr int kMaxNetworkTries = 5;
constexpr int kMaxFetches = 20;
constexpr int64_t kAnchorSaveMs = 60'000;
constexpr int64_t kCloseTimeoutMs = 5'000;

// Identity kinds a chain remembers, so the SDK knows whether it may sign in again alone.
constexpr const char* kKindAccount = "account";
constexpr const char* kKindOneCard = "one_card";
constexpr const char* kKindHardKey = "hard_key";
constexpr const char* kKindOAuth = "oauth";

using SteadyClock = std::chrono::steady_clock;

// Uniform enough below n for spreading load; it needs no secrecy.
int64_t RandomBelow(int64_t n) {
  if (n <= 1) return 0;
  uint64_t r = 0;
  crypto::RandomBytes(&r, sizeof r);
  return static_cast<int64_t>(r % static_cast<uint64_t>(n));
}

// Waits before network retry number try: random up to a ceiling that starts at a second and
// doubles to a minute.
bool Backoff(const Ctx& ctx, int attempt) {
  int64_t ceiling = kBackoffCapMs;
  if (attempt < 7) ceiling = std::min(kBackoffBaseMs << (attempt - 1), kBackoffCapMs);
  return Sleep(ctx, RandomBelow(ceiling) + 1);
}

// Codes that end the session for good: a revoked version, a closed gate, a newer sign-in, a
// freeze, and a drop by risk control.
bool SessionEnding(pb::Status s) {
  switch (s) {
    case pb::Status::kVersionRevoked:
    case pb::Status::kTenantGateClosed:
    case pb::Status::kSessionKicked:
    case pb::Status::kManualHoldFrozen:
    case pb::Status::kRiskDropped:
      return true;
    default:
      return false;
  }
}

// A code in the session range this build does not name; the contract says to rebuild once.
bool UnknownAuthCode(pb::Status s) {
  return !pb::IsKnown(s) && wire::CategoryOf(s) == wire::Category::kAuthSession;
}

Error Cancelled() { return Error::Of(ErrorCode::kCancelled); }

bool DecodeHex(std::string_view hex, std::string& out) {
  if (hex.size() % 2 != 0) return false;
  out.clear();
  out.reserve(hex.size() / 2);
  auto nibble = [](char c) -> int {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
  };
  for (size_t i = 0; i < hex.size(); i += 2) {
    const int hi = nibble(hex[i]);
    const int lo = nibble(hex[i + 1]);
    if (hi < 0 || lo < 0) return false;
    out.push_back(static_cast<char>((hi << 4) | lo));
  }
  return true;
}

// Proves the configured hardware key is attached by verifying a fresh random challenge signature.
bool VerifyDogPresent(const std::shared_ptr<Dog>& dog) {
  if (!dog || dog->KeyVer() != "ed25519") return false;
  std::string pub;
  if (!DecodeHex(dog->PublicKey(), pub) || pub.size() != crypto::kEd25519PublicKeySize) {
    return false;
  }
  std::string challenge(32, '\0');
  if (!crypto::RandomBytes(challenge.data(), challenge.size())) return false;
  std::string signature;
  if (!dog->Sign(challenge, signature) || signature.size() != crypto::kEd25519SignatureSize) {
    return false;
  }
  return crypto::Ed25519Verify(pub, challenge, signature);
}

int64_t CapDurationMs(uint64_t ms) {
  // Keep millisecond durations safely within steady_clock's nanosecond int64_t range (~292 years).
  constexpr uint64_t kMaxMs = 100ULL * 365 * 24 * 3600 * 1000;
  return static_cast<int64_t>(std::min(ms, kMaxMs));
}

}

Error Client::Create(Config cfg, std::unique_ptr<Client>& out) {
  if (cfg.server_url.empty()) return Error::Of(ErrorCode::kInvalidArgument, "server_url is required");
  if (cfg.software_id.empty() || cfg.version_id.empty()) {
    return Error::Of(ErrorCode::kInvalidArgument, "software_id and version_id are required");
  }
  crypto::VersionKey key;
  if (!crypto::ParsePublicKey(cfg.version_key, key)) {
    return Error::Of(ErrorCode::kInvalidArgument, "version_key is not a version public key string");
  }
  while (!cfg.server_url.empty() && cfg.server_url.back() == '/') cfg.server_url.pop_back();
  std::set<std::string> pins;
  for (const std::string& text : cfg.cert_pins) {
    std::string hash;
    if (!ParsePin(text, hash)) {
      return Error::Of(ErrorCode::kInvalidArgument,
                       "cert_pins entry \"" + text + "\" is not standard base64 of a SHA-256 hash");
    }
    pins.insert(std::move(hash));
  }

  // The client stays closed until it has counted itself in, so a failure below never makes the
  // destructor's Close count out an instance that was never counted.
  std::unique_ptr<Client> c(new Client());
  c->closed_ = true;
  c->close_done_ = true;
  std::filesystem::path dir = cfg.store_dir;
  if (dir.empty()) {
    if (Error err = DefaultDir(cfg.software_id, dir); !err.ok()) return err;
  }
  c->store_ = cfg.store ? cfg.store : std::shared_ptr<Store>(NewFileStore(dir, cfg.software_id));
  c->device_id_ = cfg.device_id;
  if (c->device_id_.empty()) {
    if (Error err = DeviceId(cfg.software_id, dir, c->device_id_); !err.ok()) return err;
  }
  if (Error err = c->area_.Open(cfg.software_id); !err.ok()) return err;
  c->transport_ = cfg.transport;
  if (!c->transport_) {
    c->transport_ = NewWinHttpTransport(kConnectTimeoutMs, !pins.empty());
    if (!c->transport_) return Error::Of(ErrorCode::kSystem, "WinHTTP cannot be opened");
  }
  if (!pins.empty()) {
    c->pins_ = std::make_shared<PinnedTransport>(c->transport_, cfg.server_url, std::move(pins));
    c->transport_ = c->pins_;
  }
  c->jitter_ms_ = cfg.start_jitter_ms == 0 ? kDefaultJitterMs : std::max<int64_t>(cfg.start_jitter_ms, 0);
  c->version_ = frames::Version{frames::WireId(cfg.software_id), frames::WireId(cfg.version_id),
                                cfg.version_key};
  c->cfg_ = std::move(cfg);
  {
    AreaLock lock;
    if (Error err = c->area_.Lock(Ctx::WithTimeout(kRequestTimeoutMs), lock); !err.ok()) {
      return err;
    }
    SharedState st = c->area_.state();
    st.SetInstances(st.Instances() + 1);
  }
  c->closed_ = false;
  c->close_done_ = false;
  out = std::move(c);
  return Error{};
}

Client::~Client() { Close(); }

bool Client::IsClosed() const {
  std::lock_guard<std::mutex> lock(mu_);
  return closed_;
}

int64_t Client::Now() const {
  std::lock_guard<std::mutex> lock(mu_);
  const int64_t off = has_skew_hint_ ? skew_hint_ms_ : verified_offset_ms_;
  return LocalMs() + off;
}

Error Client::Resume(int64_t timeout_ms) {
  if (IsClosed()) return Error::Of(ErrorCode::kClosed);
  const Ctx ctx = Ctx::WithTimeout(timeout_ms);
  Error err;
  {
    AreaLock lock;
    if (err = area_.Lock(ctx, lock); !err.ok()) return err;
    SharedState st = area_.state();
    if (st.Active()) {
      err = AdoptLocked(st);
    } else {
      std::optional<ChainRecord> record;
      err = LoadChain(*store_, record);
      if (err.ok() && !record) err = Error::Of(ErrorCode::kSignInRequired);
      if (err.ok()) err = StartJitter(ctx);
      if (err.ok()) err = ReissueLocked(ctx, st, *record);
    }
  }
  if (err.ok()) StartBeating();
  return err;
}

Error Client::SignIn(const pb::IdentityPlain& identity, int64_t timeout_ms) {
  if (IsClosed()) return Error::Of(ErrorCode::kClosed);
  const Ctx ctx = Ctx::WithTimeout(timeout_ms);
  Error err;
  {
    AreaLock lock;
    if (err = area_.Lock(ctx, lock); !err.ok()) return err;
    err = FirstAuthLocked(ctx, area_.state(), identity);
  }
  if (err.ok()) StartBeating();
  return err;
}

Error Client::Do(pb::DailyPlain plain, pb::DailyResult& out, int64_t timeout_ms) {
  return DoCtx(Ctx::WithTimeout(timeout_ms), std::move(plain), out);
}

Error Client::DoCtx(const Ctx& ctx, pb::DailyPlain plain, pb::DailyResult& out) {
  bool skewed = false, replayed = false, rebuilt = false, waited = false;
  for (int attempt = 0;;) {
    std::shared_ptr<const frames::Session> session;
    uint64_t gen = 0, seq = 0;
    if (Error err = Next(ctx, session, gen, seq); !err.ok()) return err;
    const std::string ack = PendingAck();
    plain.ack_msg_id = ack;
    std::string raw = pb::Serialize(plain);
    frames::Request req;
    Error err = session->Daily(Now(), seq, raw, req);
    crypto::Wipe(raw);
    if (!err.ok()) return err;
    std::string body;
    if (err = Post(ctx, req.frame, body); !err.ok()) {
      if (SessionExpired()) {
        ExpireIfOverdue(gen);
        return Error::Refused(pb::Status::kSessionExpired, std::nullopt);
      }
      if (err.code == ErrorCode::kNetwork && attempt < kMaxNetworkTries) {
        attempt++;
        if (!Backoff(ctx, attempt)) return Cancelled();
        continue;
      }
      return err;
    }
    frames::Result result;
    pb::DailyResult result_body;
    if (err = session->ReadAct(req, body, result, result_body); !err.ok()) return err;
    const pb::Status status = result.status;
    if (status == pb::Status::kSuccess) {
      Observe(result.srv_time_ms);
      SettleAck(ack);
      Absorb(result_body);
      out = std::move(result_body);
      return Error{};
    }
    if (status == pb::Status::kClockSkew && !skewed) {
      skewed = true;
      Calibrate(result.srv_time_ms);
      continue;
    }
    if (status == pb::Status::kReplayed && !replayed) {
      replayed = true;
      continue;
    }
    if (SessionEnding(status)) {
      EndSession(gen, status, result.reject, false);
    } else if ((status == pb::Status::kSessionExpired || UnknownAuthCode(status)) && !rebuilt) {
      rebuilt = true;
      if (err = Rebuild(ctx, gen); !err.ok()) return err;
      continue;
    } else if ((status == pb::Status::kRateLimited ||
                status == pb::Status::kTemporarilyUnavailable) &&
               !waited) {
      const int64_t wait = RetryWaitMs(result.reject, result.srv_time_ms);
      if (wait > 0 && wait <= 10'000) {
        waited = true;
        if (!Sleep(ctx, wait)) return Cancelled();
        continue;
      }
    }
    if (result.srv_time_ms > 0) Calibrate(result.srv_time_ms);
    return Error::Refused(status, result.reject);
  }
}

std::optional<pb::RightsSnapshot> Client::Rights() const {
  std::lock_guard<std::mutex> lock(mu_);
  return rights_;
}

std::optional<pb::ReleaseOffer> Client::Release() const {
  std::lock_guard<std::mutex> lock(mu_);
  return release_;
}

Error Client::Close() {
  bool beating = false;
  {
    std::unique_lock<std::mutex> lock(mu_);
    const bool on_beater = beating_ && beater_id_ == std::this_thread::get_id();
    if (close_done_) {
      lock.unlock();
      if (!on_beater) JoinBeater();
      return Error{};
    }
    if (closing_) {
      if (on_beater) {
        // Another thread is closing and waiting to join this heartbeat thread; return so the
        // callback and BeatLoop can unwind without deadlocking.
        return Error{};
      }
      closed_cv_.wait(lock, [this] { return close_done_; });
      lock.unlock();
      JoinBeater();
      return Error{};
    }
    closing_ = true;
    beating = beating_;
    wake_.notify_all();
  }
  struct SignalDone {
    Client* self;
    ~SignalDone() {
      {
        std::lock_guard<std::mutex> lock(self->mu_);
        self->closed_ = true;
        self->close_done_ = true;
      }
      self->closed_cv_.notify_all();
    }
  } signal_done{this};

  // The heartbeat loop stops first, so no background batch is in flight, or cancelled and put
  // back, while the telemetry this instance still holds goes out with the session up.
  if (beating) StopBeating();
  FlushCtx(Ctx::WithTimeout(kCloseTimeoutMs), false);
  {
    std::lock_guard<std::mutex> lock(mu_);
    closed_ = true;
  }
  const Ctx ctx = Ctx::WithTimeout(kCloseTimeoutMs);
  std::shared_ptr<const frames::Session> session;
  uint64_t seq = 0;
  {
    AreaLock lock;
    if (Error err = area_.Lock(ctx, lock); !err.ok()) {
      DropSession();
      return err;
    }
    SharedState st = area_.state();
    uint32_t remaining = st.Instances();
    if (remaining > 0) remaining--;
    st.SetInstances(remaining);
    SaveAnchorsLocked(true);
    if (remaining == 0 && st.Active()) {
      if (AdoptLocked(st).ok()) {
        session = CurrentSession();
        seq = st.NextSeq();
      }
      st.EndSession();
    }
  }
  if (session) SendEnd(ctx, *session, seq);
  DropSession();
  return Error{};
}

Error Client::SignOut(int64_t timeout_ms) {
  const Ctx ctx = Ctx::WithTimeout(timeout_ms);
  std::shared_ptr<const frames::Session> session;
  uint64_t seq = 0;
  Error err;
  {
    AreaLock lock;
    if (err = area_.Lock(ctx, lock); !err.ok()) return err;
    SharedState st = area_.state();
    if (st.Active() && AdoptLocked(st).ok()) {
      session = CurrentSession();
      seq = st.NextSeq();
    }
    st.EndSession();
    err = store_->Delete();
  }
  if (session) SendEnd(ctx, *session, seq);
  DropSession();
  return err;
}

Error Client::Offline(Grace& out, int64_t timeout_ms) {
  out = Grace{};
  if (IsClosed()) return Error::Of(ErrorCode::kClosed);
  AreaLock lock;
  if (Error err = area_.Lock(Ctx::WithTimeout(timeout_ms), lock); !err.ok()) return err;
  // The anchor on disk may trail the last contact by up to a minute, which only shortens the
  // window; writing it here would also stamp the local reading this check compares.
  std::optional<ChainRecord> record;
  if (Error err = LoadChain(*store_, record); !err.ok() || !record) {
    return err;
  }
  struct KeyWiper {
    std::string& key;
    ~KeyWiper() { crypto::Wipe(key); }
  } wipe_key{record->key};

  if (record->kind != kKindHardKey) return Error{};
  if (record->rolled_back) {
    out.rolled_back = true;
    return Error{};
  }
  if (record->grace_ms == 0) return Error{};
  if (!VerifyDogPresent(cfg_.dog)) return Error{};

  constexpr int64_t kMaxI64 = std::numeric_limits<int64_t>::max();
  constexpr int64_t kMinI64 = std::numeric_limits<int64_t>::min();
  if (record->anchor_ms < 0 ||
      record->grace_ms > static_cast<uint64_t>(kMaxI64 - record->anchor_ms)) {
    return Error{};
  }
  const int64_t now = LocalMs();
  if ((record->offset_ms > 0 && now > kMaxI64 - record->offset_ms) ||
      (record->offset_ms < 0 && now < kMinI64 - record->offset_ms)) {
    return Error{};
  }
  const int64_t corrected = now + record->offset_ms;
  const int64_t end = record->anchor_ms + static_cast<int64_t>(record->grace_ms);
  if ((record->offset_ms < 0 && end > kMaxI64 + record->offset_ms) ||
      (record->offset_ms > 0 && end < kMinI64 + record->offset_ms)) {
    return Error{};
  }
  const int64_t until_ms = end - record->offset_ms;
  if (corrected < record->anchor_ms || now < record->local_ms) {
    // Persist sticky revocation so turning the wall clock forward again cannot restore access.
    record->rolled_back = true;
    record->grace_ms = 0;
    SaveChain(*store_, *record);
    out.rolled_back = true;
    return Error{};
  }
  record->local_ms = now;
  if (Error err = SaveChain(*store_, *record); !err.ok()) {
    out = Grace{};
    return err;
  }
  out.until_ms = until_ms;
  out.allowed = corrected < end;
  return Error{};
}

Error Client::Next(const Ctx& ctx, std::shared_ptr<const frames::Session>& session,
                   uint64_t& gen, uint64_t& seq) {
  for (int round = 0; round < 2; round++) {
    if (IsClosed()) return Error::Of(ErrorCode::kClosed);
    Error err;
    bool expired = false;
    {
      AreaLock lock;
      if (err = area_.Lock(ctx, lock); !err.ok()) return err;
      SharedState st = area_.state();
      if (!st.Active()) {
        lock.Unlock();
        DropSession();
        return Error::Of(ErrorCode::kNotSignedIn);
      }
      if (err = AdoptLocked(st); !err.ok()) return err;
      RefreshFromSharedBeatLocked(st, LocalMs());
      gen = st.Generation();
      if (SessionExpired()) {
        EndSessionLocked(st, gen, pb::Status::kSessionExpired, std::nullopt, false);
        expired = true;
      } else {
        seq = st.NextSeq();
        session = CurrentSession();
        if (seq < crypto::kSeqLimit - kSeqHeadroom) return Error{};
        err = RebuildLocked(ctx, st, gen);
      }
    }
    Report();
    if (expired) return Error::Refused(pb::Status::kSessionExpired, std::nullopt);
    if (!err.ok()) return err;
  }
  return Error::Of(ErrorCode::kSystem, "no sequence numbers left after a rebuild");
}

Error Client::AdoptLocked(SharedState st) {
  if (!st.Active()) return Error::Of(ErrorCode::kNotSignedIn);
  bool rights_missing = false;
  {
    std::lock_guard<std::mutex> lock(mu_);
    if (session_ && gen_ == st.Generation()) return Error{};
    rights_missing = !rights_;
  }
  SharedState::Session shared = st.ReadSession();
  auto session = std::make_shared<frames::Session>();
  Error err = frames::Session::Create(shared.id, shared.session_key, shared.sign_key, *session);
  crypto::Wipe(shared.session_key);
  crypto::Wipe(shared.sign_key);
  if (!err.ok()) return err;
  std::optional<pb::RightsSnapshot> stored_rights;
  if (rights_missing) {
    std::optional<ChainRecord> record;
    if (LoadChain(*store_, record).ok() && record) {
      if (!record->rights.empty()) {
        pb::RightsSnapshot rights;
        if (pb::Parse(rights, record->rights)) stored_rights = std::move(rights);
      }
      crypto::Wipe(record->key);
    }
  }
  const uint64_t heartbeat_ms =
      shared.heartbeat_ms ? shared.heartbeat_ms : frames::kDefaultHeartbeatMs;
  const uint64_t session_ttl_ms = shared.ttl_ms ? shared.ttl_ms : frames::kDefaultSessionTtlMs;
  const auto mono_now = SteadyClock::now();
  const int64_t now_ms = LocalMs();
  const int64_t last_beat = st.LastBeatMs();
  auto verified_mono = mono_now;
  int64_t seen_beat = 0;
  if (last_beat > 0 && now_ms >= last_beat) {
    seen_beat = last_beat;
    const uint64_t age_ms = static_cast<uint64_t>(now_ms - last_beat);
    if (age_ms >= session_ttl_ms) {
      verified_mono = mono_now - std::chrono::milliseconds(CapDurationMs(session_ttl_ms));
    } else {
      verified_mono = mono_now - std::chrono::milliseconds(CapDurationMs(age_ms));
    }
  }
  std::lock_guard<std::mutex> lock(mu_);
  if (stored_rights && !rights_) rights_ = std::move(stored_rights);
  session_ = std::move(session);
  gen_ = st.Generation();
  heartbeat_ms_ = heartbeat_ms;
  session_ttl_ms_ = session_ttl_ms;
  seen_beat_ms_ = seen_beat;
  last_verified_mono_ = verified_mono;
  return Error{};
}

// Accounts for a verified heartbeat completed by a sibling instance sharing this session, without
// trusting wall clocks that stood still or jumped backward.
void Client::RefreshFromSharedBeatLocked(SharedState st, int64_t now_ms) {
  const int64_t last = st.LastBeatMs();
  if (last <= 0 || now_ms < last) return;
  std::lock_guard<std::mutex> lock(mu_);
  if (last == seen_beat_ms_ || session_ttl_ms_ == 0) return;
  const uint64_t age_ms = static_cast<uint64_t>(now_ms - last);
  if (age_ms >= session_ttl_ms_) return;
  seen_beat_ms_ = last;
  last_verified_mono_ = SteadyClock::now() - std::chrono::milliseconds(CapDurationMs(age_ms));
}

bool Client::SessionExpired() const {
  std::lock_guard<std::mutex> lock(mu_);
  if (session_ttl_ms_ == 0 || last_verified_mono_ == SteadyClock::time_point{}) return false;
  const auto elapsed =
      std::chrono::duration_cast<std::chrono::milliseconds>(SteadyClock::now() - last_verified_mono_)
          .count();
  return elapsed >= 0 && static_cast<uint64_t>(elapsed) >= session_ttl_ms_;
}

bool Client::RemainingTtlMs(int64_t& out_ms) const {
  std::lock_guard<std::mutex> lock(mu_);
  if (!session_ || session_ttl_ms_ == 0 || last_verified_mono_ == SteadyClock::time_point{}) {
    return false;
  }
  const auto elapsed =
      std::chrono::duration_cast<std::chrono::milliseconds>(SteadyClock::now() - last_verified_mono_)
          .count();
  const int64_t capped_ttl = CapDurationMs(session_ttl_ms_);
  if (elapsed <= 0) {
    out_ms = capped_ttl;
  } else if (elapsed >= capped_ttl) {
    out_ms = 0;
  } else {
    out_ms = capped_ttl - elapsed;
  }
  return true;
}

void Client::ExpireIfOverdue(uint64_t gen) {
  {
    std::lock_guard<std::mutex> lock(mu_);
    if (closing_ || closed_ || session_ttl_ms_ == 0 ||
        last_verified_mono_ == SteadyClock::time_point{}) {
      return;
    }
    const auto elapsed = std::chrono::duration_cast<std::chrono::milliseconds>(
                             SteadyClock::now() - last_verified_mono_)
                             .count();
    if (elapsed < 0 || static_cast<uint64_t>(elapsed) < session_ttl_ms_) return;
  }
  bool ended = false;
  {
    AreaLock lock;
    if (!area_.Lock(Ctx::WithTimeout(kRequestTimeoutMs), lock).ok()) return;
    SharedState st = area_.state();
    if (!st.Active() || st.Generation() != gen) return;
    RefreshFromSharedBeatLocked(st, LocalMs());
    if (!SessionExpired()) return;
    EndSessionLocked(st, gen, pb::Status::kSessionExpired, std::nullopt, false);
    ended = true;
  }
  if (ended) Report();
}

void Client::RecordSharedBeat(const Ctx& ctx, uint64_t gen, int64_t now_ms) {
  AreaLock lock;
  if (!area_.Lock(ctx, lock).ok()) return;
  SharedState st = area_.state();
  if (st.Active() && st.Generation() == gen) {
    st.SetLastBeatMs(now_ms);
    {
      std::lock_guard<std::mutex> view(mu_);
      seen_beat_ms_ = now_ms;
    }
    SaveAnchorsLocked(false);
  }
}

std::shared_ptr<const frames::Session> Client::CurrentSession() const {
  std::lock_guard<std::mutex> lock(mu_);
  return session_;
}

void Client::DropSession() {
  std::shared_ptr<const frames::Session> old;
  {
    std::lock_guard<std::mutex> lock(mu_);
    old = std::move(session_);
    session_.reset();
    last_verified_mono_ = SteadyClock::time_point{};
    seen_beat_ms_ = 0;
  }
  // The keys are wiped when the last request holding this session lets go of it.
}

Error Client::IdentityKind(pb::IdentityPlain& plain, std::string& kind) {
  if (plain.account) {
    if (plain.account->device_id.empty()) plain.account->device_id = device_id_;
    kind = kKindAccount;
  } else if (plain.one_card) {
    if (plain.one_card->device_id.empty()) plain.one_card->device_id = device_id_;
    kind = kKindOneCard;
  } else if (plain.oauth) {
    if (plain.oauth->device_id.empty()) plain.oauth->device_id = device_id_;
    kind = kKindOAuth;
  } else if (plain.hard_key) {
    if (!cfg_.dog) {
      return Error::Of(ErrorCode::kInvalidArgument, "a hardware key identity needs Config::dog");
    }
    if (plain.hard_key->dog_id.empty()) plain.hard_key->dog_id = cfg_.dog->PublicKey();
    if (plain.hard_key->dog_key_ver.empty()) plain.hard_key->dog_key_ver = cfg_.dog->KeyVer();
    kind = kKindHardKey;
  } else {
    return Error::Of(ErrorCode::kInvalidArgument, "identity has no mode");
  }
  // The console names the device by system and build unless the host named it.
  if (plain.device_label.empty()) {
    plain.device_label = "Windows";
    if (!cfg_.app_version.empty()) plain.device_label += " \xC2\xB7 " + cfg_.app_version;
  }
  return Error{};
}

Error Client::FirstAuthLocked(const Ctx& ctx, SharedState st, const pb::IdentityPlain& identity) {
  pb::IdentityPlain plain = identity;
  std::string kind;
  if (Error err = IdentityKind(plain, kind); !err.ok()) return err;
  frames::DogSigner sign;
  if (kind == kKindHardKey) {
    sign = [dog = cfg_.dog](const std::string& message, std::string& signature) {
      return dog->Sign(message, signature);
    };
  }
  bool skewed = false;
  int admit_tries = 0;
  if (pins_) ProbePins(ctx);
  for (int attempt = 1;; attempt++) {
    if (pins_) plain.observed_pin = pins_->ObservedPin();
    // Each retry is a new frame: resending the same one would be taken as a replay.
    frames::FirstAuth auth;
    if (Error err = frames::FirstAuth::Create(version_, plain, Now(), sign, auth); !err.ok()) {
      return err;
    }
    std::string body;
    if (Error err = Post(ctx, auth.request().frame, body); !err.ok()) {
      if (err.code == ErrorCode::kNetwork && attempt < kMaxNetworkTries) {
        if (!Backoff(ctx, attempt)) return Cancelled();
        continue;
      }
      return err;
    }
    frames::Result result;
    frames::Bootstrap boot;
    if (Error err = auth.Read(body, result, boot); !err.ok()) return err;
    if (result.status == pb::Status::kClockSkew && !skewed) {
      skewed = true;
      Calibrate(result.srv_time_ms);
      continue;
    }
    if (result.status == pb::Status::kBootstrapAdmitFull && admit_tries < kMaxNetworkTries) {
      admit_tries++;
      if (!SleepRetryAfter(ctx, result.reject, result.srv_time_ms, admit_tries)) return Cancelled();
      continue;
    }
    if (result.status != pb::Status::kSuccess) {
      if (result.srv_time_ms > 0) Calibrate(result.srv_time_ms);
      return Error::Refused(result.status, result.reject);
    }
    return PublishLocked(st, result.srv_time_ms, boot, kind);
  }
}

Error Client::ReissueLocked(const Ctx& ctx, SharedState st, const ChainRecord& record) {
  bool skewed = false;
  int admit_tries = 0;
  for (;;) {
    frames::Reissue reissue;
    if (Error err = frames::Reissue::Create(version_, record.key_id, record.key, Now(), reissue);
        !err.ok()) {
      return err;
    }
    // A lost answer is resent as the same frame while the server still takes it as the same
    // request.
    const auto start = SteadyClock::now();
    std::string body;
    Error err;
    for (int attempt = 1;; attempt++) {
      err = Post(ctx, reissue.request().frame, body);
      const auto elapsed =
          std::chrono::duration_cast<std::chrono::milliseconds>(SteadyClock::now() - start);
      if (err.ok() || err.code != ErrorCode::kNetwork || attempt >= kMaxNetworkTries ||
          elapsed.count() >= kReissueReplayMs) {
        break;
      }
      if (!Backoff(ctx, attempt)) return Cancelled();
    }
    if (!err.ok()) return err;
    frames::Result result;
    frames::Bootstrap boot;
    if (err = reissue.Read(body, result, boot); !err.ok()) return err;
    switch (result.status) {
      case pb::Status::kSuccess:
        return PublishLocked(st, result.srv_time_ms, boot, record.kind);
      case pb::Status::kReissueKeyInvalid: {
        if (record.kind == kKindHardKey && cfg_.dog) {
          pb::IdentityPlain dog;
          dog.hard_key = pb::HardKeyIdentity{};
          return FirstAuthLocked(ctx, st, dog);
        }
        store_->Delete();
        Error signin = Error::Of(ErrorCode::kSignInRequired);
        signin.status = result.status;
        signin.reject = result.reject;
        return signin;
      }
      case pb::Status::kClockSkew:
        if (!skewed) {
          skewed = true;
          Calibrate(result.srv_time_ms);
          continue;
        }
        break;
      case pb::Status::kBootstrapAdmitFull:
        if (admit_tries < kMaxNetworkTries) {
          admit_tries++;
          if (!SleepRetryAfter(ctx, result.reject, result.srv_time_ms, admit_tries)) {
            return Cancelled();
          }
          continue;
        }
        break;
      default:
        break;
    }
    if (result.srv_time_ms > 0) Calibrate(result.srv_time_ms);
    return Error::Refused(result.status, result.reject);
  }
}

Error Client::PublishLocked(SharedState st, int64_t srv_time_ms, frames::Bootstrap& boot,
                            const std::string& kind) {
  Observe(srv_time_ms);
  int64_t anchor_ms = 0, offset_ms = 0, local_ms = 0;
  {
    std::lock_guard<std::mutex> lock(mu_);
    anchor_ms = verified_srv_time_ms_;
    offset_ms = verified_offset_ms_;
    local_ms = verified_local_ms_;
  }
  if (local_ms == 0) local_ms = LocalMs();
  ChainRecord record;
  record.key_id = boot.reissue_key_id;
  record.key = boot.reissue_key;
  record.kind = kind;
  record.grace_ms = boot.grace_window_ms;
  record.anchor_ms = anchor_ms;
  record.offset_ms = offset_ms;
  record.local_ms = local_ms;
  record.rolled_back = false;
  if (boot.rights) record.rights = pb::Serialize(*boot.rights);
  Error err = SaveChain(*store_, record);
  crypto::Wipe(record.key);
  if (!err.ok()) {
    boot.Wipe();
    return err;
  }
  st.SetSession(boot.session_id, boot.session_key, boot.sign_key, boot.heartbeat_ms,
                boot.session_ttl_ms);
  boot.Wipe();
  {
    std::lock_guard<std::mutex> lock(mu_);
    rights_ = boot.rights;
    release_ = boot.release;
    saved_at_ = SteadyClock::now();
    anchor_due_ = false;
  }
  return AdoptLocked(st);
}

Error Client::Rebuild(const Ctx& ctx, uint64_t gen) {
  Error err;
  {
    AreaLock lock;
    if (err = area_.Lock(ctx, lock); !err.ok()) return err;
    err = RebuildLocked(ctx, area_.state(), gen);
  }
  Report();
  return err;
}

Error Client::RebuildLocked(const Ctx& ctx, SharedState st, uint64_t gen) {
  // Another instance may have rebuilt it already; then this one only adopts the new generation.
  if (st.Active() && st.Generation() != gen) return AdoptLocked(st);
  std::optional<ChainRecord> record;
  Error err = LoadChain(*store_, record);
  if (err.ok() && !record) err = Error::Of(ErrorCode::kSignInRequired);
  if (err.ok()) err = ReissueLocked(ctx, st, *record);
  if (err.ok()) return err;
  if (err.code == ErrorCode::kSignInRequired) {
    EndSessionLocked(st, gen, pb::Status::kReissueKeyInvalid, std::nullopt, true);
  } else if (err.code == ErrorCode::kRefused && SessionEnding(err.status)) {
    EndSessionLocked(st, gen, err.status, err.reject, false);
  }
  return err;
}

void Client::EndSession(uint64_t gen, pb::Status status, std::optional<pb::RejectPayload> reject,
                        bool sign_in) {
  {
    AreaLock lock;
    if (!area_.Lock(Ctx::WithTimeout(kRequestTimeoutMs), lock).ok()) return;
    EndSessionLocked(area_.state(), gen, status, std::move(reject), sign_in);
  }
  Report();
}

void Client::EndSessionLocked(SharedState st, uint64_t gen, pb::Status status,
                              std::optional<pb::RejectPayload> reject, bool sign_in) {
  if (st.Active() && st.Generation() == gen) st.EndSession();
  DropSession();
  std::lock_guard<std::mutex> lock(mu_);
  if (reported_ != gen && cfg_.on_session_end) {
    ending_ = SessionEnd{status, std::move(reject), sign_in};
  }
  reported_ = gen;
}

// Tells the host about a session end queued under the lock, after the lock is released, so the
// callback may call back into the client.
void Client::Report() {
  std::optional<SessionEnd> ending;
  {
    std::lock_guard<std::mutex> lock(mu_);
    ending = std::move(ending_);
    ending_.reset();
  }
  if (ending) cfg_.on_session_end(*ending);
}

// Best effort: a session that is never ended expires on its own.
void Client::SendEnd(const Ctx& ctx, const frames::Session& session, uint64_t seq) {
  pb::DailyPlain plain;
  plain.action = pb::Action::kSessionEnd;
  plain.session_end = pb::SessionEndReq{};
  frames::Request req;
  if (!session.Daily(Now(), seq, pb::Serialize(plain), req).ok()) return;
  std::string body;
  Post(ctx, req.frame, body);
}

int64_t Client::RetryWaitMs(const std::optional<pb::RejectPayload>& reject, int64_t srv_time_ms) {
  if (srv_time_ms > 0) Calibrate(srv_time_ms);
  const uint64_t retry_after = reject ? reject->retry_after : 0;
  return retry_after ? static_cast<int64_t>(retry_after) - Now() : 0;
}

bool Client::SleepRetryAfter(const Ctx& ctx, const std::optional<pb::RejectPayload>& reject,
                             int64_t srv_time_ms, int attempt) {
  const int64_t wait = RetryWaitMs(reject, srv_time_ms);
  if (wait > 0 && wait <= 10'000) return Sleep(ctx, wait);
  return Backoff(ctx, attempt);
}

void Client::Observe(int64_t srv_time_ms) {
  const auto mono = SteadyClock::now();
  const int64_t local_ms = LocalMs();
  std::lock_guard<std::mutex> lock(mu_);
  last_verified_mono_ = mono;
  has_skew_hint_ = false;
  skew_hint_ms_ = 0;
  if (srv_time_ms > 0) {
    verified_srv_time_ms_ = srv_time_ms;
    verified_local_ms_ = local_ms;
    verified_offset_ms_ = srv_time_ms - local_ms;
    anchor_due_ = true;
  }
}

// A rejection's time is unauthenticated, so it only sets a transient skew hint for retries and
// RetryAfter waits without mutating the verified server clock or offline grace anchor.
void Client::Calibrate(int64_t srv_time_ms) {
  if (srv_time_ms <= 0) return;
  const int64_t local_ms = LocalMs();
  std::lock_guard<std::mutex> lock(mu_);
  skew_hint_ms_ = srv_time_ms - local_ms;
  has_skew_hint_ = true;
}

// Persists the exact verified server timestamp and snapshot into the stored chain, at most once a
// minute unless forced, and only for hardware-key chains with active grace. Never synthesizes an
// anchor from the local wall clock.
void Client::SaveAnchorsLocked(bool force) {
  std::optional<pb::RightsSnapshot> rights;
  int64_t srv_ms = 0, offset_ms = 0, local_ms = 0;
  {
    std::lock_guard<std::mutex> lock(mu_);
    const bool due =
        anchor_due_ &&
        (force || SteadyClock::now() - saved_at_ >= std::chrono::milliseconds(kAnchorSaveMs));
    if (!due || verified_srv_time_ms_ <= 0) return;
    srv_ms = verified_srv_time_ms_;
    offset_ms = verified_offset_ms_;
    local_ms = verified_local_ms_;
    rights = rights_;
  }
  std::optional<ChainRecord> record;
  if (!LoadChain(*store_, record).ok() || !record) return;
  if (record->kind != kKindHardKey || record->grace_ms == 0 || record->rolled_back) {
    crypto::Wipe(record->key);
    return;
  }
  if (srv_ms >= record->anchor_ms) {
    record->anchor_ms = srv_ms;
    record->offset_ms = offset_ms;
    if (local_ms > record->local_ms) record->local_ms = local_ms;
  }
  if (rights) record->rights = pb::Serialize(*rights);
  const bool saved = SaveChain(*store_, *record).ok();
  crypto::Wipe(record->key);
  if (saved) {
    std::lock_guard<std::mutex> lock(mu_);
    if (verified_srv_time_ms_ == srv_ms) anchor_due_ = false;
    saved_at_ = SteadyClock::now();
  }
}

void Client::Absorb(const pb::DailyResult& out) {
  if (out.rights_snapshot) {
    std::lock_guard<std::mutex> lock(mu_);
    rights_ = out.rights_snapshot;
  }
  if (out.pending_msg && !out.pending_msg->msg_id.empty()) Deliver(*out.pending_msg);
}

// Hands a message to the host once per process; once the callback returns, the receipt rides
// on the next request. A message seen before is only acknowledged again.
void Client::Deliver(const pb::PendingMsg& msg) {
  bool seen = false;
  {
    std::lock_guard<std::mutex> lock(mu_);
    seen = !shown_.insert(msg.msg_id).second;
  }
  if (!seen && cfg_.on_message) {
    cfg_.on_message(Message{msg.msg_id, msg.style_id, msg.content, msg.priority, msg.record_id});
  }
  std::lock_guard<std::mutex> lock(mu_);
  ack_ = msg.msg_id;
}

std::string Client::PendingAck() const {
  std::lock_guard<std::mutex> lock(mu_);
  return ack_;
}

// Clears a receipt the server has taken, unless a newer message replaced it meanwhile.
void Client::SettleAck(const std::string& ack) {
  std::lock_guard<std::mutex> lock(mu_);
  if (ack_ == ack) ack_.clear();
}

// Takes held messages one at a time until the server has none left.
void Client::FetchMessages(const Ctx& ctx) {
  for (int i = 0; i < kMaxFetches; i++) {
    pb::DailyPlain plain;
    plain.action = pb::Action::kMsgFetch;
    plain.msg_fetch = pb::MsgFetchReq{};
    pb::DailyResult out;
    if (!DoCtx(ctx, std::move(plain), out).ok() || !out.pending_msg) return;
  }
}

Error Client::StartJitter(const Ctx& ctx) {
  {
    std::lock_guard<std::mutex> lock(mu_);
    const bool first = !jittered_;
    jittered_ = true;
    if (!first || jitter_ms_ <= 0) return Error{};
  }
  return Sleep(ctx, RandomBelow(jitter_ms_)) ? Error{} : Cancelled();
}

void Client::StartBeating() {
  std::lock_guard<std::mutex> lock(mu_);
  if (beating_ || closed_ || closing_) return;
  beating_ = true;
  beater_ = std::thread([this] { BeatLoop(); });
  beater_id_ = beater_.get_id();
}

void Client::JoinBeater() {
  std::lock_guard<std::mutex> lock(join_mu_);
  if (beater_.joinable() && beater_.get_id() != std::this_thread::get_id()) {
    beater_.join();
  }
}

// Ends the heartbeat loop once Close has set closing_, and waits until it has returned.
// Never detaches beater_: if Close is invoked from a callback on the heartbeat thread, BeatLoop
// exits on its own and the destructor (or another non-beater Close) joins it before teardown.
void Client::StopBeating() {
  stop_.Cancel();
  {
    std::lock_guard<std::mutex> lock(mu_);
  }
  wake_.notify_all();
  JoinBeater();
}

// Fetches what the server held while no session was up, then keeps the session alive at the
// server's pace, each wait spread by a tenth either way. Between heartbeats it sends full
// telemetry batches as Track queues them; after a failed send the rest wait for the next
// heartbeat, so an unreachable server is not retried on every event.
void Client::BeatLoop() {
  const Ctx ctx{SteadyClock::time_point::max(), &stop_};
  FetchMessages(ctx);
  for (;;) {
    uint64_t interval = 0;
    {
      std::lock_guard<std::mutex> lock(mu_);
      if (closing_) return;
      interval = heartbeat_ms_;
    }
    if (interval == 0) interval = frames::kDefaultHeartbeatMs;
    const auto ms = static_cast<int64_t>(interval);
    const auto now_mono = SteadyClock::now();
    auto beat_at =
        now_mono + std::chrono::milliseconds(ms * 9 / 10 + RandomBelow(ms / 5 + 1));
    int64_t rem_ms = 0;
    if (RemainingTtlMs(rem_ms)) {
      const auto expire_at = now_mono + std::chrono::milliseconds(std::max<int64_t>(rem_ms, 0));
      if (expire_at < beat_at) beat_at = expire_at;
    }
    bool held = false;
    for (;;) {
      bool send = false;
      {
        std::unique_lock<std::mutex> lock(mu_);
        wake_.wait_until(lock, beat_at, [this] { return tele_due_ || closing_; });
        if (closing_) return;
        if (!tele_due_) break;
        tele_due_ = false;
        send = !held;
      }
      if (send && !SendFullBatches().ok()) held = true;
    }
    Beat(ctx);
  }
}

// Sends the full telemetry batches queued, under its own deadline rather than the loop's stop:
// Close waits for it instead of cancelling it, so a batch the server already took is not put
// back and counted twice.
Error Client::SendFullBatches() {
  return FlushCtx(Ctx::WithTimeout(kRequestTimeoutMs), true);
}

// Sends one heartbeat unless another instance sent a verified one recently enough, and terminates
// the session once monotonic time since last verified contact reaches session_ttl_ms_.
void Client::Beat(const Ctx& parent) {
  const Ctx ctx = parent.Shorter(kRequestTimeoutMs);
  std::shared_ptr<const frames::Session> session;
  uint64_t gen = 0;
  bool expired = false;
  {
    AreaLock lock;
    if (!area_.Lock(ctx, lock).ok()) return;
    SharedState st = area_.state();
    if (!st.Active() || !AdoptLocked(st).ok()) return;
    const int64_t now = LocalMs();
    RefreshFromSharedBeatLocked(st, now);
    gen = st.Generation();
    if (SessionExpired()) {
      EndSessionLocked(st, gen, pb::Status::kSessionExpired, std::nullopt, false);
      expired = true;
    } else {
      uint64_t interval = 0;
      SteadyClock::time_point last_verified{};
      {
        std::lock_guard<std::mutex> view(mu_);
        interval = heartbeat_ms_;
        last_verified = last_verified_mono_;
      }
      const int64_t min_gap = static_cast<int64_t>(interval) * 8 / 10;
      const int64_t last = st.LastBeatMs();
      const auto mono_elapsed =
          last_verified == SteadyClock::time_point{}
              ? int64_t{-1}
              : std::chrono::duration_cast<std::chrono::milliseconds>(
                    SteadyClock::now() - last_verified)
                    .count();
      // Skip only when the shared beat is recent on both wall and monotonic clocks; a wall-clock
      // rollback (now < last) or frozen wall clock must never suppress heartbeats.
      if (last != 0 && now >= last && now - last < min_gap && mono_elapsed >= 0 &&
          mono_elapsed < min_gap) {
        return;
      }
      SaveAnchorsLocked(false);
      session = CurrentSession();
    }
  }
  if (expired) {
    Report();
    return;
  }
  frames::Request req;
  if (!session || !session->Heartbeat(Now(), req).ok()) {
    ExpireIfOverdue(gen);
    return;
  }
  int64_t beat_timeout_ms = kRequestTimeoutMs;
  int64_t rem_ms = 0;
  if (RemainingTtlMs(rem_ms)) {
    if (rem_ms <= 0) {
      ExpireIfOverdue(gen);
      return;
    }
    if (rem_ms < beat_timeout_ms) beat_timeout_ms = rem_ms;
  }
  const Ctx post_ctx = parent.Shorter(beat_timeout_ms);
  std::string body;
  if (!Post(post_ctx, req.frame, body).ok()) {
    ExpireIfOverdue(gen);
    return;
  }
  frames::Result result;
  if (!session->ReadHeartbeat(req, body, result).ok()) {
    ExpireIfOverdue(gen);
    return;
  }
  const pb::Status status = result.status;
  if (status == pb::Status::kSuccess) {
    Observe(result.srv_time_ms);
    RecordSharedBeat(ctx, gen, LocalMs());
    if (result.hint_flag != 0) FetchMessages(ctx);
    FlushCtx(ctx, false);
  } else if (status == pb::Status::kClockSkew) {
    Calibrate(result.srv_time_ms);
    ExpireIfOverdue(gen);
  } else if (status == pb::Status::kSessionExpired || UnknownAuthCode(status)) {
    if (!Rebuild(ctx, gen).ok()) ExpireIfOverdue(gen);
  } else if (SessionEnding(status)) {
    EndSession(gen, status, result.reject, false);
  } else {
    ExpireIfOverdue(gen);
  }
}

Error Client::Post(const Ctx& parent, const std::string& frame, std::string& body) {
  const Ctx ctx = parent.Shorter(kRequestTimeoutMs);
  HttpResponse response;
  if (Error err = transport_->Send("POST", cfg_.server_url + "/term", frames::kContentType, frame,
                                   ctx, response);
      !err.ok()) {
    return err;
  }
  if (response.status == 400) {
    return Error::Of(ErrorCode::kNotFrame, "the server did not take the request as a frame");
  }
  if (response.status != 200) {
    return Error::Of(ErrorCode::kNetwork, "HTTP " + std::to_string(response.status));
  }
  body = std::move(response.body);
  return Error{};
}

// The identity is sealed before its own request connects, so without a connection made first the
// very first sign-in through an intercepting proxy would carry no report. Any answer will do and
// the connection stays for the frame that follows; a failure is left to that request.
void Client::ProbePins(const Ctx& parent) {
  const Ctx ctx = parent.Shorter(kConnectTimeoutMs);
  HttpResponse response;
  transport_->Send("HEAD", cfg_.server_url + "/term", "", "", ctx, response);
}

}

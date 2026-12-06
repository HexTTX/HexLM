// The runtime pieces the Go SDK must read the same way: shared area offsets, the chain record's
// JSON, its sealing, and the device identifier. Interop itself runs in e2e_test.cpp.
#include <atomic>
#include <chrono>
#include <condition_variable>
#include <cstdlib>
#include <cstring>
#include <deque>
#include <filesystem>
#include <limits>
#include <map>
#include <mutex>
#include <string>
#include <thread>

#include "crypto/hpke.h"
#include "crypto/keys.h"
#include "crypto/primitives.h"
#include "monocypher.h"
#include "monocypher-ed25519.h"
#include "pb/wire.h"
#include "session/cancel.h"
#include "session/client.h"
#include "session/clock.h"
#include "session/device.h"
#include "session/frames.h"
#include "session/shared_area.h"
#include "session/softdog.h"
#include "session/store.h"
#include "test.h"
#include "util/base64.h"
#include "wire/frame.h"

namespace {

using hexlm::test::Hex;

std::filesystem::path TempDir() {
  std::string suffix(8, '\0');
  hexlm::crypto::RandomBytes(suffix.data(), suffix.size());
  return std::filesystem::temp_directory_path() / ("hexlm-test-" + Hex(suffix));
}

struct DirGuard {
  std::filesystem::path path;
  ~DirGuard() {
    std::error_code ec;
    std::filesystem::remove_all(path, ec);
  }
};

uint64_t Le64(const uint8_t* p) {
  uint64_t v = 0;
  for (int i = 7; i >= 0; i--) v = (v << 8) | p[i];
  return v;
}

}

HEXLM_TEST(SharedAreaLayoutMatchesGo) {
  const std::string ipc_key = hexlm::DeriveIpcKey("S-1-5-21-1000", "Hex-5d6e-7f80");
  HEXLM_REQUIRE(ipc_key.size() == 32);
  uint8_t bytes[hexlm::SharedState::kSize] = {};
  hexlm::SharedState st(bytes, ipc_key);
  st.Init();
  HEXLM_CHECK(std::string(reinterpret_cast<char*>(bytes), 4) == "HLMS");
  HEXLM_CHECK(bytes[4] == 2 && bytes[5] == 0);
  HEXLM_CHECK(st.VerifyTag());

  const std::string raw_sk(32, '\x11');
  const std::string raw_sign(32, '\x22');
  st.SetSession("se-1", raw_sk, raw_sign, 120000, 360000);
  HEXLM_CHECK(st.VerifyTag());
  HEXLM_CHECK(Le64(bytes + 8) == 1);        // Generation.
  HEXLM_CHECK(bytes[20] == 1);              // Active.
  HEXLM_CHECK(Le64(bytes + 40) == 120000);  // Heartbeat.
  HEXLM_CHECK(Le64(bytes + 48) == 360000);  // TTL.
  HEXLM_CHECK(Le64(bytes + 56) == 0);       // Reserved.
  // Session keys are XOR-masked with per-session salt, never stored plaintext.
  HEXLM_CHECK(std::string(reinterpret_cast<char*>(bytes + 64), 32) != raw_sk);
  HEXLM_CHECK(std::string(reinterpret_cast<char*>(bytes + 96), 32) != raw_sign);
  HEXLM_CHECK(bytes[128] == 4 && bytes[129] == 0);
  HEXLM_CHECK(std::string(reinterpret_cast<char*>(bytes + 130), 4) == "se-1");
  HEXLM_CHECK(st.NextSeq() == 1 && st.NextSeq() == 2);
  HEXLM_CHECK(Le64(bytes + 24) == 2);
  st.SetLastBeatMs(1759132800456);
  HEXLM_CHECK(Le64(bytes + 32) == 1759132800456ULL);
  HEXLM_CHECK(st.VerifyTag());

  const auto session = st.ReadSession();
  HEXLM_CHECK(session.id == "se-1" && session.session_key == raw_sk &&
              session.sign_key == raw_sign && session.heartbeat_ms == 120000 &&
              session.ttl_ms == 360000);

  // Re-initializing a laid-out authenticated area keeps it.
  st.Init();
  HEXLM_CHECK(st.Active() && st.Generation() == 1);

  st.EndSession();
  HEXLM_CHECK(st.VerifyTag());
  HEXLM_CHECK(Le64(bytes + 8) == 2 && bytes[20] == 0);
  bool wiped = true;
  for (size_t i = 64; i < 288; i++) wiped = wiped && bytes[i] == 0;
  HEXLM_CHECK(wiped);

  // Clamping on read and ID length cap.
  st.SetSession(std::string(200, 'x'), raw_sk, raw_sign, 50, 999'999'999);
  const auto clamped = st.ReadSession();
  HEXLM_CHECK(clamped.id.size() == hexlm::SharedState::kSessionIdMax);
  HEXLM_CHECK(clamped.heartbeat_ms == hexlm::SharedState::kMinHeartbeatMs);
  HEXLM_CHECK(clamped.ttl_ms == hexlm::SharedState::kMaxTtlMs);
  HEXLM_CHECK(st.NextSeq() == 1);  // A new session numbers from one again.

  // Flipping any byte breaks VerifyTag and causes Active()/ReadSession() to reset cleanly.
  bytes[64] ^= 0x01;
  HEXLM_CHECK(!st.VerifyTag());
  HEXLM_CHECK(!st.Active());
  HEXLM_CHECK(st.VerifyTag());  // Cleanly re-initialized after tamper detection.
  HEXLM_CHECK(st.ReadSession().id.empty());
}

HEXLM_TEST(ObjectNameAndWireIdMatchGo) {
  HEXLM_CHECK(hexlm::ObjectName("Hex-5d6e_7f80/\\:*\xE4\xB8\xAD") == "Hex-5d6e_7f80");
  HEXLM_CHECK(hexlm::frames::WireId("vr-ATvK-TH4U") == "vrATvKTH4U");
}

HEXLM_TEST(ChainRecordReadsWhatGoWrites) {
  // encoding/json's output for the Go SDK's chainRecord: []byte as standard base64.
  const std::string go =
      R"({"key_id":"rk1","key":"AQID","kind":"account","grace_ms":0,)"
      R"("anchor_ms":1759132800456,"local_ms":1759132800000,"offset_ms":-12,"rights":"CAE="})";
  hexlm::ChainRecord r;
  HEXLM_REQUIRE(hexlm::DecodeChain(go, r));
  HEXLM_CHECK(r.key_id == "rk1" && r.key == "\x01\x02\x03" && r.kind == "account");
  HEXLM_CHECK(r.anchor_ms == 1759132800456 && r.local_ms == 1759132800000 && r.offset_ms == -12);
  HEXLM_CHECK(r.rights == "\x08\x01");
  // What this side writes reads back the same, and empty optional fields are omitted as Go does.
  HEXLM_CHECK(!r.rolled_back);
  HEXLM_CHECK(hexlm::EncodeChain(r) == go);
  r.rights.clear();
  HEXLM_CHECK(hexlm::EncodeChain(r).find("rights") == std::string::npos);
  HEXLM_CHECK(hexlm::EncodeChain(r).find("rolled_back") == std::string::npos);

  r.rolled_back = true;
  const std::string encoded_rb = hexlm::EncodeChain(r);
  HEXLM_CHECK(encoded_rb.find(R"("rolled_back":true)") != std::string::npos);
  hexlm::ChainRecord decoded_rb;
  HEXLM_REQUIRE(hexlm::DecodeChain(encoded_rb, decoded_rb));
  HEXLM_CHECK(decoded_rb.rolled_back);

  // Wave P1 optional fields round-trip (base64, plus hex interoperability for pending_reissue_nonce).
  r.grace_grant = "grant-bytes";
  r.grace_grant_sig = std::string(64, '\x5a');
  r.pending_reissue_key_id = "rk-pending";
  r.pending_reissue_nonce = std::string("\x01\x23\x45\x67\x89\xab\xcd\xef\x10\x32\x54\x76\x98\xba\xdc\xfe", 16);
  hexlm::ChainRecord decoded_p1;
  HEXLM_REQUIRE(hexlm::DecodeChain(hexlm::EncodeChain(r), decoded_p1));
  HEXLM_CHECK(decoded_p1.grace_grant == r.grace_grant);
  HEXLM_CHECK(decoded_p1.grace_grant_sig == r.grace_grant_sig);
  HEXLM_CHECK(decoded_p1.pending_reissue_key_id == r.pending_reissue_key_id);
  HEXLM_CHECK(decoded_p1.pending_reissue_nonce == r.pending_reissue_nonce);
  const std::string hex_nonce_json =
      R"({"key_id":"rk1","key":"AQID","kind":"account","grace_ms":0,"anchor_ms":1,"local_ms":1,)"
      R"("offset_ms":0,"pending_reissue_key_id":"rk1",)"
      R"("pending_reissue_nonce":"0123456789abcdef1032547698badcfe"})";
  hexlm::ChainRecord decoded_hex;
  HEXLM_REQUIRE(hexlm::DecodeChain(hex_nonce_json, decoded_hex));
  HEXLM_CHECK(decoded_hex.pending_reissue_nonce == r.pending_reissue_nonce);

  for (const char* bad : {R"({"key":"not base64"})", R"({"grace_ms":-1})", R"({"key_id":3})",
                          R"({"rolled_back":"yes"})", "[]"}) {
    HEXLM_CHECK(!hexlm::DecodeChain(bad, r));
  }
}

HEXLM_TEST(FileStoreSealsPerUserAndLine) {
  DirGuard dir{TempDir()};
  auto store = hexlm::NewFileStore(dir.path, "Hex-5d6e-7f80");
  std::string data;
  bool found = true;
  HEXLM_REQUIRE(store->Load(data, found).ok());
  HEXLM_CHECK(!found);
  HEXLM_REQUIRE(store->Save("chain secret").ok());
  HEXLM_REQUIRE(store->Load(data, found).ok());
  HEXLM_CHECK(found && data == "chain secret");
  // Overwrite an existing chain file and ensure no temp files are left behind.
  HEXLM_REQUIRE(store->Save("updated chain secret").ok());
  HEXLM_REQUIRE(store->Load(data, found).ok());
  HEXLM_CHECK(found && data == "updated chain secret");
  bool leftover_tmp = false;
  for (const auto& entry : std::filesystem::directory_iterator(dir.path)) {
    if (entry.path().filename().u8string().find(".tmp") != std::string::npos) {
      leftover_tmp = true;
    }
  }
  HEXLM_CHECK(!leftover_tmp);

  // The line is part of the sealing: another line's store cannot open this file.
  auto other = hexlm::NewFileStore(dir.path, "Hex-0000-0000");
  HEXLM_CHECK(!other->Load(data, found).ok());

  HEXLM_CHECK(store->Delete().ok());
  HEXLM_CHECK(store->Load(data, found).ok() && !found);
  HEXLM_CHECK(store->Delete().ok());
}

HEXLM_TEST(DeviceIdIsStablePerLine) {
  DirGuard dir{TempDir()};
  std::string a, again, b;
  HEXLM_REQUIRE(hexlm::DeviceId("Hex-5d6e-7f80", dir.path, a).ok());
  HEXLM_REQUIRE(hexlm::DeviceId("Hex-5d6e-7f80", dir.path, again).ok());
  HEXLM_REQUIRE(hexlm::DeviceId("Hex-0000-0000", dir.path, b).ok());
  HEXLM_CHECK(a.size() == 32 && a == again && a != b);
}

HEXLM_TEST(CancellerWakesSleepersAndOutlivesHooks) {
  hexlm::Canceller stop;
  const hexlm::Ctx ctx = hexlm::Ctx::WithTimeout(60'000, &stop);
  const auto start = std::chrono::steady_clock::now();
  std::thread canceller([&] {
    std::this_thread::sleep_for(std::chrono::milliseconds(50));
    stop.Cancel();
  });
  HEXLM_CHECK(!hexlm::Sleep(ctx, 10'000));
  canceller.join();
  HEXLM_CHECK(std::chrono::steady_clock::now() - start < std::chrono::seconds(5));
  HEXLM_CHECK(ctx.Done());

  // A hook registered after the cancel runs at once.
  bool ran = false;
  HEXLM_CHECK(stop.OnCancel([&] { ran = true; }) == 0 && ran);

  // Remove waits for a hook that is running.
  hexlm::Canceller slow;
  std::atomic<bool> entered{false}, finished{false};
  const uint64_t handle = slow.OnCancel([&] {
    entered = true;
    std::this_thread::sleep_for(std::chrono::milliseconds(200));
    finished = true;
  });
  std::thread runner([&] { slow.Cancel(); });
  while (!entered) std::this_thread::yield();
  slow.Remove(handle);
  HEXLM_CHECK(finished);
  runner.join();

  const hexlm::Ctx short_ctx = hexlm::Ctx::WithTimeout(20);
  HEXLM_CHECK(!hexlm::Sleep(short_ctx, 1'000));
  HEXLM_CHECK(hexlm::Sleep(hexlm::Ctx::WithTimeout(1'000), 1));
}

HEXLM_TEST(VerifyReleaseAcceptsCrossPlatformAllManifest) {
  DirGuard dir{TempDir()};
  uint8_t seed[32] = {9};
  uint8_t secret[64], pub[32];
  hexlm_monocypher::crypto_ed25519_key_pair(secret, pub, seed);

  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = "Hex-5d6e-7f80";
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = "hlmv1:" + hexlm::util::Base64Encode(std::string(64, '\x11'));
  cfg.platform = "windows";
  cfg.version_code = 1;
  cfg.code_sign_key = hexlm::util::Base64Encode(std::string(reinterpret_cast<char*>(pub), 32));
  cfg.store_dir = dir.path;
  cfg.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());

  auto make_offer = [&](const std::string& platform) {
    hexlm::pb::ReleaseOffer offer;
    offer.latest_version_id = "vr-ATvK-TH4U";
    offer.manifest =
        R"({"format":"hexlm-manifest-1","software_id":"Hex-5d6e-7f80","version_id":"vr-ATvK-TH4U",)"
        R"("version_number":"2.0.0","version_code":2,"platform":")" +
        platform +
        R"(","download_url":"https://dl.example.com/pkg.zip","size_bytes":4096,)"
        R"("sha256":"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",)"
        R"("min_version_code":0})";
    const std::string msg = std::string("hexlm-manifest-1") + '\0' + offer.manifest;
    uint8_t sig[64];
    hexlm_monocypher::crypto_ed25519_sign(
        sig, secret, reinterpret_cast<const uint8_t*>(msg.data()), msg.size());
    offer.manifest_sig.assign(reinterpret_cast<char*>(sig), sizeof sig);
    return offer;
  };

  hexlm::VerifiedRelease verified;
  HEXLM_CHECK(client->VerifyRelease(make_offer("all"), verified).ok());
  HEXLM_CHECK(verified.manifest.platform == "all");
  HEXLM_CHECK(verified.manifest.format == "hexlm-manifest-1");

  hexlm::VerifiedRelease wrong_platform;
  const hexlm::Error err = client->VerifyRelease(make_offer("linux"), wrong_platform);
  HEXLM_CHECK(err.code == hexlm::ErrorCode::kReleaseRejected);

  // VersionCode <= 0 must fail closed instead of accepting any historical signed manifest.
  for (int64_t bad_vc : {int64_t{0}, int64_t{-3}}) {
    DirGuard bad_dir{TempDir()};
    hexlm::Config bad_cfg;
    bad_cfg.server_url = "http://127.0.0.1:1";
    bad_cfg.software_id = "Hex-5d6e-7f80";
    bad_cfg.version_id = "vr-ATvK-TH4U";
    bad_cfg.version_key = "hlmv1:" + hexlm::util::Base64Encode(std::string(64, '\x11'));
    bad_cfg.platform = "windows";
    bad_cfg.version_code = bad_vc;
    bad_cfg.code_sign_key =
        hexlm::util::Base64Encode(std::string(reinterpret_cast<char*>(pub), 32));
    bad_cfg.store_dir = bad_dir.path;
    bad_cfg.start_jitter_ms = -1;
    std::unique_ptr<hexlm::Client> bad_client;
    HEXLM_REQUIRE(hexlm::Client::Create(std::move(bad_cfg), bad_client).ok());
    hexlm::VerifiedRelease rejected;
    const hexlm::Error vc_err = bad_client->VerifyRelease(make_offer("windows"), rejected);
    HEXLM_CHECK(vc_err.code == hexlm::ErrorCode::kInvalidArgument);
  }
}

HEXLM_TEST(FirstAuthRetriesBootstrapAdmissionFullWithSkewedClock) {
  DirGuard dir{TempDir()};
  class AdmitFullTransport final : public hexlm::Transport {
   public:
    std::atomic<int> calls{0};

    hexlm::Error Send(std::string_view, std::string_view, std::string_view, std::string_view body,
                      const hexlm::Ctx&, hexlm::HttpResponse& out,
                      const hexlm::BodySink&) override {
      const int n = ++calls;
      const uint64_t srv_time = static_cast<uint64_t>(hexlm::LocalMs() + 600'000);
      std::string frame(hexlm::wire::kHeaderSize, '\0');
      frame[0] = 'H';
      frame[1] = 'L';
      frame[2] = 'M';
      frame[3] = 'X';
      frame[4] = static_cast<char>(hexlm::wire::kVersion);
      frame[5] = static_cast<char>(n == 1 ? hexlm::pb::Status::kBootstrapAdmitFull
                                          : hexlm::pb::Status::kAuthFailed);
      if (body.size() >= 30) {
        frame.replace(6, hexlm::wire::kNonceSize, body.substr(14, hexlm::wire::kNonceSize));
      }
      for (int i = 0; i < 8; i++) {
        frame[22 + i] = static_cast<char>((srv_time >> (56 - 8 * i)) & 0xFF);
      }
      if (n == 1) {
        hexlm::pb::RejectPayload reject;
        reject.retry_after = srv_time + 40;
        frame += hexlm::pb::Serialize(reject);
      }
      out.status = 200;
      out.body = std::move(frame);
      return hexlm::Error{};
    }
  };

  auto transport = std::make_shared<AdmitFullTransport>();
  uint8_t x25519_priv[32] = {3}, x25519_pub[32] = {};
  hexlm_monocypher::crypto_x25519_public_key(x25519_pub, x25519_priv);
  std::string raw_key(32, '\x22');
  raw_key.append(reinterpret_cast<char*>(x25519_pub), 32);

  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = "Hex-admt-0001";
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = "hlmv1:" + hexlm::util::Base64Encode(raw_key);
  cfg.store_dir = dir.path;
  cfg.transport = transport;
  cfg.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());

  const auto start = std::chrono::steady_clock::now();
  const hexlm::Error err = client->SignInAccount("alice", "secret", {}, 5'000);
  const auto elapsed = std::chrono::steady_clock::now() - start;
  HEXLM_CHECK(transport->calls.load() == 2);
  HEXLM_CHECK(err.code == hexlm::ErrorCode::kRefused &&
              err.status == hexlm::pb::Status::kAuthFailed);
  HEXLM_CHECK(elapsed < std::chrono::seconds(2));
}

HEXLM_TEST(WinHttpCancelsSubMillisecondRemainingInsteadOfInfiniteTimeout) {
  auto transport = hexlm::NewWinHttpTransport(10'000);
  HEXLM_REQUIRE(transport != nullptr);

  // Sub-millisecond remaining truncates RemainingMs() to 0; WinHTTP treats 0 as infinite timeout,
  // so Send must cancel immediately instead of passing 0 to WinHttpSetTimeouts.
  hexlm::Ctx ctx;
  ctx.deadline = std::chrono::steady_clock::now() + std::chrono::microseconds(200);
  hexlm::HttpResponse resp;
  const auto start = std::chrono::steady_clock::now();
  const hexlm::Error err = transport->Send("POST", "http://192.0.2.1:81/term", "", "", ctx, resp);
  const auto elapsed = std::chrono::steady_clock::now() - start;
  HEXLM_CHECK(err.code == hexlm::ErrorCode::kCancelled);
  HEXLM_CHECK(elapsed < std::chrono::seconds(2));
}

HEXLM_TEST(WinHttpConcurrentCancelDoesNotRaceOrHang) {
  auto transport = hexlm::NewWinHttpTransport(10'000);
  HEXLM_REQUIRE(transport != nullptr);

  for (int i = 0; i < 16; i++) {
    hexlm::Canceller stop;
    const hexlm::Ctx ctx = hexlm::Ctx::WithTimeout(10'000, &stop);
    std::thread canceller([&stop, i] {
      std::this_thread::sleep_for(std::chrono::milliseconds(i % 5));
      stop.Cancel();
    });
    hexlm::HttpResponse resp;
    const auto start = std::chrono::steady_clock::now();
    const hexlm::Error err =
        transport->Send("POST", "http://192.0.2.1:81/term", "application/octet-stream", "ping", ctx,
                        resp);
    canceller.join();
    HEXLM_CHECK(err.code == hexlm::ErrorCode::kCancelled || err.code == hexlm::ErrorCode::kNetwork);
    HEXLM_CHECK(std::chrono::steady_clock::now() - start < std::chrono::seconds(5));
  }
}

namespace {

class MemStore final : public hexlm::Store {
 public:
  hexlm::Error Load(std::string& data, bool& found) override {
    std::lock_guard<std::mutex> lock(mu_);
    found = has_;
    if (has_) data = data_;
    return hexlm::Error{};
  }
  hexlm::Error Save(std::string_view data) override {
    std::lock_guard<std::mutex> lock(mu_);
    data_.assign(data);
    has_ = true;
    return hexlm::Error{};
  }
  hexlm::Error Delete() override {
    std::lock_guard<std::mutex> lock(mu_);
    data_.clear();
    has_ = false;
    return hexlm::Error{};
  }

  std::optional<hexlm::ChainRecord> ReadRecord() {
    std::optional<hexlm::ChainRecord> rec;
    hexlm::LoadChain(*this, rec);
    return rec;
  }
  void WriteRecord(const hexlm::ChainRecord& rec) { hexlm::SaveChain(*this, rec); }

 private:
  std::mutex mu_;
  bool has_ = false;
  std::string data_;
};

class FlakyDog final : public hexlm::Dog {
 public:
  explicit FlakyDog(std::shared_ptr<hexlm::Dog> inner) : inner_(std::move(inner)) {}
  std::string KeyVer() const override { return inner_->KeyVer(); }
  std::string PublicKey() const override { return inner_->PublicKey(); }
  bool Sign(const std::string& message, std::string& signature) override {
    if (fail.load()) return false;
    if (!inner_->Sign(message, signature)) return false;
    if (corrupt.load() && !signature.empty()) signature[0] = static_cast<char>(signature[0] ^ 0xff);
    return true;
  }
  std::atomic<bool> fail{false};
  std::atomic<bool> corrupt{false};

 private:
  std::shared_ptr<hexlm::Dog> inner_;
};

// Minimal in-process terminal server transport for deterministic client session and clock tests.
class MockServerTransport final : public hexlm::Transport {
 public:
  MockServerTransport() {
    uint8_t seed[32];
    hexlm::crypto::RandomBytes(seed, sizeof seed);
    hexlm_monocypher::crypto_ed25519_key_pair(sign_secret_, sign_pub_, seed);
    x25519_priv_.assign(32, '\0');
    hexlm::crypto::RandomBytes(x25519_priv_.data(), x25519_priv_.size());
    std::string xpub;
    hexlm::crypto::X25519PublicKey(x25519_priv_, xpub);
    std::string raw(reinterpret_cast<const char*>(sign_pub_), 32);
    raw += xpub;
    version_key_ = "hlmv1:" + hexlm::util::Base64Encode(raw);
  }

  const std::string& version_key() const { return version_key_; }

  std::string SignMessage(std::string_view msg) const {
    uint8_t sig[64] = {};
    hexlm_monocypher::crypto_ed25519_sign(
        sig, sign_secret_, reinterpret_cast<const uint8_t*>(msg.data()), msg.size());
    return std::string(reinterpret_cast<char*>(sig), sizeof sig);
  }

  std::string SignGraceGrant(const hexlm::pb::GraceGrant& grant) const {
    const std::string raw = hexlm::pb::Serialize(grant);
    return SignMessage(std::string(hexlm::crypto::kGracePrefix) + raw);
  }

  std::string SignLease(const hexlm::pb::EntitlementLease& lease) const {
    const std::string raw = hexlm::pb::Serialize(lease);
    return SignMessage(std::string(hexlm::crypto::kLeasePrefix) + raw);
  }

  void QueueRefusal(uint8_t flag, hexlm::pb::Status status, int64_t srv_time_override = 0,
                    hexlm::pb::RejectPayload payload = {}, bool sign_reject = true) {
    std::lock_guard<std::mutex> lock(mu_);
    refusals_[flag].push_back({status, srv_time_override, std::move(payload), sign_reject});
  }

  int BeatCount() const {
    std::lock_guard<std::mutex> lock(mu_);
    return beats_;
  }
  int DailyCount() const {
    std::lock_guard<std::mutex> lock(mu_);
    return dailies_;
  }
  int ReissueCount() const {
    std::lock_guard<std::mutex> lock(mu_);
    return reissues_;
  }
  std::string LastReissueDeviceId() const {
    std::lock_guard<std::mutex> lock(mu_);
    return last_reissue_device_id_;
  }
  std::vector<std::string> ReissueNonces() const {
    std::lock_guard<std::mutex> lock(mu_);
    return reissue_nonces_;
  }
  uint32_t LastDogSigVersion() const {
    std::lock_guard<std::mutex> lock(mu_);
    return last_dog_sig_version_;
  }
  bool LastDogV2Verified() const {
    std::lock_guard<std::mutex> lock(mu_);
    return last_dog_v2_verified_;
  }

  hexlm::Error Send(std::string_view, std::string_view, std::string_view, std::string_view body,
                    const hexlm::Ctx& ctx, hexlm::HttpResponse& out,
                    const hexlm::BodySink&) override {
    if (body.size() < hexlm::wire::kHeaderSize) {
      out.status = 400;
      return hexlm::Error{};
    }
    const uint8_t flag = static_cast<uint8_t>(body[5]);
    const std::string_view signed_req = body.substr(0, hexlm::wire::kSignedHeaderSize);
    uint64_t req_ts = 0;
    for (int i = 0; i < 8; i++) {
      req_ts = (req_ts << 8) | static_cast<uint8_t>(body[6 + i]);
    }
    const std::string_view nonce = body.substr(14, hexlm::wire::kNonceSize);
    uint64_t req_seq = 0;
    for (int i = 0; i < 8; i++) {
      req_seq = (req_seq << 8) | static_cast<uint8_t>(body[30 + i]);
    }
    const std::string_view payload = body.substr(hexlm::wire::kHeaderSize);

    if (flag == hexlm::wire::kFlagPing) {
      if (hang_beats.load()) {
        hexlm::Sleep(ctx, 60'000);
        return hexlm::Error::Of(hexlm::ErrorCode::kCancelled, "blackholed heartbeat");
      }
      if (fail_beats.load()) {
        return hexlm::Error::Of(hexlm::ErrorCode::kNetwork, "dropped heartbeat");
      }
    }

    std::lock_guard<std::mutex> lock(mu_);
    if (flag == (hexlm::wire::kFlagBoot | hexlm::wire::kFlagReis)) {
      reissue_nonces_.emplace_back(nonce);
      if (fail_reissues.load() > 0) {
        fail_reissues.fetch_sub(1);
        return hexlm::Error::Of(hexlm::ErrorCode::kNetwork, "dropped reissue");
      }
    }

    if (auto it = refusals_.find(flag); it != refusals_.end() && !it->second.empty()) {
      const QueuedRefusal r = it->second.front();
      it->second.pop_front();
      const int64_t t = r.srv_time_ms > 0 ? r.srv_time_ms : CurrentSrvTimeLocked();
      out.status = 200;
      out.body = BuildRejectResponseLocked(r.status, nonce, t, r.payload, r.sign_reject);
      return hexlm::Error{};
    }

    if (flag == hexlm::wire::kFlagBoot) {
      hexlm::pb::FirstAuthReq req;
      if (!req.Decode(reinterpret_cast<const uint8_t*>(payload.data()), payload.size())) {
        out.status = 400;
        return hexlm::Error{};
      }
      std::string aad, raw;
      if (!hexlm::wire::BootAad(signed_req, req.software_id, req.version_id, aad) ||
          !hexlm::crypto::HpkeOpen(x25519_priv_, hexlm::crypto::kInfoBoot, aad, req.identity_cipher,
                                   raw)) {
        out.status = 200;
        out.body = BuildRejectResponseLocked(hexlm::pb::Status::kVerifyFailed, nonce,
                                             CurrentSrvTimeLocked(), {}, true);
        return hexlm::Error{};
      }
      hexlm::pb::IdentityPlain id;
      id.Decode(reinterpret_cast<const uint8_t*>(raw.data()), raw.size());
      last_software_id_ = req.software_id;
      last_version_id_ = req.version_id;
      if (id.hard_key) {
        last_dog_id_ = id.hard_key->dog_id;
        last_dog_sig_version_ = id.hard_key->sig_version;
        std::string pub;
        const std::string& hex_pub = id.hard_key->dog_id;
        if (hex_pub.size() == 64) {
          pub.reserve(32);
          auto nib = [](char c) -> int {
            if (c >= '0' && c <= '9') return c - '0';
            if (c >= 'a' && c <= 'f') return c - 'a' + 10;
            if (c >= 'A' && c <= 'F') return c - 'A' + 10;
            return -1;
          };
          for (size_t i = 0; i < 64; i += 2) {
            pub.push_back(static_cast<char>((nib(hex_pub[i]) << 4) | nib(hex_pub[i + 1])));
          }
          const std::string msg = hexlm::crypto::DogSignedMessageV2(
              req.software_id, req.version_id, id.inner_nonce, id.reply_pub, req_ts);
          last_dog_v2_verified_ =
              (id.hard_key->sig_version == 2) &&
              hexlm::crypto::Ed25519Verify(pub, msg, id.hard_key->dog_sig);
        } else {
          last_dog_v2_verified_ = false;
        }
      }
      out.status = 200;
      out.body = BuildFirstAuthRespLocked(nonce, id.reply_pub);
      return hexlm::Error{};
    }

    if (flag == (hexlm::wire::kFlagBoot | hexlm::wire::kFlagReis)) {
      hexlm::pb::ReissueReq req;
      if (!req.Decode(reinterpret_cast<const uint8_t*>(payload.data()), payload.size())) {
        out.status = 400;
        return hexlm::Error{};
      }
      reissues_++;
      last_reissue_device_id_ = req.device_id;
      last_software_id_ = req.software_id;
      last_version_id_ = req.version_id;
      out.status = 200;
      out.body = BuildReissueRespLocked(nonce);
      return hexlm::Error{};
    }

    if (flag == hexlm::wire::kFlagPing) {
      beats_++;
      hexlm::pb::HeartbeatResp resp;
      resp.hint_flag = 0;
      if (heartbeat_refresh_grace.load() && !last_dog_id_.empty()) {
        hexlm::pb::GraceGrant grant;
        grant.software_id = last_software_id_;
        grant.version_id = last_version_id_;
        grant.chain_id = "ch-mock";
        grant.dog_id = last_dog_id_;
        grant.anchor_ms = static_cast<uint64_t>(CurrentSrvTimeLocked());
        grant.grace_window_ms = grace_ms.load();
        resp.grace_grant = hexlm::pb::Serialize(grant);
        resp.grace_grant_sig = SignGraceGrant(grant);
      }
      const std::string resp_payload = hexlm::pb::Serialize(resp);
      const int64_t t = CurrentSrvTimeLocked();
      const std::string hdr = BuildSignedRespHeader(hexlm::pb::Status::kSuccess, nonce, t, 0);
      std::string mac;
      hexlm::crypto::HmacSha256(resp_mac_key_, {hdr, resp_payload}, mac);
      out.status = 200;
      out.body = hdr + mac + resp_payload;
      return hexlm::Error{};
    }

    if (flag == 0) {
      dailies_++;
      resp_seq_++;
      hexlm::pb::DailyReq dreq;
      hexlm::pb::DailyPlain dplain;
      if (dreq.Decode(reinterpret_cast<const uint8_t*>(payload.data()), payload.size())) {
        std::string plain_req;
        if (hexlm::crypto::AesGcmOpen(c2s_key_, hexlm::crypto::SequenceIv(c2s_iv_, req_seq),
                                      signed_req, dreq.cipher, plain_req)) {
          dplain.Decode(reinterpret_cast<const uint8_t*>(plain_req.data()), plain_req.size());
        }
      }
      hexlm::pb::DailyResult res;
      if (dplain.action == hexlm::pb::Action::kAttest) {
        const int64_t t = CurrentSrvTimeLocked();
        hexlm::pb::EntitlementLease lease;
        lease.software_id = last_software_id_;
        lease.version_id = last_version_id_;
        lease.end_user_id = "eu-mock";
        lease.session_id = last_session_id_;
        lease.host_nonce =
            tamper_attest_nonce.load()
                ? std::string("wrong-nonce")
                : (dplain.attest ? dplain.attest->host_nonce : std::string());
        lease.issued_at_ms = static_cast<uint64_t>(t);
        lease.expires_at_ms =
            expire_attest_lease.load() ? static_cast<uint64_t>(t - 1'000)
                                       : static_cast<uint64_t>(t + 60'000);
        lease.rights = hexlm::pb::RightsSnapshot{};
        lease.rights->feat_codes = {"pro"};
        hexlm::pb::AttestResp att;
        att.lease = hexlm::pb::Serialize(lease);
        att.lease_sig = SignLease(lease);
        if (tamper_attest_sig.load() && !att.lease_sig.empty()) att.lease_sig[0] ^= 0x01;
        res.attest = std::move(att);
      }
      const std::string plain = hexlm::pb::Serialize(res);
      const int64_t t = CurrentSrvTimeLocked();
      const std::string hdr =
          BuildSignedRespHeader(hexlm::pb::Status::kSuccess, nonce, t, resp_seq_);
      std::string cipher;
      hexlm::crypto::AesGcmSeal(s2c_key_, hexlm::crypto::SequenceIv(s2c_iv_, resp_seq_), hdr, plain,
                                cipher);
      hexlm::pb::DailyResp daily;
      daily.cipher = std::move(cipher);
      const std::string resp_payload = hexlm::pb::Serialize(daily);
      std::string mac;
      hexlm::crypto::HmacSha256(resp_mac_key_, {hdr, resp_payload}, mac);
      out.status = 200;
      out.body = hdr + mac + resp_payload;
      return hexlm::Error{};
    }

    out.status = 400;
    return hexlm::Error{};
  }

  std::atomic<bool> fail_beats{false};
  std::atomic<bool> hang_beats{false};
  std::atomic<int> fail_reissues{0};
  std::atomic<uint64_t> heartbeat_ms{60'000};
  std::atomic<uint64_t> session_ttl_ms{180'000};
  std::atomic<uint64_t> grace_ms{0};
  std::atomic<int64_t> fixed_srv_time_ms{0};
  std::atomic<bool> emit_lease{false};
  std::atomic<bool> emit_grace_grant{false};
  std::atomic<bool> heartbeat_refresh_grace{false};
  std::atomic<bool> tamper_attest_sig{false};
  std::atomic<bool> tamper_attest_nonce{false};
  std::atomic<bool> expire_attest_lease{false};

 private:
  struct QueuedRefusal {
    hexlm::pb::Status status;
    int64_t srv_time_ms;
    hexlm::pb::RejectPayload payload;
    bool sign_reject = true;
  };

  int64_t CurrentSrvTimeLocked() const {
    const int64_t fixed = fixed_srv_time_ms.load();
    return fixed > 0 ? fixed : hexlm::LocalMs();
  }

  static void PutBe64(std::string& dst, size_t off, uint64_t v) {
    for (int i = 0; i < 8; i++) dst[off + static_cast<size_t>(i)] = static_cast<char>((v >> (56 - 8 * i)) & 0xFF);
  }

  static std::string BuildSignedRespHeader(hexlm::pb::Status status, std::string_view nonce,
                                           int64_t srv_time_ms, uint64_t seq) {
    std::string h(hexlm::wire::kSignedHeaderSize, '\0');
    h[0] = 'H';
    h[1] = 'L';
    h[2] = 'M';
    h[3] = 'X';
    h[4] = static_cast<char>(hexlm::wire::kVersion);
    h[5] = static_cast<char>(status);
    std::memcpy(h.data() + 6, nonce.data(), hexlm::wire::kNonceSize);
    PutBe64(h, 22, static_cast<uint64_t>(srv_time_ms));
    PutBe64(h, 30, seq);
    return h;
  }

  static std::string BuildResponse(hexlm::pb::Status status, std::string_view nonce,
                                   int64_t srv_time_ms, uint64_t seq, std::string_view sig,
                                   std::string_view payload) {
    std::string frame = BuildSignedRespHeader(status, nonce, srv_time_ms, seq);
    frame.append(hexlm::wire::kSignatureSize, '\0');
    if (sig.size() == hexlm::wire::kSignatureSize) {
      std::memcpy(frame.data() + hexlm::wire::kSignedHeaderSize, sig.data(), sig.size());
    }
    frame.append(payload);
    return frame;
  }

  std::string BuildRejectResponseLocked(hexlm::pb::Status status, std::string_view nonce,
                                        int64_t srv_time_ms, const hexlm::pb::RejectPayload& rej,
                                        bool sign_reject) const {
    const std::string signed_hdr = BuildSignedRespHeader(status, nonce, srv_time_ms, 0);
    hexlm::pb::RejectPayload copy = rej;
    copy.sig.clear();
    std::string payload = hexlm::pb::Serialize(copy);
    if (sign_reject) {
      const std::string sig =
          SignMessage(std::string(hexlm::crypto::kRejectPrefix) + signed_hdr + payload);
      hexlm::pb::Writer w;
      w.Bytes(hexlm::crypto::kRejectSigField, sig);
      payload += w.Data();
    }
    return BuildResponse(status, nonce, srv_time_ms, 0, "", payload);
  }

  std::string BuildEnvelopePlainLocked(int64_t t) {
    std::string session_key(32, '\0'), sign_key(32, '\0'), reissue_key(32, '\0');
    hexlm::crypto::RandomBytes(session_key.data(), session_key.size());
    hexlm::crypto::RandomBytes(sign_key.data(), sign_key.size());
    hexlm::crypto::RandomBytes(reissue_key.data(), reissue_key.size());
    hexlm::crypto::Derive(session_key, hexlm::crypto::kLabelKeyC2S, hexlm::crypto::kAeadKeySize,
                          c2s_key_);
    hexlm::crypto::Derive(session_key, hexlm::crypto::kLabelIvC2S, hexlm::crypto::kIvSize, c2s_iv_);
    hexlm::crypto::Derive(session_key, hexlm::crypto::kLabelKeyS2C, hexlm::crypto::kAeadKeySize,
                          s2c_key_);
    hexlm::crypto::Derive(session_key, hexlm::crypto::kLabelIvS2C, hexlm::crypto::kIvSize, s2c_iv_);
    hexlm::crypto::Derive(session_key, hexlm::crypto::kLabelRespMac, hexlm::crypto::kMacSize,
                          resp_mac_key_);
    resp_seq_ = 0;
    last_session_id_ = "se-" + Hex(session_key.substr(0, 6));
    last_reissue_key_ = reissue_key;

    hexlm::pb::KeyEnvelopePlain env;
    env.session_id = last_session_id_;
    env.session_key = session_key;
    env.sign_key = sign_key;
    env.new_reissue_key_id = "rk-" + Hex(reissue_key.substr(0, 6));
    env.new_reissue_key = reissue_key;
    env.grace_window_ms = grace_ms.load();
    env.heartbeat_interval_ms = heartbeat_ms.load();
    env.session_ttl_ms = session_ttl_ms.load();
    if (emit_lease.load()) {
      hexlm::pb::EntitlementLease lease;
      lease.software_id = last_software_id_;
      lease.version_id = last_version_id_;
      lease.end_user_id = "eu-mock";
      lease.session_id = last_session_id_;
      lease.issued_at_ms = static_cast<uint64_t>(t);
      lease.expires_at_ms = static_cast<uint64_t>(t + 60'000);
      env.lease = hexlm::pb::Serialize(lease);
      env.lease_sig = SignLease(lease);
    }
    if (emit_grace_grant.load() && grace_ms.load() > 0 && !last_dog_id_.empty()) {
      hexlm::pb::GraceGrant grant;
      grant.software_id = last_software_id_;
      grant.version_id = last_version_id_;
      grant.chain_id = "ch-mock";
      grant.dog_id = last_dog_id_;
      grant.anchor_ms = static_cast<uint64_t>(t);
      grant.grace_window_ms = grace_ms.load();
      env.grace_grant = hexlm::pb::Serialize(grant);
      env.grace_grant_sig = SignGraceGrant(grant);
    }
    return hexlm::pb::Serialize(env);
  }

  std::string SignBootRespLocked(std::string_view nonce, int64_t t, const std::string& sealed_env) {
    const std::string signed_hdr = BuildSignedRespHeader(hexlm::pb::Status::kSuccess, nonce, t, 0);
    hexlm::pb::FirstAuthResp resp;
    resp.key_envelope = sealed_env;
    const std::string rest = hexlm::pb::Serialize(resp);
    const std::string sig = SignMessage(signed_hdr + rest);
    hexlm::pb::Writer sig_writer;
    sig_writer.Bytes(hexlm::crypto::kSigField, sig);
    return BuildResponse(hexlm::pb::Status::kSuccess, nonce, t, 0, "", sig_writer.Data() + rest);
  }

  std::string BuildFirstAuthRespLocked(std::string_view nonce, const std::string& reply_pub) {
    const int64_t t = CurrentSrvTimeLocked();
    const std::string env_plain = BuildEnvelopePlainLocked(t);
    const std::string signed_hdr = BuildSignedRespHeader(hexlm::pb::Status::kSuccess, nonce, t, 0);
    std::string sealed_env;
    hexlm::crypto::HpkeSeal(reply_pub, hexlm::crypto::kInfoEnvelope, signed_hdr, env_plain,
                            sealed_env);
    return SignBootRespLocked(nonce, t, sealed_env);
  }

  std::string BuildReissueRespLocked(std::string_view nonce) {
    const std::string old_key = last_reissue_key_;
    const int64_t t = CurrentSrvTimeLocked();
    const std::string env_plain = BuildEnvelopePlainLocked(t);
    const std::string signed_hdr = BuildSignedRespHeader(hexlm::pb::Status::kSuccess, nonce, t, 0);
    std::string key_resp, sealed_env;
    hexlm::crypto::Derive(old_key, hexlm::crypto::kLabelReissueResp, hexlm::crypto::kAeadKeySize,
                          key_resp);
    const std::string zero_iv(hexlm::crypto::kIvSize, '\0');
    hexlm::crypto::AesGcmSeal(key_resp, zero_iv, signed_hdr, env_plain, sealed_env);
    return SignBootRespLocked(nonce, t, sealed_env);
  }

  uint8_t sign_secret_[64] = {};
  uint8_t sign_pub_[32] = {};
  std::string x25519_priv_;
  std::string version_key_;

  mutable std::mutex mu_;
  std::string c2s_key_;
  std::string c2s_iv_;
  std::string s2c_key_;
  std::string s2c_iv_;
  std::string resp_mac_key_;
  std::string last_software_id_;
  std::string last_version_id_;
  std::string last_session_id_;
  std::string last_reissue_key_;
  std::string last_reissue_device_id_;
  std::string last_dog_id_;
  uint32_t last_dog_sig_version_ = 0;
  bool last_dog_v2_verified_ = false;
  std::vector<std::string> reissue_nonces_;
  uint64_t resp_seq_ = 0;
  int beats_ = 0;
  int dailies_ = 0;
  int reissues_ = 0;
  std::map<uint8_t, std::deque<QueuedRefusal>> refusals_;
};

std::string RandomLineId() {
  std::string rnd(6, '\0');
  hexlm::crypto::RandomBytes(rnd.data(), rnd.size());
  return "Hex-sec-" + Hex(rnd);
}

bool WaitForDailyCount(const MockServerTransport& srv, int want, std::chrono::milliseconds within) {
  const auto deadline = std::chrono::steady_clock::now() + within;
  while (srv.DailyCount() < want) {
    if (std::chrono::steady_clock::now() >= deadline) return false;
    std::this_thread::sleep_for(std::chrono::milliseconds(5));
  }
  return true;
}

}  // namespace

HEXLM_TEST(SessionTtlWatchdogExpiresOnFailingAndBlackholedHeartbeats) {
  for (bool blackhole : {false, true}) {
    DirGuard dir{TempDir()};
    auto srv = std::make_shared<MockServerTransport>();
    srv->heartbeat_ms.store(80);
    srv->session_ttl_ms.store(260);
    auto store = std::make_shared<MemStore>();

    std::mutex end_mu;
    std::condition_variable end_cv;
    std::optional<hexlm::SessionEnd> ended;

    hexlm::Config cfg;
    cfg.server_url = "http://127.0.0.1:1";
    cfg.software_id = RandomLineId();
    cfg.version_id = "vr-ATvK-TH4U";
    cfg.version_key = srv->version_key();
    cfg.store_dir = dir.path;
    cfg.store = store;
    cfg.transport = srv;
    cfg.start_jitter_ms = -1;
    cfg.on_session_end = [&](const hexlm::SessionEnd& e) {
      {
        std::lock_guard<std::mutex> lock(end_mu);
        ended = e;
      }
      end_cv.notify_all();
    };

    std::unique_ptr<hexlm::Client> client;
    HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());
    HEXLM_REQUIRE(client->SignInAccount("ttl-user", "secret", {}, 5'000).ok());
    HEXLM_REQUIRE(WaitForDailyCount(*srv, 1, std::chrono::seconds(2)));

    if (blackhole) {
      srv->hang_beats.store(true);
    } else {
      srv->fail_beats.store(true);
    }

    {
      std::unique_lock<std::mutex> lock(end_mu);
      HEXLM_CHECK(end_cv.wait_for(lock, std::chrono::seconds(3), [&] { return ended.has_value(); }));
    }
    HEXLM_REQUIRE(ended.has_value());
    HEXLM_CHECK(ended->status == hexlm::pb::Status::kSessionExpired);
    HEXLM_CHECK(!ended->sign_in_required);

    hexlm::pb::DailyPlain plain;
    plain.action = hexlm::pb::Action::kVarFetch;
    plain.var_fetch = hexlm::pb::VarFetchReq{};
    hexlm::pb::DailyResult out;
    HEXLM_CHECK(client->Do(std::move(plain), out, 2'000).code == hexlm::ErrorCode::kNotSignedIn);
    HEXLM_CHECK(client->Close().ok());
  }
}

HEXLM_TEST(WallClockRollbackDoesNotSuppressHeartbeats) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  srv->heartbeat_ms.store(120);
  srv->session_ttl_ms.store(5'000);
  auto store = std::make_shared<MemStore>();
  const std::string line = RandomLineId();

  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = line;
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = srv->version_key();
  cfg.store_dir = dir.path;
  cfg.store = store;
  cfg.transport = srv;
  cfg.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());
  HEXLM_REQUIRE(client->SignInAccount("rb-beat", "secret", {}, 5'000).ok());
  HEXLM_REQUIRE(WaitForDailyCount(*srv, 1, std::chrono::seconds(2)));

  // Simulate wall clock rolling back behind the shared last-beat timestamp.
  hexlm::SharedArea area;
  HEXLM_REQUIRE(area.Open(line).ok());
  {
    hexlm::AreaLock lock;
    HEXLM_REQUIRE(area.Lock(hexlm::Ctx::WithTimeout(2'000), lock).ok());
    area.state().SetLastBeatMs(hexlm::LocalMs() + 3'600'000);
  }

  const auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(2);
  while (srv->BeatCount() < 1 && std::chrono::steady_clock::now() < deadline) {
    std::this_thread::sleep_for(std::chrono::milliseconds(10));
  }
  HEXLM_CHECK(srv->BeatCount() >= 1);

  // Failed heartbeats must not advance shared lastBeat.
  srv->fail_beats.store(true);
  {
    hexlm::AreaLock lock;
    HEXLM_REQUIRE(area.Lock(hexlm::Ctx::WithTimeout(2'000), lock).ok());
    area.state().SetLastBeatMs(0);
  }
  std::this_thread::sleep_for(std::chrono::milliseconds(250));
  {
    hexlm::AreaLock lock;
    HEXLM_REQUIRE(area.Lock(hexlm::Ctx::WithTimeout(2'000), lock).ok());
    HEXLM_CHECK(area.state().LastBeatMs() == 0);
  }
  HEXLM_CHECK(client->Close().ok());
}

HEXLM_TEST(UnauthenticatedClockSkewDoesNotMutateVerifiedAnchorAndSavePreservesExactServerTime) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  srv->grace_ms.store(3'600'000);
  auto store = std::make_shared<MemStore>();
  std::shared_ptr<hexlm::Dog> dog;
  HEXLM_REQUIRE(hexlm::NewSoftDog("ed25519", "", dog).ok());

  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = RandomLineId();
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = srv->version_key();
  cfg.store_dir = dir.path;
  cfg.store = store;
  cfg.dog = dog;
  cfg.transport = srv;
  cfg.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());
  HEXLM_REQUIRE(client->SignInDog({}, 5'000).ok());
  HEXLM_REQUIRE(WaitForDailyCount(*srv, 1, std::chrono::seconds(2)));

  // Send one verified daily request with an exact server timestamp T1, then wait offline before
  // injecting forged unauthenticated CLOCK_SKEW rejections (+24h).
  const int64_t exact_srv_time = hexlm::LocalMs() + 5'000;
  srv->fixed_srv_time_ms.store(exact_srv_time);
  {
    hexlm::pb::DailyPlain plain;
    plain.action = hexlm::pb::Action::kVarFetch;
    plain.var_fetch = hexlm::pb::VarFetchReq{};
    hexlm::pb::DailyResult out;
    HEXLM_REQUIRE(client->Do(std::move(plain), out, 5'000).ok());
  }

  const int64_t forged_srv_time = hexlm::LocalMs() + 86'400'000;
  srv->QueueRefusal(0, hexlm::pb::Status::kClockSkew, forged_srv_time, {}, false);
  srv->QueueRefusal(0, hexlm::pb::Status::kClockSkew, forged_srv_time, {}, false);
  {
    hexlm::pb::DailyPlain plain;
    plain.action = hexlm::pb::Action::kVarFetch;
    plain.var_fetch = hexlm::pb::VarFetchReq{};
    hexlm::pb::DailyResult out;
    const hexlm::Error err = client->Do(std::move(plain), out, 5'000);
    HEXLM_CHECK(err.code == hexlm::ErrorCode::kRefused &&
                err.status == hexlm::pb::Status::kClockSkew);
  }

  // Let local wall clock advance offline before Close forces SaveAnchorsLocked(true).
  std::this_thread::sleep_for(std::chrono::milliseconds(60));
  HEXLM_REQUIRE(client->Close().ok());

  const auto saved = store->ReadRecord();
  HEXLM_REQUIRE(saved.has_value());
  // Anchor must equal the exact verified server timestamp T1 (neither forged +24h nor synthesized).
  HEXLM_CHECK(saved->anchor_ms == exact_srv_time);
  HEXLM_CHECK(saved->offset_ms < 60'000);

  // A fresh client with no verified server timestamp observed must not overwrite record.anchor_ms
  // when Close() calls SaveAnchorsLocked(true).
  {
    hexlm::Config fresh_cfg;
    fresh_cfg.server_url = "http://127.0.0.1:1";
    fresh_cfg.software_id = RandomLineId();
    fresh_cfg.version_id = "vr-ATvK-TH4U";
    fresh_cfg.version_key = srv->version_key();
    fresh_cfg.store_dir = dir.path;
    fresh_cfg.store = store;
    fresh_cfg.dog = dog;
    fresh_cfg.transport = srv;
    fresh_cfg.start_jitter_ms = -1;
    std::unique_ptr<hexlm::Client> fresh;
    HEXLM_REQUIRE(hexlm::Client::Create(std::move(fresh_cfg), fresh).ok());
    HEXLM_REQUIRE(fresh->Close().ok());
    const auto intact = store->ReadRecord();
    HEXLM_REQUIRE(intact.has_value());
    HEXLM_CHECK(intact->anchor_ms == exact_srv_time);
  }
}

HEXLM_TEST(NextFailsClosedWhenAdoptedSessionPastTtl) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  srv->heartbeat_ms.store(60'000);
  srv->session_ttl_ms.store(200);
  auto store = std::make_shared<MemStore>();
  const std::string line = RandomLineId();

  hexlm::Config cfg1;
  cfg1.server_url = "http://127.0.0.1:1";
  cfg1.software_id = line;
  cfg1.version_id = "vr-ATvK-TH4U";
  cfg1.version_key = srv->version_key();
  cfg1.store_dir = dir.path;
  cfg1.store = store;
  cfg1.transport = srv;
  cfg1.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> c1;
  HEXLM_REQUIRE(hexlm::Client::Create(cfg1, c1).ok());
  HEXLM_REQUIRE(c1->SignInAccount("ttl-next", "secret", {}, 5'000).ok());
  HEXLM_REQUIRE(WaitForDailyCount(*srv, 1, std::chrono::seconds(2)));

  // Backdate the shared last-beat timestamp beyond the clamped 1000ms session_ttl_ms before a
  // second instance adopts through Next().
  hexlm::SharedArea area;
  HEXLM_REQUIRE(area.Open(line).ok());
  {
    hexlm::AreaLock lock;
    HEXLM_REQUIRE(area.Lock(hexlm::Ctx::WithTimeout(2'000), lock).ok());
    area.state().SetLastBeatMs(hexlm::LocalMs() - 2'500);
  }

  std::mutex end_mu;
  std::condition_variable end_cv;
  std::optional<hexlm::SessionEnd> ended;
  hexlm::Config cfg2 = cfg1;
  cfg2.on_session_end = [&](const hexlm::SessionEnd& e) {
    {
      std::lock_guard<std::mutex> lock(end_mu);
      ended = e;
    }
    end_cv.notify_all();
  };

  const int dailies_before = srv->DailyCount();
  std::unique_ptr<hexlm::Client> c2;
  HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg2), c2).ok());

  hexlm::pb::DailyPlain plain;
  plain.action = hexlm::pb::Action::kVarFetch;
  plain.var_fetch = hexlm::pb::VarFetchReq{};
  hexlm::pb::DailyResult out;
  const hexlm::Error err = c2->Do(std::move(plain), out, 2'000);
  HEXLM_CHECK((err.code == hexlm::ErrorCode::kRefused &&
               err.status == hexlm::pb::Status::kSessionExpired) ||
              err.code == hexlm::ErrorCode::kNotSignedIn);
  HEXLM_CHECK(srv->DailyCount() == dailies_before);

  {
    std::unique_lock<std::mutex> lock(end_mu);
    HEXLM_CHECK(end_cv.wait_for(lock, std::chrono::seconds(2), [&] { return ended.has_value(); }));
  }
  HEXLM_REQUIRE(ended.has_value());
  HEXLM_CHECK(ended->status == hexlm::pb::Status::kSessionExpired);

  HEXLM_CHECK(c2->Close().ok());
  HEXLM_CHECK(c1->Close().ok());
}

HEXLM_TEST(OfflineGraceHardening) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  srv->grace_ms.store(3'600'000);
  auto store = std::make_shared<MemStore>();
  std::shared_ptr<hexlm::Dog> soft_dog;
  HEXLM_REQUIRE(hexlm::NewSoftDog("ed25519", "", soft_dog).ok());
  auto dog = std::make_shared<FlakyDog>(soft_dog);
  const std::string line = RandomLineId();

  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = line;
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = srv->version_key();
  cfg.store_dir = dir.path;
  cfg.store = store;
  cfg.dog = dog;
  cfg.transport = srv;
  cfg.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(cfg, client).ok());
  HEXLM_REQUIRE(client->SignInDog({}, 5'000).ok());

  auto edit = [&](auto fn) {
    auto rec = store->ReadRecord();
    HEXLM_REQUIRE(rec.has_value());
    fn(*rec);
    store->WriteRecord(*rec);
  };

  // Same-millisecond calls (now == local_ms) must not false-trigger rollback.
  for (int i = 0; i < 5; i++) {
    hexlm::Grace grace;
    HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
    HEXLM_CHECK(grace.allowed && !grace.rolled_back);
  }

  // Unplugged dongle (Sign fails) must fail closed.
  dog->fail.store(true);
  {
    hexlm::Grace grace;
    HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
    HEXLM_CHECK(!grace.allowed && !grace.rolled_back);
  }
  dog->fail.store(false);

  // Corrupt dog signature must fail closed.
  dog->corrupt.store(true);
  {
    hexlm::Grace grace;
    HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
    HEXLM_CHECK(!grace.allowed && !grace.rolled_back);
  }
  dog->corrupt.store(false);

  // Client without a configured dog must fail closed.
  {
    hexlm::Config no_dog_cfg = cfg;
    no_dog_cfg.dog.reset();
    std::unique_ptr<hexlm::Client> no_dog;
    HEXLM_REQUIRE(hexlm::Client::Create(std::move(no_dog_cfg), no_dog).ok());
    hexlm::Grace grace;
    HEXLM_REQUIRE(no_dog->Offline(grace, 2'000).ok());
    HEXLM_CHECK(!grace.allowed && !grace.rolled_back);
    HEXLM_CHECK(no_dog->Close().ok());
  }

  // Non-hard_key identity must be rejected even if grace_ms > 0.
  edit([](hexlm::ChainRecord& r) { r.kind = "account"; });
  {
    hexlm::Grace grace;
    HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
    HEXLM_CHECK(!grace.allowed && !grace.rolled_back);
  }
  edit([](hexlm::ChainRecord& r) { r.kind = "hard_key"; });

  // Overflowing uint64_t grace_ms values must be rejected cleanly without UB.
  for (uint64_t huge : {std::numeric_limits<uint64_t>::max(),
                        static_cast<uint64_t>(std::numeric_limits<int64_t>::max())}) {
    edit([huge](hexlm::ChainRecord& r) { r.grace_ms = huge; });
    hexlm::Grace grace;
    HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
    HEXLM_CHECK(!grace.allowed && !grace.rolled_back);
  }
  edit([](hexlm::ChainRecord& r) { r.grace_ms = 3'600'000; });

  // Sticky rollback persists rolled_back=true and grace_ms=0 and survives clock advance.
  edit([](hexlm::ChainRecord& r) { r.local_ms = hexlm::LocalMs() + 60'000; });
  {
    hexlm::Grace grace;
    HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
    HEXLM_CHECK(!grace.allowed && grace.rolled_back);
  }
  {
    const auto persisted = store->ReadRecord();
    HEXLM_REQUIRE(persisted.has_value());
    HEXLM_CHECK(persisted->rolled_back && persisted->grace_ms == 0);
  }
  // Simulate user advancing wall clock past local_ms; sticky rollback must still hold.
  edit([](hexlm::ChainRecord& r) { r.local_ms = hexlm::LocalMs() - 60'000; });
  {
    hexlm::Grace grace;
    HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
    HEXLM_CHECK(!grace.allowed && grace.rolled_back);
  }

  // Fresh online SignInDog resets rolled_back and restores offline grace.
  HEXLM_REQUIRE(client->SignInDog({}, 5'000).ok());
  {
    hexlm::Grace grace;
    HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
    HEXLM_CHECK(grace.allowed && !grace.rolled_back);
  }
  HEXLM_CHECK(client->Close().ok());
}

HEXLM_TEST(DefaultDirUsesKnownFolderInsteadOfLocalAppDataEnv) {
  wchar_t* saved = nullptr;
  size_t saved_len = 0;
  const bool had_env = _wdupenv_s(&saved, &saved_len, L"LOCALAPPDATA") == 0 && saved != nullptr;
  struct EnvRestore {
    bool had;
    wchar_t* value;
    ~EnvRestore() {
      if (had) {
        _wputenv_s(L"LOCALAPPDATA", value);
        free(value);
      } else {
        _wputenv_s(L"LOCALAPPDATA", L"");
      }
    }
  } restore{had_env, saved};

  _wputenv_s(L"LOCALAPPDATA", L"C:\\hexlm-env-poison-dir");
  std::filesystem::path dir;
  HEXLM_REQUIRE(hexlm::DefaultDir("Hex-5d6e-7f80", dir).ok());
  HEXLM_CHECK(dir.native().find(L"hexlm-env-poison-dir") == std::wstring::npos);
  HEXLM_CHECK(dir.filename() == L"Hex-5d6e-7f80");
}

HEXLM_TEST(RejectPayloadValidatesAgreementAndRedirectUrls) {
  class RejectUrlTransport final : public hexlm::Transport {
   public:
    RejectUrlTransport() {
      uint8_t seed[32] = {11, 12, 13};
      hexlm_monocypher::crypto_ed25519_key_pair(sign_secret_, sign_pub_, seed);
    }

    std::string sign_public() const {
      return std::string(reinterpret_cast<const char*>(sign_pub_), sizeof sign_pub_);
    }

    hexlm::pb::Status status = hexlm::pb::Status::kHumanCheckFailed;
    hexlm::pb::RejectPayload reject;

    hexlm::Error Send(std::string_view, std::string_view, std::string_view, std::string_view body,
                      const hexlm::Ctx&, hexlm::HttpResponse& out,
                      const hexlm::BodySink&) override {
      std::string frame(hexlm::wire::kHeaderSize, '\0');
      frame[0] = 'H';
      frame[1] = 'L';
      frame[2] = 'M';
      frame[3] = 'X';
      frame[4] = static_cast<char>(hexlm::wire::kVersion);
      frame[5] = static_cast<char>(status);
      if (body.size() >= 30) {
        frame.replace(6, hexlm::wire::kNonceSize, body.substr(14, hexlm::wire::kNonceSize));
      }
      hexlm::pb::RejectPayload copy = reject;
      copy.sig.clear();
      std::string payload = hexlm::pb::Serialize(copy);
      const std::string signed_hdr = frame.substr(0, hexlm::wire::kSignedHeaderSize);
      const std::string to_sign =
          std::string(hexlm::crypto::kRejectPrefix) + signed_hdr + payload;
      uint8_t sig[64] = {};
      hexlm_monocypher::crypto_ed25519_sign(
          sig, sign_secret_, reinterpret_cast<const uint8_t*>(to_sign.data()), to_sign.size());
      hexlm::pb::Writer w;
      w.Bytes(hexlm::crypto::kRejectSigField,
              std::string(reinterpret_cast<const char*>(sig), sizeof sig));
      frame += payload + w.Data();
      out.status = 200;
      out.body = std::move(frame);
      return hexlm::Error{};
    }

   private:
    uint8_t sign_secret_[64] = {};
    uint8_t sign_pub_[32] = {};
  };

  auto transport = std::make_shared<RejectUrlTransport>();
  uint8_t x25519_priv[32] = {5}, x25519_pub[32] = {};
  hexlm_monocypher::crypto_x25519_public_key(x25519_pub, x25519_priv);
  std::string raw_key = transport->sign_public();
  raw_key.append(reinterpret_cast<char*>(x25519_pub), 32);

  DirGuard dir{TempDir()};
  hexlm::Config cfg;
  cfg.server_url = "https://lm.example.com";
  cfg.software_id = RandomLineId();
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = "hlmv1:" + hexlm::util::Base64Encode(raw_key);
  cfg.store_dir = dir.path;
  cfg.transport = transport;
  cfg.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());

  // Unsafe agreement_url values on human check and code-sent rejections must fail closed.
  for (const std::string& bad_url :
       {std::string("javascript:alert(1)"), std::string("file:///C:/Windows/calc.exe"),
        std::string("http://evil.example.com/terms"),
        std::string("https://example.com/terms\r\nX-Inject: 1"),
        std::string("https://example.com/terms") + '\0' + "x"}) {
    transport->status = hexlm::pb::Status::kHumanCheckFailed;
    transport->reject = hexlm::pb::RejectPayload{};
    transport->reject.human_id = "q1";
    transport->reject.agreement_url = bad_url;
    hexlm::CodeSent sent;
    HEXLM_CHECK(client->RequestSignUpCode("u@example.com", {}, sent, 2'000).code ==
                hexlm::ErrorCode::kBadResponse);

    transport->status = hexlm::pb::Status::kVerifyCodeSent;
    HEXLM_CHECK(client->RequestSignUpCode("u@example.com", {"q1", "ok"}, sent, 2'000).code ==
                hexlm::ErrorCode::kBadResponse);
  }

  // Loopback http agreement_url and https agreement_url are permitted.
  for (const char* ok_url : {"https://example.com/terms", "http://127.0.0.1:8080/terms",
                             "http://localhost:8080/terms", ""}) {
    transport->status = hexlm::pb::Status::kVerifyCodeSent;
    transport->reject = hexlm::pb::RejectPayload{};
    transport->reject.agreement_url = ok_url;
    hexlm::CodeSent sent;
    HEXLM_CHECK(client->RequestSignUpCode("u@example.com", {"q1", "ok"}, sent, 2'000).ok());
    HEXLM_CHECK(sent.agreement_url == ok_url);
  }

  // Unsafe OAuth redirect_uri values on status 27 must be rejected before invoking show().
  for (const std::string& bad_redirect :
       {std::string(""), std::string("javascript:alert(1)"), std::string("file:///C:/calc.exe"),
        std::string("http://evil.example.com/cb"), std::string("https://lm.example/cb\nfoo")}) {
    transport->status = hexlm::pb::Status::kAuthPending;
    transport->reject = hexlm::pb::RejectPayload{};
    transport->reject.issuer = hexlm::kProviderWechat;
    transport->reject.app_id = "app-1";
    transport->reject.auth_ticket = "t-1";
    transport->reject.state = "s-1";
    transport->reject.redirect_uri = bad_redirect;
    bool shown = false;
    hexlm::OAuthHandlers h;
    h.show = [&](const hexlm::OAuthPrompt&) { shown = true; };
    HEXLM_CHECK(client->SignInOAuth(hexlm::kProviderWechat, h, {}, 2'000).code ==
                hexlm::ErrorCode::kBadResponse);
    HEXLM_CHECK(!shown);
  }
  HEXLM_CHECK(client->Close().ok());
}

HEXLM_TEST(IsolateSessionPreventsCrossClientSharedMemory) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  auto store1 = std::make_shared<MemStore>();
  auto store2 = std::make_shared<MemStore>();
  const std::string line = RandomLineId();

  hexlm::Config cfg1;
  cfg1.server_url = "http://127.0.0.1:1";
  cfg1.software_id = line;
  cfg1.version_id = "vr-ATvK-TH4U";
  cfg1.version_key = srv->version_key();
  cfg1.store_dir = dir.path;
  cfg1.store = store1;
  cfg1.transport = srv;
  cfg1.start_jitter_ms = -1;
  cfg1.isolate_session = true;

  hexlm::Config cfg2 = cfg1;
  cfg2.store = store2;

  std::unique_ptr<hexlm::Client> c1, c2;
  HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg1), c1).ok());
  HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg2), c2).ok());
  HEXLM_REQUIRE(c1->SignInAccount("iso-user", "secret", {}, 5'000).ok());

  // c2 has isolate_session=true and an empty store: it must not see c1's session.
  HEXLM_CHECK(c2->Resume(2'000).code == hexlm::ErrorCode::kSignInRequired);
  HEXLM_CHECK(c2->Close().ok());
  HEXLM_CHECK(c1->Close().ok());
}

HEXLM_TEST(ResumeVerifiesAdoptedSessionOnline) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  auto store = std::make_shared<MemStore>();
  const std::string line = RandomLineId();

  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = line;
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = srv->version_key();
  cfg.store_dir = dir.path;
  cfg.store = store;
  cfg.transport = srv;
  cfg.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> c1, c2, c3;
  HEXLM_REQUIRE(hexlm::Client::Create(cfg, c1).ok());
  HEXLM_REQUIRE(c1->SignInAccount("adopt-user", "secret", {}, 5'000).ok());

  // 1. Live heartbeat succeeds -> Resume() adopts the shared session and proves it online.
  const int beats_before = srv->BeatCount();
  HEXLM_REQUIRE(hexlm::Client::Create(cfg, c2).ok());
  HEXLM_REQUIRE(c2->Resume(5'000).ok());
  HEXLM_CHECK(srv->BeatCount() > beats_before);
  HEXLM_CHECK(srv->ReissueCount() == 0);

  // 2. Network down -> Resume() must fail closed rather than returning OK offline.
  srv->fail_beats.store(true);
  HEXLM_REQUIRE(hexlm::Client::Create(cfg, c3).ok());
  HEXLM_CHECK(c3->Resume(5'000).code == hexlm::ErrorCode::kNetwork);
  srv->fail_beats.store(false);

  // 3. Server rejects adopted heartbeat (e.g. forged/expired session) -> falls through to Reissue.
  srv->QueueRefusal(hexlm::wire::kFlagPing, hexlm::pb::Status::kSessionExpired);
  HEXLM_REQUIRE(c3->Resume(5'000).ok());
  HEXLM_CHECK(srv->ReissueCount() == 1);

  HEXLM_CHECK(c3->Close().ok());
  HEXLM_CHECK(c2->Close().ok());
  HEXLM_CHECK(c1->Close().ok());
}

HEXLM_TEST(AttestAndCachedLeaseVerification) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  srv->emit_lease.store(true);
  auto store = std::make_shared<MemStore>();

  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = RandomLineId();
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = srv->version_key();
  cfg.store_dir = dir.path;
  cfg.store = store;
  cfg.transport = srv;
  cfg.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());
  HEXLM_REQUIRE(client->SignInAccount("lease-user", "secret", {}, 5'000).ok());

  // Bootstrap lease cached on Client.
  const auto cached = client->Lease();
  HEXLM_REQUIRE(cached.has_value());
  HEXLM_CHECK(!cached->lease.empty() && cached->lease_sig.size() == 64);

  // Live Attest binds host_nonce and verifies Ed25519 signature + expiry.
  hexlm::AttestResult att;
  const std::string nonce = "host-nonce-1234";
  HEXLM_REQUIRE(client->Attest(nonce, att, 5'000).ok());
  HEXLM_CHECK(att.parsed.host_nonce == nonce);
  HEXLM_CHECK(att.parsed.rights && att.parsed.rights->feat_codes.size() == 1 &&
              att.parsed.rights->feat_codes[0] == "pro");

  // Tampered signature, wrong nonce, and expired lease all fail closed with kBadResponse.
  srv->tamper_attest_sig.store(true);
  HEXLM_CHECK(client->Attest(nonce, att, 5'000).code == hexlm::ErrorCode::kBadResponse);
  srv->tamper_attest_sig.store(false);

  srv->tamper_attest_nonce.store(true);
  HEXLM_CHECK(client->Attest(nonce, att, 5'000).code == hexlm::ErrorCode::kBadResponse);
  srv->tamper_attest_nonce.store(false);

  srv->expire_attest_lease.store(true);
  HEXLM_CHECK(client->Attest(nonce, att, 5'000).code == hexlm::ErrorCode::kBadResponse);
  srv->expire_attest_lease.store(false);

  HEXLM_CHECK(client->Close().ok());
}

HEXLM_TEST(OfflineVerifiesSignedGraceGrantAndRejectsTampering) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  srv->grace_ms.store(3'600'000);
  srv->emit_grace_grant.store(true);
  auto store = std::make_shared<MemStore>();
  std::shared_ptr<hexlm::Dog> dog;
  HEXLM_REQUIRE(hexlm::NewSoftDog("ed25519", "", dog).ok());

  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = RandomLineId();
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = srv->version_key();
  cfg.store_dir = dir.path;
  cfg.store = store;
  cfg.dog = dog;
  cfg.transport = srv;
  cfg.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(cfg, client).ok());
  HEXLM_REQUIRE(client->SignInDog({}, 5'000).ok());

  const auto initial = store->ReadRecord();
  HEXLM_REQUIRE(initial.has_value());
  HEXLM_REQUIRE(!initial->grace_grant.empty() && initial->grace_grant_sig.size() == 64);

  // Valid signed GraceGrant allows offline grace.
  hexlm::Grace grace;
  HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
  HEXLM_CHECK(grace.allowed && !grace.rolled_back);
  const int64_t signed_until = grace.until_ms;

  // Tampering untrusted JSON grace_ms/anchor_ms cannot extend the signed GraceGrant window.
  {
    auto rec = store->ReadRecord();
    HEXLM_REQUIRE(rec.has_value());
    rec->grace_ms = 86'400'000ULL * 365;
    rec->anchor_ms += 86'400'000;
    store->WriteRecord(*rec);
  }
  HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
  HEXLM_CHECK(grace.allowed && grace.until_ms == signed_until);

  // Corrupting grace_grant_sig fails closed (allowed == false).
  {
    auto rec = store->ReadRecord();
    HEXLM_REQUIRE(rec.has_value());
    rec->grace_grant_sig[0] ^= 0x01;
    store->WriteRecord(*rec);
  }
  HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
  HEXLM_CHECK(!grace.allowed);

  // A GraceGrant signed for another dog_id fails closed.
  {
    auto rec = store->ReadRecord();
    HEXLM_REQUIRE(rec.has_value());
    hexlm::pb::GraceGrant wrong_dog;
    HEXLM_REQUIRE(hexlm::pb::Parse(wrong_dog, rec->grace_grant));
    wrong_dog.dog_id = std::string(64, 'a');
    rec->grace_grant = hexlm::pb::Serialize(wrong_dog);
    rec->grace_grant_sig = srv->SignGraceGrant(wrong_dog);
    store->WriteRecord(*rec);
  }
  HEXLM_REQUIRE(client->Offline(grace, 2'000).ok());
  HEXLM_CHECK(!grace.allowed);

  // HeartbeatResp carrying a refreshed signed GraceGrant updates the stored grant.
  srv->heartbeat_refresh_grace.store(true);
  const int64_t refreshed_time = hexlm::LocalMs() + 120'000;
  srv->fixed_srv_time_ms.store(refreshed_time);
  std::unique_ptr<hexlm::Client> adopter;
  HEXLM_REQUIRE(hexlm::Client::Create(cfg, adopter).ok());
  HEXLM_REQUIRE(adopter->Resume(5'000).ok());
  {
    const auto updated = store->ReadRecord();
    HEXLM_REQUIRE(updated.has_value());
    hexlm::pb::GraceGrant parsed;
    HEXLM_REQUIRE(hexlm::pb::Parse(parsed, updated->grace_grant));
    HEXLM_CHECK(static_cast<int64_t>(parsed.anchor_ms) == refreshed_time);
    HEXLM_CHECK(hexlm::crypto::VerifyGraceGrant(
        [&] {
          hexlm::crypto::VersionKey vk;
          hexlm::crypto::ParsePublicKey(srv->version_key(), vk);
          return vk.sign_public;
        }(),
        updated->grace_grant, updated->grace_grant_sig));
  }
  HEXLM_CHECK(adopter->Close().ok());
  HEXLM_CHECK(client->Close().ok());
}

HEXLM_TEST(HttpsByDefaultAndPinModeValidation) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();

  auto make_cfg = [&](const std::string& url) {
    hexlm::Config cfg;
    cfg.server_url = url;
    cfg.software_id = RandomLineId();
    cfg.version_id = "vr-ATvK-TH4U";
    cfg.version_key = srv->version_key();
    cfg.store_dir = dir.path;
    cfg.transport = srv;
    cfg.start_jitter_ms = -1;
    return cfg;
  };

  // Non-loopback plain http:// is refused by default.
  std::unique_ptr<hexlm::Client> client;
  HEXLM_CHECK(hexlm::Client::Create(make_cfg("http://lm.example.com"), client).code ==
              hexlm::ErrorCode::kInvalidArgument);

  // Explicit allow_insecure_http permits non-loopback http://.
  {
    hexlm::Config cfg = make_cfg("http://lm.example.com");
    cfg.allow_insecure_http = true;
    HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());
    HEXLM_CHECK(client->Close().ok());
  }

  // Loopback http:// hosts are always allowed.
  for (const char* ok_url : {"http://127.0.0.1:8080", "http://localhost:8080", "http://[::1]:8080",
                             "https://lm.example.com"}) {
    HEXLM_REQUIRE(hexlm::Client::Create(make_cfg(ok_url), client).ok());
    HEXLM_CHECK(client->Close().ok());
  }

  // Invalid pin_mode is rejected.
  {
    hexlm::Config cfg = make_cfg("https://lm.example.com");
    cfg.pin_mode = "bogus";
    HEXLM_CHECK(hexlm::Client::Create(std::move(cfg), client).code ==
                hexlm::ErrorCode::kInvalidArgument);
  }
}

HEXLM_TEST(UnauthenticatedDestructiveRejectionsAreRefused) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  auto store = std::make_shared<MemStore>();
  const std::string line = RandomLineId();

  std::atomic<int> ended_count{0};
  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = line;
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = srv->version_key();
  cfg.store_dir = dir.path;
  cfg.store = store;
  cfg.transport = srv;
  cfg.start_jitter_ms = -1;
  cfg.on_session_end = [&](const hexlm::SessionEnd&) { ended_count.fetch_add(1); };

  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(cfg, client).ok());
  HEXLM_REQUIRE(client->SignInAccount("auth-rej", "secret", {}, 5'000).ok());

  // 1. Unsigned forged status 29 (SESSION_KICKED) on Daily must NOT end session.
  srv->QueueRefusal(0, hexlm::pb::Status::kSessionKicked, 0, {}, false);
  {
    hexlm::pb::DailyPlain plain;
    plain.action = hexlm::pb::Action::kVarFetch;
    plain.var_fetch = hexlm::pb::VarFetchReq{};
    hexlm::pb::DailyResult out;
    HEXLM_CHECK(client->Do(std::move(plain), out, 2'000).code == hexlm::ErrorCode::kBadResponse);
    HEXLM_CHECK(ended_count.load() == 0);
  }

  // 2. Signed status 29 DOES end the session.
  srv->QueueRefusal(0, hexlm::pb::Status::kSessionKicked, 0, {}, true);
  {
    hexlm::pb::DailyPlain plain;
    plain.action = hexlm::pb::Action::kVarFetch;
    plain.var_fetch = hexlm::pb::VarFetchReq{};
    hexlm::pb::DailyResult out;
    const hexlm::Error err = client->Do(std::move(plain), out, 2'000);
    HEXLM_CHECK(err.code == hexlm::ErrorCode::kRefused &&
                err.status == hexlm::pb::Status::kSessionKicked);
    HEXLM_CHECK(ended_count.load() == 1);
  }

  // 3. Unsigned forged status 23 (REISSUE_KEY_INVALID) must NOT delete chain.bin.
  HEXLM_REQUIRE(store->ReadRecord().has_value());
  srv->QueueRefusal(hexlm::wire::kFlagBoot | hexlm::wire::kFlagReis,
                    hexlm::pb::Status::kReissueKeyInvalid, 0, {}, false);
  HEXLM_CHECK(client->Resume(2'000).code == hexlm::ErrorCode::kBadResponse);
  HEXLM_CHECK(store->ReadRecord().has_value());

  // 4. Signed status 23 DOES delete chain.bin and returns kSignInRequired.
  srv->QueueRefusal(hexlm::wire::kFlagBoot | hexlm::wire::kFlagReis,
                    hexlm::pb::Status::kReissueKeyInvalid, 0, {}, true);
  HEXLM_CHECK(client->Resume(2'000).code == hexlm::ErrorCode::kSignInRequired);
  HEXLM_CHECK(!store->ReadRecord().has_value());

  // 5. Unsigned forged status 27 (AUTH_PENDING) must NOT invoke OAuth show().
  hexlm::pb::RejectPayload oauth_rej;
  oauth_rej.issuer = hexlm::kProviderWechat;
  oauth_rej.app_id = "app-1";
  oauth_rej.auth_ticket = "t-forged";
  oauth_rej.state = "s-forged";
  oauth_rej.redirect_uri = "https://lm.example.com/cb";
  srv->QueueRefusal(hexlm::wire::kFlagBoot, hexlm::pb::Status::kAuthPending, 0, oauth_rej, false);
  bool shown = false;
  hexlm::OAuthHandlers h;
  h.show = [&](const hexlm::OAuthPrompt&) { shown = true; };
  HEXLM_CHECK(client->SignInOAuth(hexlm::kProviderWechat, h, {}, 2'000).code ==
              hexlm::ErrorCode::kBadResponse);
  HEXLM_CHECK(!shown);

  // 6. allow_unauthenticated_rejects=true permits legacy unsigned status 23 to clear chain.
  {
    hexlm::Config legacy_cfg = cfg;
    legacy_cfg.allow_unauthenticated_rejects = true;
    legacy_cfg.isolate_session = true;
    auto legacy_store = std::make_shared<MemStore>();
    legacy_cfg.store = legacy_store;
    std::unique_ptr<hexlm::Client> legacy;
    HEXLM_REQUIRE(hexlm::Client::Create(std::move(legacy_cfg), legacy).ok());
    HEXLM_REQUIRE(legacy->SignInAccount("legacy-rej", "secret", {}, 5'000).ok());
    HEXLM_REQUIRE(legacy->Close().ok());

    hexlm::Config legacy_cfg2 = cfg;
    legacy_cfg2.allow_unauthenticated_rejects = true;
    legacy_cfg2.isolate_session = true;
    legacy_cfg2.store = legacy_store;
    std::unique_ptr<hexlm::Client> legacy2;
    HEXLM_REQUIRE(hexlm::Client::Create(std::move(legacy_cfg2), legacy2).ok());
    srv->QueueRefusal(hexlm::wire::kFlagBoot | hexlm::wire::kFlagReis,
                      hexlm::pb::Status::kReissueKeyInvalid, 0, {}, false);
    HEXLM_CHECK(legacy2->Resume(2'000).code == hexlm::ErrorCode::kSignInRequired);
    HEXLM_CHECK(!legacy_store->ReadRecord().has_value());
    HEXLM_CHECK(legacy2->Close().ok());
  }

  HEXLM_CHECK(client->Close().ok());
}

HEXLM_TEST(ReissuePersistsPendingNonceAndSendsDeviceId) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  auto store = std::make_shared<MemStore>();
  const std::string line = RandomLineId();

  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = line;
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = srv->version_key();
  cfg.device_id = "dev-fixed-p14";
  cfg.store_dir = dir.path;
  cfg.store = store;
  cfg.transport = srv;
  cfg.start_jitter_ms = -1;

  // Sign in, then close so shared session ends while chain stays stored.
  {
    std::unique_ptr<hexlm::Client> c1;
    HEXLM_REQUIRE(hexlm::Client::Create(cfg, c1).ok());
    HEXLM_REQUIRE(c1->SignInAccount("reissue-user", "secret", {}, 5'000).ok());
    HEXLM_CHECK(c1->Close().ok());
  }

  // Force all network tries of the first Resume() to fail; pending nonce must be persisted.
  srv->fail_reissues.store(100);
  {
    std::unique_ptr<hexlm::Client> c2;
    HEXLM_REQUIRE(hexlm::Client::Create(cfg, c2).ok());
    const hexlm::Error first_err = c2->Resume(1'500);
    HEXLM_CHECK(first_err.code == hexlm::ErrorCode::kNetwork ||
                first_err.code == hexlm::ErrorCode::kCancelled);
    HEXLM_CHECK(c2->Close().ok());
  }
  const auto mid = store->ReadRecord();
  HEXLM_REQUIRE(mid.has_value());
  HEXLM_CHECK(mid->pending_reissue_key_id == mid->key_id);
  HEXLM_CHECK(mid->pending_reissue_nonce.size() == hexlm::wire::kNonceSize);
  const std::string persisted_nonce = mid->pending_reissue_nonce;

  // Next Resume() in a brand-new Client must reuse the exact persisted nonce and send device_id.
  srv->fail_reissues.store(0);
  {
    std::unique_ptr<hexlm::Client> c3;
    HEXLM_REQUIRE(hexlm::Client::Create(cfg, c3).ok());
    HEXLM_REQUIRE(c3->Resume(5'000).ok());
    HEXLM_CHECK(srv->LastReissueDeviceId() == "dev-fixed-p14");
    const auto nonces = srv->ReissueNonces();
    HEXLM_REQUIRE(nonces.size() >= 2);
    for (const std::string& n : nonces) {
      HEXLM_CHECK(n == persisted_nonce);
    }
    // Successful PublishLocked clears pending_reissue_* fields.
    const auto after = store->ReadRecord();
    HEXLM_REQUIRE(after.has_value());
    HEXLM_CHECK(after->pending_reissue_key_id.empty());
    HEXLM_CHECK(after->pending_reissue_nonce.empty());
    HEXLM_CHECK(c3->Close().ok());
  }
}

HEXLM_TEST(HardKeyFirstAuthUsesDogSignedMessageV2) {
  DirGuard dir{TempDir()};
  auto srv = std::make_shared<MockServerTransport>();
  auto store = std::make_shared<MemStore>();
  std::shared_ptr<hexlm::Dog> dog;
  HEXLM_REQUIRE(hexlm::NewSoftDog("ed25519", "", dog).ok());

  hexlm::Config cfg;
  cfg.server_url = "http://127.0.0.1:1";
  cfg.software_id = RandomLineId();
  cfg.version_id = "vr-ATvK-TH4U";
  cfg.version_key = srv->version_key();
  cfg.store_dir = dir.path;
  cfg.store = store;
  cfg.dog = dog;
  cfg.transport = srv;
  cfg.start_jitter_ms = -1;

  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());
  HEXLM_REQUIRE(client->SignInDog({}, 5'000).ok());
  HEXLM_CHECK(srv->LastDogSigVersion() == 2);
  HEXLM_CHECK(srv->LastDogV2Verified());
  HEXLM_CHECK(client->Close().ok());
}

HEXLM_TEST(VerifyReleaseEnforcesManifestV2FreshnessEpochAndHttps) {
  uint8_t seed[32] = {19};
  uint8_t secret[64], pub[32];
  hexlm_monocypher::crypto_ed25519_key_pair(secret, pub, seed);
  const std::string pub_b64 = hexlm::util::Base64Encode(std::string(reinterpret_cast<char*>(pub), 32));

  auto make_client = [&](int64_t min_epoch, DirGuard& dir, std::unique_ptr<hexlm::Client>& out_client) {
    hexlm::Config cfg;
    cfg.server_url = "http://127.0.0.1:1";
    cfg.software_id = "Hex-5d6e-7f80";
    cfg.version_id = "vr-ATvK-TH4U";
    cfg.version_key = "hlmv1:" + hexlm::util::Base64Encode(std::string(64, '\x11'));
    cfg.platform = "windows";
    cfg.version_code = 10;
    cfg.code_sign_key = pub_b64;
    cfg.min_manifest_epoch = min_epoch;
    cfg.store_dir = dir.path;
    cfg.isolate_session = true;
    cfg.start_jitter_ms = -1;
    HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), out_client).ok());
  };

  auto sign_offer = [&](std::string raw, std::string_view prefix) {
    hexlm::pb::ReleaseOffer offer;
    offer.latest_version_id = "vr-ATvK-TH4U";
    offer.manifest = std::move(raw);
    std::string msg(prefix);
    msg.push_back('\0');
    msg.append(offer.manifest);
    uint8_t sig[64];
    hexlm_monocypher::crypto_ed25519_sign(
        sig, secret, reinterpret_cast<const uint8_t*>(msg.data()), msg.size());
    offer.manifest_sig.assign(reinterpret_cast<char*>(sig), sizeof sig);
    return offer;
  };

  const int64_t now = hexlm::LocalMs();
  auto make_v2_raw = [&](const std::string& url, int64_t issued, int64_t expires, int64_t epoch) {
    return std::string(
               R"({"format":"hexlm-manifest-2","software_id":"Hex-5d6e-7f80","version_id":"vr-ATvK-TH4U",)"
               R"("version_number":"2.0.0","version_code":20,"platform":"windows","download_url":")") +
           url +
           R"(","size_bytes":4096,"sha256":"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",)"
           R"("min_version_code":5,"issued_at":)" +
           std::to_string(issued) + R"(,"expires_at":)" + std::to_string(expires) +
           R"(,"min_epoch":)" + std::to_string(epoch) + "}";
  };

  const std::string v1_raw =
      R"({"format":"hexlm-manifest-1","software_id":"Hex-5d6e-7f80","version_id":"vr-ATvK-TH4U",)"
      R"("version_number":"1.1.0","version_code":11,"platform":"windows",)"
      R"("download_url":"http://dl.example.com/pkg.zip","size_bytes":4096,)"
      R"("sha256":"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",)"
      R"("min_version_code":0})";

  DirGuard d1{TempDir()}, d2{TempDir()}, d3{TempDir()};
  std::unique_ptr<hexlm::Client> c_epoch, c_compat, c_neg;
  make_client(5, d1, c_epoch);
  make_client(0, d2, c_compat);
  make_client(-1, d3, c_neg);
  HEXLM_REQUIRE(c_epoch && c_compat && c_neg);

  hexlm::VerifiedRelease out;
  const std::string good_v2 = make_v2_raw("https://dl.example.com/pkg.zip", now - 60'000, now + 3'600'000, 5);
  HEXLM_CHECK(c_epoch->VerifyRelease(sign_offer(good_v2, hexlm::codesign::kFormatV2), out).ok());
  HEXLM_CHECK(out.manifest.format == hexlm::codesign::kFormatV2);
  HEXLM_CHECK(out.manifest.min_epoch == 5);

  // Cross-version signature (v1 prefix on v2 raw) rejected.
  HEXLM_CHECK(c_epoch->VerifyRelease(sign_offer(good_v2, hexlm::codesign::kFormat), out).code ==
              hexlm::ErrorCode::kReleaseRejected);

  // HTTP URL in v2 rejected.
  const std::string http_v2 = make_v2_raw("http://dl.example.com/pkg.zip", now - 60'000, now + 3'600'000, 5);
  HEXLM_CHECK(c_epoch->VerifyRelease(sign_offer(http_v2, hexlm::codesign::kFormatV2), out).code ==
              hexlm::ErrorCode::kReleaseRejected);

  // Expired v2 rejected.
  const std::string expired_v2 = make_v2_raw("https://dl.example.com/pkg.zip", now - 120'000, now - 1'000, 5);
  HEXLM_CHECK(c_epoch->VerifyRelease(sign_offer(expired_v2, hexlm::codesign::kFormatV2), out).code ==
              hexlm::ErrorCode::kReleaseRejected);

  // Future-dated v2 (> 24h ahead) rejected.
  const int64_t future_issued = now + hexlm::codesign::kMaxIssuedSkewMs + 60'000;
  const std::string future_v2 =
      make_v2_raw("https://dl.example.com/pkg.zip", future_issued, future_issued + 3'600'000, 5);
  HEXLM_CHECK(c_epoch->VerifyRelease(sign_offer(future_v2, hexlm::codesign::kFormatV2), out).code ==
              hexlm::ErrorCode::kReleaseRejected);

  // Rolled-back epoch rejected.
  const std::string old_epoch_v2 = make_v2_raw("https://dl.example.com/pkg.zip", now - 60'000, now + 3'600'000, 4);
  HEXLM_CHECK(c_epoch->VerifyRelease(sign_offer(old_epoch_v2, hexlm::codesign::kFormatV2), out).code ==
              hexlm::ErrorCode::kReleaseRejected);

  // Legacy v1 rejected when min_manifest_epoch > 0, accepted when min_manifest_epoch == 0.
  const auto v1_offer = sign_offer(v1_raw, hexlm::codesign::kFormat);
  HEXLM_CHECK(c_epoch->VerifyRelease(v1_offer, out).code == hexlm::ErrorCode::kReleaseRejected);
  HEXLM_CHECK(c_compat->VerifyRelease(v1_offer, out).ok());

  // Negative min_manifest_epoch rejected with kInvalidArgument.
  HEXLM_CHECK(c_neg->VerifyRelease(sign_offer(good_v2, hexlm::codesign::kFormatV2), out).code ==
              hexlm::ErrorCode::kInvalidArgument);

  // DownloadRelease defense-in-depth rejects a v2 manifest with non-HTTPS URL.
  hexlm::VerifiedRelease tampered_v2;
  tampered_v2.manifest.format = std::string(hexlm::codesign::kFormatV2);
  tampered_v2.manifest.download_url = "http://dl.example.com/pkg.zip";
  tampered_v2.manifest.size_bytes = 16;
  HEXLM_CHECK(c_epoch->DownloadRelease(tampered_v2, d1.path / "bad.bin", 5'000).code ==
              hexlm::ErrorCode::kReleaseRejected);
}

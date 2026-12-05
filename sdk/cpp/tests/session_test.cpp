// The runtime pieces the Go SDK must read the same way: shared area offsets, the chain record's
// JSON, its sealing, and the device identifier. Interop itself runs in e2e_test.cpp.
#include <atomic>
#include <chrono>
#include <filesystem>
#include <string>
#include <thread>

#include "crypto/primitives.h"
#include "monocypher.h"
#include "monocypher-ed25519.h"
#include "session/cancel.h"
#include "session/client.h"
#include "session/clock.h"
#include "session/device.h"
#include "session/frames.h"
#include "session/shared_area.h"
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
  uint8_t bytes[hexlm::SharedState::kSize] = {};
  hexlm::SharedState st(bytes);
  st.Init();
  HEXLM_CHECK(std::string(reinterpret_cast<char*>(bytes), 4) == "HLMS");
  HEXLM_CHECK(bytes[4] == 1 && bytes[5] == 0);

  st.SetSession("se-1", std::string(32, '\x11'), std::string(32, '\x22'), 120000, 360000);
  HEXLM_CHECK(Le64(bytes + 8) == 1);           // Generation.
  HEXLM_CHECK(bytes[20] == 1);                 // Active.
  HEXLM_CHECK(Le64(bytes + 40) == 120000);     // Heartbeat.
  HEXLM_CHECK(Le64(bytes + 48) == 360000);     // TTL.
  HEXLM_CHECK(bytes[64] == 0x11 && bytes[95] == 0x11);
  HEXLM_CHECK(bytes[96] == 0x22 && bytes[127] == 0x22);
  HEXLM_CHECK(bytes[128] == 4 && bytes[129] == 0);
  HEXLM_CHECK(std::string(reinterpret_cast<char*>(bytes + 130), 4) == "se-1");
  HEXLM_CHECK(st.NextSeq() == 1 && st.NextSeq() == 2);
  HEXLM_CHECK(Le64(bytes + 24) == 2);
  st.SetLastBeatMs(1759132800456);
  HEXLM_CHECK(Le64(bytes + 32) == 1759132800456ULL);

  const auto session = st.ReadSession();
  HEXLM_CHECK(session.id == "se-1" && session.session_key == std::string(32, '\x11'));

  // Re-initializing a laid-out area keeps it.
  st.Init();
  HEXLM_CHECK(st.Active() && st.Generation() == 1);

  st.EndSession();
  HEXLM_CHECK(Le64(bytes + 8) == 2 && bytes[20] == 0);
  bool wiped = true;
  for (size_t i = 64; i < hexlm::SharedState::kSize; i++) wiped = wiped && bytes[i] == 0;
  HEXLM_CHECK(wiped);

  st.SetSession(std::string(200, 'x'), std::string(32, '\x11'), std::string(32, '\x22'), 0, 0);
  HEXLM_CHECK(st.ReadSession().id.size() == hexlm::SharedState::kSessionIdMax);
  HEXLM_CHECK(st.NextSeq() == 1);  // A new session numbers from one again.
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
  // What this side writes reads back the same, and an empty snapshot is left out as Go does.
  HEXLM_CHECK(hexlm::EncodeChain(r) == go);
  r.rights.clear();
  HEXLM_CHECK(hexlm::EncodeChain(r).find("rights") == std::string::npos);

  for (const char* bad : {R"({"key":"not base64"})", R"({"grace_ms":-1})", R"({"key_id":3})", "[]"}) {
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
  HEXLM_CHECK(!std::filesystem::exists(dir.path / "chain.bin.tmp"));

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

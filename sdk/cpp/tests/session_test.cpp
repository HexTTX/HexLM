// The runtime pieces the Go SDK must read the same way: shared area offsets, the chain record's
// JSON, its sealing, and the device identifier. Interop itself runs in e2e_test.cpp.
#include <atomic>
#include <chrono>
#include <filesystem>
#include <string>
#include <thread>

#include "crypto/primitives.h"
#include "session/cancel.h"
#include "session/device.h"
#include "session/frames.h"
#include "session/shared_area.h"
#include "session/store.h"
#include "test.h"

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

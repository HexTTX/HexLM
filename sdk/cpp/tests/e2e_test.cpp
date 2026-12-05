// The session runtime against the real terminal server, which internal/sdktest/cmd/testserver
// runs with an in-memory database; that program also drives a Go SDK client, so these tests
// see the two SDKs share one session on this logon.
#include <atomic>
#include <chrono>
#include <memory>
#include <string>
#include <thread>

#include "server_fixture.h"
#include "session/client.h"
#include "test.h"
#include "util/json.h"
#include "wire/frame.h"

namespace {

using hexlm::json::Value;
using hexlm::test::DirGuard;
using hexlm::test::Inbox;
using hexlm::test::kCallMs;
using hexlm::test::kPassword;
using hexlm::test::TestServer;

hexlm::pb::IdentityPlain Account(const std::string& name, const std::string& password) {
  hexlm::pb::IdentityPlain plain;
  plain.account = hexlm::pb::AccountIdentity{};
  plain.account->user_name = name;
  plain.account->user_pass = password;
  return plain;
}

hexlm::Error Fetch(hexlm::Client& client) {
  hexlm::pb::DailyPlain plain;
  plain.action = hexlm::pb::Action::kMsgFetch;
  plain.msg_fetch = hexlm::pb::MsgFetchReq{};
  hexlm::pb::DailyResult out;
  return client.Do(std::move(plain), out, kCallMs);
}

// Polls path until its count reaches at least want or within passes; returns the last count.
uint64_t WaitCount(TestServer& server, const std::string& path, uint64_t want,
                   std::chrono::milliseconds within) {
  const auto deadline = std::chrono::steady_clock::now() + within;
  for (;;) {
    const uint64_t n = server.Count(path);
    if (n >= want || std::chrono::steady_clock::now() >= deadline) return n;
    std::this_thread::sleep_for(std::chrono::milliseconds(5));
  }
}

hexlm::Error TrackExports(hexlm::Client& client, int n) {
  for (int i = 0; i < n; i++) {
    hexlm::Event e;
    e.type = "export";
    if (hexlm::Error err = client.Track(std::move(e)); !err.ok()) return err;
  }
  return hexlm::Error{};
}

}

HEXLM_TEST(RuntimeKeepsASessionWithTheRealServer) {
  TestServer server;
  HEXLM_REQUIRE(server.Start());
  server.CreateUser("alice@example.com");
  server.Queue("alice@example.com", "held before sign-in");

  DirGuard dir;
  Inbox inbox;
  hexlm::Config cfg = server.ConfigFor(dir.path);
  cfg.on_message = [&](const hexlm::Message& m) { inbox.Push(m.content); };
  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(cfg, client).ok());
  HEXLM_REQUIRE(client->SignIn(Account("alice@example.com", kPassword), kCallMs).ok());
  HEXLM_CHECK(inbox.Wait("held before sign-in", std::chrono::seconds(10)));

  // A message queued once the first round of fetching is over reaches the idle client only
  // through the heartbeat hint, which takes most of the one-second beat.
  std::this_thread::sleep_for(std::chrono::milliseconds(300));
  const auto queued = std::chrono::steady_clock::now();
  server.Queue("alice@example.com", "sent while idle");
  HEXLM_CHECK(inbox.Wait("sent while idle", std::chrono::seconds(10)));
  HEXLM_CHECK(std::chrono::steady_clock::now() - queued > std::chrono::milliseconds(200));

  // A flushed session store is rebuilt from the device chain without the password.
  HEXLM_CHECK(server.Call("POST", "/_test/sessions/flush").Get("removed") != nullptr);
  HEXLM_CHECK(Fetch(*client).ok());
  HEXLM_CHECK(server.Count("/_test/chains") == 1);
  HEXLM_CHECK(client->Rights().has_value());

  // Closing the last instance ends the session on the server at once.
  HEXLM_CHECK(client->Close().ok());
  HEXLM_CHECK(server.Count("/_test/sessions") == 0);
  client.reset();

  // The next start resumes from the stored chain.
  std::unique_ptr<hexlm::Client> again;
  HEXLM_REQUIRE(hexlm::Client::Create(server.ConfigFor(dir.path), again).ok());
  HEXLM_REQUIRE(again->Resume(kCallMs).ok());
  HEXLM_CHECK(Fetch(*again).ok());
  HEXLM_CHECK(server.Count("/_test/sessions") == 1);
  hexlm::Grace grace;
  HEXLM_CHECK(again->Offline(grace, kCallMs).ok());
  HEXLM_CHECK(!grace.allowed && grace.until_ms == 0);  // Account identities get no window.
  HEXLM_CHECK(again->Close().ok());
}

HEXLM_TEST(SharesOneSessionWithTheGoSdk) {
  TestServer server;
  HEXLM_REQUIRE(server.Start());
  server.CreateUser("bob@example.com");
  DirGuard dir;
  const std::string open = R"({"store_dir":)" + Value(dir.path.u8string()).Dump() + "}";

  std::unique_ptr<hexlm::Client> cpp;
  HEXLM_REQUIRE(hexlm::Client::Create(server.ConfigFor(dir.path), cpp).ok());
  HEXLM_REQUIRE(cpp->SignIn(Account("bob@example.com", kPassword), kCallMs).ok());
  HEXLM_CHECK(server.Count("/_test/sessions") == 1);

  // Both SDKs derive the same device identifier for this machine and line.
  const Value opened = server.Call("POST", "/_test/go/open", open);
  HEXLM_CHECK(opened.Get("device_id") && opened.Get("device_id")->AsString() == cpp->device_id());
  // The Go client joins the C++ session through the shared area: no bootstrap, no new chain.
  server.Call("POST", "/_test/go/resume");
  server.Call("POST", "/_test/go/fetch");
  HEXLM_CHECK(Fetch(*cpp).ok());  // Sequence numbers are shared, so neither is a replay.
  server.Call("POST", "/_test/go/fetch");
  HEXLM_CHECK(server.Count("/_test/sessions") == 1);
  HEXLM_CHECK(server.Count("/_test/chains") == 1);

  // The session lives on while any instance is open, and ends with the last.
  HEXLM_CHECK(cpp->Close().ok());
  cpp.reset();
  HEXLM_CHECK(server.Count("/_test/sessions") == 1);
  server.Call("POST", "/_test/go/fetch");
  server.Call("POST", "/_test/go/close");
  HEXLM_CHECK(server.Count("/_test/sessions") == 0);

  // A chain the Go SDK stored resumes in C++: same file, same DPAPI sealing, same JSON.
  server.Call("POST", "/_test/go/open", open);
  server.Call("POST", "/_test/go/signin",
              R"({"user_name":"bob@example.com","password":")" + std::string(kPassword) + R"("})");
  server.Call("POST", "/_test/go/close");
  HEXLM_CHECK(server.Count("/_test/sessions") == 0);
  std::unique_ptr<hexlm::Client> resumed;
  HEXLM_REQUIRE(hexlm::Client::Create(server.ConfigFor(dir.path), resumed).ok());
  HEXLM_REQUIRE(resumed->Resume(kCallMs).ok());
  HEXLM_CHECK(Fetch(*resumed).ok());
  HEXLM_CHECK(server.Count("/_test/sessions") == 1);
  HEXLM_CHECK(resumed->Close().ok());
}

HEXLM_TEST(SignOutForgetsTheChainAndRefusalsCarryTheirStatus) {
  TestServer server;
  HEXLM_REQUIRE(server.Start());
  server.CreateUser("carol@example.com");
  DirGuard dir;
  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(server.ConfigFor(dir.path), client).ok());

  hexlm::Error wrong = client->SignIn(Account("carol@example.com", "Wrong-Horse-1"), kCallMs);
  HEXLM_CHECK(wrong.code == hexlm::ErrorCode::kRefused);
  HEXLM_CHECK(hexlm::wire::CategoryOf(wrong.status) == hexlm::wire::Category::kAuthSession);
  HEXLM_CHECK(Fetch(*client).code == hexlm::ErrorCode::kNotSignedIn);

  HEXLM_REQUIRE(client->SignIn(Account("carol@example.com", kPassword), kCallMs).ok());
  HEXLM_CHECK(client->SignOut(kCallMs).ok());
  HEXLM_CHECK(server.Count("/_test/sessions") == 0);
  HEXLM_CHECK(client->Resume(kCallMs).code == hexlm::ErrorCode::kSignInRequired);
  HEXLM_CHECK(client->Close().ok());
  HEXLM_CHECK(client->Resume(kCallMs).code == hexlm::ErrorCode::kClosed);
}

HEXLM_TEST(TelemetrySendsOnceABatchIsQueued) {
  TestServer server;
  HEXLM_REQUIRE(server.Start());
  server.CreateUser("dan@example.com");
  DirGuard dir;
  std::unique_ptr<hexlm::Client> client;
  HEXLM_REQUIRE(hexlm::Client::Create(server.ConfigFor(dir.path), client).ok());
  HEXLM_REQUIRE(client->SignIn(Account("dan@example.com", kPassword), kCallMs).ok());

  // One event goes out with a heartbeat, which marks when the one-second beat starts over.
  HEXLM_REQUIRE(TrackExports(*client, 1).ok());
  HEXLM_REQUIRE(WaitCount(server, "/_test/telemetry", 1, std::chrono::seconds(10)) == 1);

  // The next heartbeat is most of a second away, so only reaching 100 events sends them now;
  // the 50 past the batch wait for that heartbeat.
  HEXLM_REQUIRE(TrackExports(*client, 150).ok());
  HEXLM_CHECK(WaitCount(server, "/_test/telemetry", 101, std::chrono::milliseconds(500)) == 101);
  HEXLM_CHECK(WaitCount(server, "/_test/telemetry", 151, std::chrono::seconds(10)) == 151);
  HEXLM_CHECK(client->Close().ok());
}

HEXLM_TEST(ConcurrentCloseWaitsAndCallbackCloseJoinsHeartbeatThread) {
  TestServer server;
  HEXLM_REQUIRE(server.Start());
  server.CreateUser("close-race@example.com");

  // Part 1: Calling Close() from inside on_message on the heartbeat thread must not detach the
  // thread while it is still accessing Client; destroying the client on another thread waits for
  // the heartbeat thread to exit cleanly.
  {
    DirGuard dir;
    auto cfg = server.ConfigFor(dir.path);
    std::unique_ptr<hexlm::Client> client;
    std::atomic<bool> entered{false};
    std::atomic<bool> callback_done{false};
    cfg.on_message = [&](const hexlm::Message&) {
      entered.store(true);
      client->Close();
      std::this_thread::sleep_for(std::chrono::milliseconds(80));
      callback_done.store(true);
    };
    HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());
    server.Queue("close-race@example.com", "close from callback");
    HEXLM_REQUIRE(client->SignIn(Account("close-race@example.com", kPassword), kCallMs).ok());

    const auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(10);
    while (!entered.load() && std::chrono::steady_clock::now() < deadline) {
      std::this_thread::sleep_for(std::chrono::milliseconds(10));
    }
    HEXLM_REQUIRE(entered.load());
    // Destroy immediately from the main thread while the callback is still unwinding on beater_.
    client.reset();
    HEXLM_CHECK(callback_done.load());
  }

  // Part 2: Concurrent Close() calls wait until shutdown finishes instead of returning early.
  {
    DirGuard dir;
    auto cfg = server.ConfigFor(dir.path);
    std::unique_ptr<hexlm::Client> client;
    HEXLM_REQUIRE(hexlm::Client::Create(std::move(cfg), client).ok());
    HEXLM_REQUIRE(client->SignIn(Account("close-race@example.com", kPassword), kCallMs).ok());
    HEXLM_REQUIRE(TrackExports(*client, 5).ok());

    std::atomic<bool> first_done{false};
    std::atomic<bool> second_done{false};
    std::thread t1([&] {
      client->Close();
      first_done.store(true);
    });
    std::thread t2([&] {
      client->Close();
      second_done.store(true);
    });
    t1.join();
    t2.join();
    HEXLM_CHECK(first_done.load() && second_done.load());
    HEXLM_CHECK(client->Resume(kCallMs).code == hexlm::ErrorCode::kClosed);
  }
}

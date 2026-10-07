// The session runtime against the real terminal server, which internal/sdktest/cmd/testserver
// runs with an in-memory database; that program also drives a Go SDK client, so these tests
// see the two SDKs share one session on this logon.
#include <windows.h>

#include <chrono>
#include <condition_variable>
#include <cstdlib>
#include <deque>
#include <filesystem>
#include <memory>
#include <mutex>
#include <string>
#include <thread>

#include "crypto/primitives.h"
#include "session/client.h"
#include "session/transport.h"
#include "test.h"
#include "util/json.h"
#include "util/text.h"
#include "wire/frame.h"

namespace {

using hexlm::json::Value;

constexpr int64_t kCallMs = 60'000;
constexpr const char* kPassword = "Correct-Horse-9";

std::filesystem::path TempDir() {
  std::string suffix(8, '\0');
  hexlm::crypto::RandomBytes(suffix.data(), suffix.size());
  return std::filesystem::temp_directory_path() / ("hexlm-e2e-" + hexlm::test::Hex(suffix));
}

struct DirGuard {
  std::filesystem::path path = TempDir();
  ~DirGuard() {
    std::error_code ec;
    std::filesystem::remove_all(path, ec);
  }
};

// One test server process: its stdout carries one JSON line, then it serves until its stdin
// closes.
class TestServer {
 public:
  bool Start() {
    char* exe = nullptr;
    size_t length = 0;
    if (_dupenv_s(&exe, &length, "HEXLM_TEST_SERVER") != 0 || !exe) {
      hexlm::test::Fail(__FILE__, __LINE__, "HEXLM_TEST_SERVER is not set");
      return false;
    }
    const std::wstring path = hexlm::util::Widen(exe);
    free(exe);
    SECURITY_ATTRIBUTES inherit{sizeof inherit, nullptr, TRUE};
    HANDLE child_in = nullptr, child_out = nullptr;
    if (!CreatePipe(&child_in, &stdin_, &inherit, 0) ||
        !CreatePipe(&stdout_, &child_out, &inherit, 0)) {
      return false;
    }
    SetHandleInformation(stdin_, HANDLE_FLAG_INHERIT, 0);
    SetHandleInformation(stdout_, HANDLE_FLAG_INHERIT, 0);
    STARTUPINFOW startup{};
    startup.cb = sizeof startup;
    startup.dwFlags = STARTF_USESTDHANDLES;
    startup.hStdInput = child_in;
    startup.hStdOutput = child_out;
    startup.hStdError = GetStdHandle(STD_ERROR_HANDLE);
    std::wstring command = L"\"" + path + L"\"";
    PROCESS_INFORMATION info{};
    const BOOL started = CreateProcessW(path.c_str(), command.data(), nullptr, nullptr, TRUE, 0,
                                        nullptr, nullptr, &startup, &info);
    CloseHandle(child_in);
    CloseHandle(child_out);
    if (!started) {
      hexlm::test::Fail(__FILE__, __LINE__, "cannot start the test server");
      return false;
    }
    process_ = info.hProcess;
    CloseHandle(info.hThread);
    std::string line;
    for (char c = 0; c != '\n';) {
      DWORD read = 0;
      if (!ReadFile(stdout_, &c, 1, &read, nullptr) || read == 0) return false;
      line.push_back(c);
    }
    Value hello;
    if (!Value::Parse(line, hello)) return false;
    url = hello.Get("url")->AsString();
    software_id = hello.Get("software_id")->AsString();
    version_id = hello.Get("version_id")->AsString();
    version_key = hello.Get("version_key")->AsString();
    transport_ = hexlm::NewWinHttpTransport(10'000);
    return transport_ != nullptr;
  }

  ~TestServer() {
    if (stdin_) CloseHandle(stdin_);
    if (process_) {
      if (WaitForSingleObject(process_, 15'000) != WAIT_OBJECT_0) TerminateProcess(process_, 1);
      CloseHandle(process_);
    }
    if (stdout_) CloseHandle(stdout_);
  }

  // Calls a control endpoint; fails the test unless it answers 200 with an empty error.
  Value Call(const char* method, const std::string& path, const std::string& body = "{}") {
    hexlm::HttpResponse response;
    Value out;
    hexlm::Error err = transport_->Send(method, url + path, "application/json", body,
                                        hexlm::Ctx::WithTimeout(kCallMs), response);
    if (!err.ok() || response.status != 200 || !Value::Parse(response.body, out)) {
      hexlm::test::Fail(__FILE__, __LINE__, path + " answered " + std::to_string(response.status) +
                                                " " + response.body + " " + err.detail);
      return out;
    }
    if (const Value* e = out.Get("error"); e && e->IsString() && !e->AsString().empty()) {
      hexlm::test::Fail(__FILE__, __LINE__, path + ": " + e->AsString());
    }
    return out;
  }

  uint64_t Count(const std::string& path) {
    uint64_t n = 0;
    const Value v = Call("GET", path);
    if (const Value* c = v.Get("count")) c->ToUint(n);
    return n;
  }

  void CreateUser(const std::string& name) {
    Call("POST", "/_test/users", R"({"user_name":")" + name + R"(","password":")" + kPassword + R"("})");
  }

  void Queue(const std::string& name, const std::string& content) {
    Call("POST", "/_test/messages", R"({"user_name":")" + name + R"(","content":")" + content + R"("})");
  }

  hexlm::Config ConfigFor(const std::filesystem::path& dir) const {
    hexlm::Config cfg;
    cfg.server_url = url;
    cfg.software_id = software_id;
    cfg.version_id = version_id;
    cfg.version_key = version_key;
    cfg.store_dir = dir;
    cfg.start_jitter_ms = -1;
    return cfg;
  }

  std::string url, software_id, version_id, version_key;

 private:
  HANDLE stdin_ = nullptr;
  HANDLE stdout_ = nullptr;
  HANDLE process_ = nullptr;
  std::unique_ptr<hexlm::Transport> transport_;
};

// Messages the client hands over, waited for in order.
class Inbox {
 public:
  void Push(const hexlm::Message& m) {
    {
      std::lock_guard<std::mutex> lock(mu_);
      messages_.push_back(m.content);
    }
    cv_.notify_all();
  }
  bool Wait(const std::string& want, std::chrono::milliseconds timeout) {
    std::unique_lock<std::mutex> lock(mu_);
    if (!cv_.wait_for(lock, timeout, [&] { return !messages_.empty(); })) return false;
    const std::string got = messages_.front();
    messages_.pop_front();
    return got == want;
  }

 private:
  std::mutex mu_;
  std::condition_variable cv_;
  std::deque<std::string> messages_;
};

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

}

HEXLM_TEST(RuntimeKeepsASessionWithTheRealServer) {
  TestServer server;
  HEXLM_REQUIRE(server.Start());
  server.CreateUser("alice@example.com");
  server.Queue("alice@example.com", "held before sign-in");

  DirGuard dir;
  Inbox inbox;
  hexlm::Config cfg = server.ConfigFor(dir.path);
  cfg.on_message = [&](const hexlm::Message& m) { inbox.Push(m); };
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

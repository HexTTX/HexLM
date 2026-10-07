#include "server_fixture.h"

#include <cstdlib>
#include <utility>

#include "crypto/primitives.h"
#include "test.h"
#include "util/text.h"

namespace hexlm::test {

using json::Value;

DirGuard::DirGuard() {
  std::string suffix(8, '\0');
  crypto::RandomBytes(suffix.data(), suffix.size());
  path = std::filesystem::temp_directory_path() / ("hexlm-e2e-" + Hex(suffix));
}

DirGuard::~DirGuard() {
  std::error_code ec;
  std::filesystem::remove_all(path, ec);
}

bool TestServer::Start() {
  char* exe = nullptr;
  size_t length = 0;
  if (_dupenv_s(&exe, &length, "HEXLM_TEST_SERVER") != 0 || !exe) {
    Fail(__FILE__, __LINE__, "HEXLM_TEST_SERVER is not set");
    return false;
  }
  const std::wstring path = util::Widen(exe);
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
    Fail(__FILE__, __LINE__, "cannot start the test server");
    return false;
  }
  process_ = info.hProcess;
  CloseHandle(info.hThread);
  std::string line;
  for (char c = 0; c != '\n';) {
    DWORD read = 0;
    if (!::ReadFile(stdout_, &c, 1, &read, nullptr) || read == 0) return false;
    line.push_back(c);
  }
  Value hello;
  if (!Value::Parse(line, hello)) return false;
  auto field = [&](const char* key) {
    const Value* v = hello.Get(key);
    return v && v->IsString() ? v->AsString() : std::string();
  };
  url = field("url");
  software_id = field("software_id");
  version_id = field("version_id");
  version_key = field("version_key");
  code_sign_key = field("code_sign_key");
  public_base_url = field("public_base_url");
  transport_ = NewWinHttpTransport(10'000);
  return transport_ != nullptr;
}

TestServer::~TestServer() {
  if (stdin_) CloseHandle(stdin_);
  if (process_) {
    if (WaitForSingleObject(process_, 15'000) != WAIT_OBJECT_0) TerminateProcess(process_, 1);
    CloseHandle(process_);
  }
  if (stdout_) CloseHandle(stdout_);
}

Value TestServer::Call(const char* method, const std::string& path, const std::string& body) {
  HttpResponse response;
  Value out;
  Error err = transport_->Send(method, url + path, "application/json", body,
                               Ctx::WithTimeout(kCallMs), response);
  if (!err.ok() || response.status != 200 || !Value::Parse(response.body, out)) {
    Fail(__FILE__, __LINE__, path + " answered " + std::to_string(response.status) + " " +
                                 response.body + " " + err.detail);
    return out;
  }
  if (const Value* e = out.Get("error"); e && e->IsString() && !e->AsString().empty()) {
    Fail(__FILE__, __LINE__, path + ": " + e->AsString());
  }
  return out;
}

uint64_t TestServer::Count(const std::string& path) {
  uint64_t n = 0;
  const Value v = Call("GET", path);
  if (const Value* c = v.Get("count")) c->ToUint(n);
  return n;
}

void TestServer::CreateUser(const std::string& name) {
  Value body = Value::Object();
  body.Set("user_name", Value(name));
  body.Set("password", Value(kPassword));
  Call("POST", "/_test/users", body.Dump());
}

void TestServer::Queue(const std::string& name, const std::string& content) {
  Value body = Value::Object();
  body.Set("user_name", Value(name));
  body.Set("content", Value(content));
  Call("POST", "/_test/messages", body.Dump());
}

Config TestServer::ConfigFor(const std::filesystem::path& dir) const {
  Config cfg;
  cfg.server_url = url;
  cfg.software_id = software_id;
  cfg.version_id = version_id;
  cfg.version_key = version_key;
  cfg.store_dir = dir;
  cfg.start_jitter_ms = -1;
  return cfg;
}

std::string TestServer::ConfigJson(const std::filesystem::path& dir, const std::string& extra) const {
  Value v = Value::Object();
  v.Set("server_url", Value(url));
  v.Set("software_id", Value(software_id));
  v.Set("version_id", Value(version_id));
  v.Set("version_key", Value(version_key));
  v.Set("store_dir", Value(dir.u8string()));
  v.Set("start_jitter_ms", Value::FromInt(-1));
  std::string text = v.Dump();
  if (!extra.empty()) text = text.substr(0, text.size() - 1) + "," + extra + "}";
  return text;
}

void Inbox::Push(std::string item) {
  {
    std::lock_guard<std::mutex> lock(mu_);
    items_.push_back(std::move(item));
  }
  cv_.notify_all();
}

bool Inbox::Next(std::string& item, std::chrono::milliseconds timeout) {
  std::unique_lock<std::mutex> lock(mu_);
  if (!cv_.wait_for(lock, timeout, [&] { return !items_.empty(); })) return false;
  item = std::move(items_.front());
  items_.pop_front();
  return true;
}

bool Inbox::Wait(const std::string& want, std::chrono::milliseconds timeout) {
  std::string got;
  return Next(got, timeout) && got == want;
}

}

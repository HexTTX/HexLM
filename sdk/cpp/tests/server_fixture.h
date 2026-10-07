#pragma once

/// @file server_fixture.h
/// @brief The test server process for end-to-end tests: internal/sdktest/cmd/testserver, found
/// through HEXLM_TEST_SERVER. Its stdout carries one JSON line, then it serves until its stdin
/// closes; /_test routes set the line up and inspect it.

#include <windows.h>

#include <chrono>
#include <condition_variable>
#include <deque>
#include <filesystem>
#include <memory>
#include <mutex>
#include <string>

#include "session/client.h"
#include "session/transport.h"
#include "util/json.h"

namespace hexlm::test {

inline constexpr int64_t kCallMs = 60'000;
inline constexpr const char* kPassword = "Correct-Horse-9";

/// A fresh directory under %TEMP%, removed with the object.
struct DirGuard {
  DirGuard();
  ~DirGuard();
  std::filesystem::path path;
};

class TestServer {
 public:
  TestServer() = default;
  TestServer(const TestServer&) = delete;
  TestServer& operator=(const TestServer&) = delete;
  ~TestServer();

  /// Starts the program and reads its hello line; fails the running test otherwise.
  bool Start();
  /// Calls a control route; fails the test unless it answers 200 with an empty error.
  json::Value Call(const char* method, const std::string& path, const std::string& body = "{}");
  uint64_t Count(const std::string& path);
  void CreateUser(const std::string& name);
  void Queue(const std::string& name, const std::string& content);
  /// A runtime config for this server keeping its chain in dir, without start jitter.
  Config ConfigFor(const std::filesystem::path& dir) const;
  /// The same as JSON for hexlm_create.
  std::string ConfigJson(const std::filesystem::path& dir, const std::string& extra = "") const;

  std::string url, software_id, version_id, version_key, code_sign_key, public_base_url;

 private:
  HANDLE stdin_ = nullptr;
  HANDLE stdout_ = nullptr;
  HANDLE process_ = nullptr;
  std::unique_ptr<Transport> transport_;
};

/// Strings handed over by callbacks, waited for in order. Thread-safe.
class Inbox {
 public:
  void Push(std::string item);
  /// Waits for the next item; false on timeout.
  bool Next(std::string& item, std::chrono::milliseconds timeout);
  /// Waits for the next item and compares it with want.
  bool Wait(const std::string& want, std::chrono::milliseconds timeout);

 private:
  std::mutex mu_;
  std::condition_variable cv_;
  std::deque<std::string> items_;
};

}

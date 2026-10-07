#pragma once

/// @file cancel.h
/// @brief Deadlines and cancellation for the runtime's blocking work: lock waits, backoff sleeps
/// and HTTP requests.

#include <chrono>
#include <condition_variable>
#include <cstdint>
#include <functional>
#include <map>
#include <mutex>

namespace hexlm {

/// A stop signal shared by the work it should end. Cancel wakes sleepers and runs the hooks
/// registered for in-flight I/O. Thread-safe.
class Canceller {
 public:
  Canceller() = default;
  Canceller(const Canceller&) = delete;
  Canceller& operator=(const Canceller&) = delete;

  void Cancel();
  bool Cancelled() const;
  /// Waits until the time passes or Cancel is called; returns false when cancelled.
  bool WaitUntil(std::chrono::steady_clock::time_point until);
  /// Registers a hook Cancel runs once; it runs at once if already cancelled. Returns a handle
  /// for Remove, or 0 when it already ran. Hooks run on the cancelling thread, one at a time.
  uint64_t OnCancel(std::function<void()> hook);
  /// Drops a hook; if Cancel is running it right now, waits until it returns.
  void Remove(uint64_t handle);

 private:
  mutable std::mutex mu_;
  std::condition_variable cv_;
  bool cancelled_ = false;
  uint64_t next_ = 1;
  uint64_t running_ = 0;  // Hook Cancel is running, or 0; guarded by mu_.
  std::map<uint64_t, std::function<void()>> hooks_;  // Guarded by mu_.
};

/// The deadline and the stop signal one call runs under. Cheap to copy; the canceller, when
/// set, must outlive the copy.
struct Ctx {
  std::chrono::steady_clock::time_point deadline;
  Canceller* canceller = nullptr;

  /// A context ending timeout_ms from now.
  static Ctx WithTimeout(int64_t timeout_ms, Canceller* canceller = nullptr);
  /// This context with its deadline pulled in to at most timeout_ms from now.
  Ctx Shorter(int64_t timeout_ms) const;
  bool Done() const;
  /// Milliseconds left, never below zero.
  int64_t RemainingMs() const;
};

/// Sleeps for ms or until ctx ends; returns false when ctx ended first.
bool Sleep(const Ctx& ctx, int64_t ms);

}

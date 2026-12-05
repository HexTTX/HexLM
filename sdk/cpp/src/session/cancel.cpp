#include "session/cancel.h"

#include <algorithm>
#include <thread>
#include <utility>
#include <vector>

namespace hexlm {

using Clock = std::chrono::steady_clock;

// Hooks run one at a time outside the lock, and Remove waits for a hook that is running, so a
// caller that removed its hook knows it will not touch the caller's state afterwards.
void Canceller::Cancel() {
  std::unique_lock<std::mutex> lock(mu_);
  if (cancelled_) return;
  cancelled_ = true;
  cv_.notify_all();
  while (!hooks_.empty()) {
    auto it = hooks_.begin();
    running_ = it->first;
    std::function<void()> hook = std::move(it->second);
    hooks_.erase(it);
    lock.unlock();
    hook();
    lock.lock();
    running_ = 0;
    cv_.notify_all();
  }
}

bool Canceller::Cancelled() const {
  std::lock_guard<std::mutex> lock(mu_);
  return cancelled_;
}

bool Canceller::WaitUntil(Clock::time_point until) {
  std::unique_lock<std::mutex> lock(mu_);
  cv_.wait_until(lock, until, [this] { return cancelled_; });
  return !cancelled_;
}

uint64_t Canceller::OnCancel(std::function<void()> hook) {
  {
    std::lock_guard<std::mutex> lock(mu_);
    if (!cancelled_) {
      const uint64_t handle = next_++;
      hooks_.emplace(handle, std::move(hook));
      return handle;
    }
  }
  hook();
  return 0;
}

void Canceller::Remove(uint64_t handle) {
  std::unique_lock<std::mutex> lock(mu_);
  hooks_.erase(handle);
  cv_.wait(lock, [&] { return running_ != handle; });
}

Ctx Ctx::WithTimeout(int64_t timeout_ms, Canceller* canceller) {
  return Ctx{Clock::now() + std::chrono::milliseconds(std::max<int64_t>(timeout_ms, 0)),
             canceller};
}

Ctx Ctx::Shorter(int64_t timeout_ms) const {
  Ctx c = *this;
  c.deadline = std::min(deadline, Clock::now() + std::chrono::milliseconds(timeout_ms));
  return c;
}

bool Ctx::Done() const {
  return Clock::now() >= deadline || (canceller && canceller->Cancelled());
}

int64_t Ctx::RemainingMs() const {
  const auto now = Clock::now();
  if (now >= deadline) return 0;
  return std::chrono::duration_cast<std::chrono::milliseconds>(deadline - now).count();
}

bool Sleep(const Ctx& ctx, int64_t ms) {
  const auto want = Clock::now() + std::chrono::milliseconds(std::max<int64_t>(ms, 0));
  const auto until = std::min(want, ctx.deadline);
  if (ctx.canceller) {
    if (!ctx.canceller->WaitUntil(until)) return false;
  } else {
    std::this_thread::sleep_until(until);
  }
  return want <= ctx.deadline;
}

}

#pragma once

/// @file shared_area.h
/// @brief The session state every instance of one software line shares on a Windows logon: a
/// named section and a named mutex in the Local\ namespace, laid out exactly as the Go SDK lays
/// them out, so instances built on either SDK share one session.

#include <windows.h>

#include <array>
#include <cstdint>
#include <mutex>
#include <string>
#include <string_view>

#include "session/cancel.h"
#include "session/error.h"

namespace hexlm {

/// Derives the 32-byte shared-memory v2 MAC/masking key for one Windows user SID and software
/// line: SHA-256("hexlm/ipc/v2\0" || user_sid_utf8 || "\0" || software_id).
std::string DeriveIpcKey(std::string_view user_sid_utf8, std::string_view software_id);

/// A view of the 320 shared bytes (layout v2). Fields are little-endian at fixed offsets, session
/// keys are XOR-masked with per-session salt, and bytes 0..287 are authenticated by an HMAC-SHA256
/// tag in bytes 288..319. Read and write it only while holding the area's lock. Not owning;
/// copyable.
class SharedState {
 public:
  static constexpr uint32_t kMagic = 0x534D4C48;  // "HLMS"
  static constexpr uint32_t kLayout = 2;
  static constexpr size_t kSize = 320;
  static constexpr size_t kSessionIdMax = 126;
  static constexpr uint64_t kMinHeartbeatMs = 1'000;
  static constexpr uint64_t kMaxHeartbeatMs = 3'600'000;
  static constexpr uint64_t kMinTtlMs = 1'000;
  static constexpr uint64_t kMaxTtlMs = 86'400'000;

  SharedState(uint8_t* bytes, std::string_view ipc_key) : b_(bytes), ipc_key_(ipc_key) {}

  /// Lays down an empty authenticated area unless it already carries this magic, layout, and a
  /// valid HMAC tag.
  void Init();
  /// Constant-time verification of magic, layout, and HMAC-SHA256 tag over bytes 0..287 without
  /// mutating the buffer.
  bool VerifyTag() const;
  uint64_t Generation() const;
  uint32_t Instances() const;
  /// Verifies the tag first; resets a corrupted block and returns false rather than trusting it.
  bool Active() const;
  int64_t LastBeatMs() const;
  void SetInstances(uint32_t n);
  void SetLastBeatMs(int64_t ms);
  /// Hands out the next client-to-server sequence number.
  uint64_t NextSeq();

  struct Session {
    std::string id;
    std::string session_key;  ///< 32 bytes.
    std::string sign_key;     ///< 32 bytes.
    uint64_t heartbeat_ms = 0;
    uint64_t ttl_ms = 0;
  };
  /// Verifies the tag and unmasks the live session keys. Clamps heartbeat_ms to
  /// [1000, 3600000] and ttl_ms to [1000, 86400000]. Returns an empty Session on tag failure
  /// (resetting the corrupted block) or inactivity.
  Session ReadSession() const;
  /// Publishes a new session to every instance: a new generation, sequence numbers from zero,
  /// no heartbeat yet, a fresh random salt, masked keys, and an updated tag. An ID past 126 bytes
  /// is cut.
  void SetSession(std::string_view id, std::string_view session_key, std::string_view sign_key,
                  uint64_t heartbeat_ms, uint64_t ttl_ms);
  /// Drops the session for every instance, wipes its masked keys, ID, and salt, and updates tag.
  void EndSession();

  const uint8_t* bytes() const { return b_; }

 private:
  uint64_t U64(size_t off) const;
  uint32_t U32(size_t off) const;
  void Put64(size_t off, uint64_t v) const;
  void Put32(size_t off, uint32_t v) const;
  bool ComputeTag(std::string& tag) const;
  void UpdateTag() const;
  void Reset() const;

  uint8_t* b_;
  std::string_view ipc_key_;
};

/// The instance lock, held for the life of the object; releases on destruction. Must be
/// destroyed on the thread that took it, since a Windows mutex belongs to a thread.
class AreaLock {
 public:
  AreaLock() = default;
  AreaLock(AreaLock&& other) noexcept
      : mutex_(other.mutex_), local_lock_(std::move(other.local_lock_)) {
    other.mutex_ = nullptr;
  }
  AreaLock& operator=(AreaLock&& other) noexcept {
    if (this != &other) {
      Unlock();
      mutex_ = other.mutex_;
      other.mutex_ = nullptr;
      local_lock_ = std::move(other.local_lock_);
    }
    return *this;
  }
  AreaLock(const AreaLock&) = delete;
  AreaLock& operator=(const AreaLock&) = delete;
  ~AreaLock() { Unlock(); }
  void Unlock();
  bool held() const { return mutex_ != nullptr || local_lock_.owns_lock(); }

 private:
  friend class SharedArea;
  explicit AreaLock(HANDLE mutex) : mutex_(mutex) {}
  explicit AreaLock(std::unique_lock<std::timed_mutex> local_lock)
      : local_lock_(std::move(local_lock)) {}
  HANDLE mutex_ = nullptr;
  std::unique_lock<std::timed_mutex> local_lock_;
};

/// The mapped section and its mutex, or an isolated process-local buffer when isolate is true.
/// Thread-safe to lock from several threads.
class SharedArea {
 public:
  SharedArea() = default;
  SharedArea(const SharedArea&) = delete;
  SharedArea& operator=(const SharedArea&) = delete;
  ~SharedArea();

  /// Maps Local\HexLM-<line>-session and opens Local\HexLM-<line>-lock with an explicit
  /// owner-only DACL and Medium Integrity label, or creates a purely process-local area when
  /// isolate is true. Initializes the area under the lock.
  Error Open(std::string_view software_id, bool isolate = false);
  /// Waits for the lock in short slices so ctx can end the wait. A mutex abandoned by an
  /// instance that died counts as taken.
  Error Lock(const Ctx& ctx, AreaLock& out);
  /// The bytes; read and write only under the lock.
  SharedState state() { return SharedState(view_, ipc_key_); }

 private:
  void Close();

  bool isolated_ = false;
  HANDLE section_ = nullptr;
  HANDLE mutex_ = nullptr;
  uint8_t* view_ = nullptr;
  std::array<uint8_t, SharedState::kSize> local_buf_{};
  std::timed_mutex local_mu_;
  std::string ipc_key_;
};

/// The software ID reduced to the characters named objects and paths accept: ASCII letters,
/// digits, '-' and '_'.
std::string ObjectName(std::string_view software_id);

}

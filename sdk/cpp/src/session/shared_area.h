#pragma once

/// @file shared_area.h
/// @brief The session state every instance of one software line shares on a Windows logon: a
/// named section and a named mutex in the Local\ namespace, laid out exactly as the Go SDK lays
/// them out, so instances built on either SDK share one session.

#include <windows.h>

#include <cstdint>
#include <string>
#include <string_view>

#include "session/cancel.h"
#include "session/error.h"

namespace hexlm {

/// A view of the 256 shared bytes. Fields are little-endian at fixed offsets. Read and write it
/// only while holding the area's lock. Not owning; copyable.
class SharedState {
 public:
  static constexpr uint32_t kMagic = 0x534D4C48;  // "HLMS"
  static constexpr uint32_t kLayout = 1;
  static constexpr size_t kSize = 256;
  static constexpr size_t kSessionIdMax = 126;

  explicit SharedState(uint8_t* bytes) : b_(bytes) {}

  /// Lays down an empty area unless it already carries this magic and layout.
  void Init();
  uint64_t Generation() const;
  uint32_t Instances() const;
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
  Session ReadSession() const;
  /// Publishes a new session to every instance: a new generation, sequence numbers from zero,
  /// no heartbeat yet. An ID past 126 bytes is cut.
  void SetSession(std::string_view id, std::string_view session_key, std::string_view sign_key,
                  uint64_t heartbeat_ms, uint64_t ttl_ms);
  /// Drops the session for every instance and wipes its keys.
  void EndSession();

  const uint8_t* bytes() const { return b_; }

 private:
  uint64_t U64(size_t off) const;
  uint32_t U32(size_t off) const;
  void Put64(size_t off, uint64_t v);
  void Put32(size_t off, uint32_t v);

  uint8_t* b_;
};

/// The instance lock, held for the life of the object; releases on destruction. Must be
/// destroyed on the thread that took it, since a Windows mutex belongs to a thread.
class AreaLock {
 public:
  AreaLock() = default;
  AreaLock(AreaLock&& other) noexcept : mutex_(other.mutex_) { other.mutex_ = nullptr; }
  AreaLock& operator=(AreaLock&& other) noexcept {
    if (this != &other) {
      Unlock();
      mutex_ = other.mutex_;
      other.mutex_ = nullptr;
    }
    return *this;
  }
  AreaLock(const AreaLock&) = delete;
  AreaLock& operator=(const AreaLock&) = delete;
  ~AreaLock() { Unlock(); }
  void Unlock();
  bool held() const { return mutex_ != nullptr; }

 private:
  friend class SharedArea;
  explicit AreaLock(HANDLE mutex) : mutex_(mutex) {}
  HANDLE mutex_ = nullptr;
};

/// The mapped section and its mutex. Thread-safe to lock from several threads.
class SharedArea {
 public:
  SharedArea() = default;
  SharedArea(const SharedArea&) = delete;
  SharedArea& operator=(const SharedArea&) = delete;
  ~SharedArea();

  /// Maps Local\HexLM-<line>-session and opens Local\HexLM-<line>-lock, where <line> is the
  /// software ID reduced to letters, digits, '-' and '_'. Initializes the area under the lock.
  Error Open(std::string_view software_id);
  /// Waits for the lock in short slices so ctx can end the wait. A mutex abandoned by an
  /// instance that died counts as taken.
  Error Lock(const Ctx& ctx, AreaLock& out);
  /// The bytes; read and write only under the lock.
  SharedState state() { return SharedState(view_); }

 private:
  void Close();

  HANDLE section_ = nullptr;
  HANDLE mutex_ = nullptr;
  uint8_t* view_ = nullptr;
};

/// The software ID reduced to the characters named objects and paths accept: ASCII letters,
/// digits, '-' and '_'.
std::string ObjectName(std::string_view software_id);

}

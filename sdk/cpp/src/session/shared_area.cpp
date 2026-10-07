#include "session/shared_area.h"

#include <algorithm>
#include <cstring>

#include "util/text.h"

namespace hexlm {

namespace {

// Offsets of the Go SDK's sharedState; changing any of them splits the two SDKs apart.
constexpr size_t kOffMagic = 0;
constexpr size_t kOffLayout = 4;
constexpr size_t kOffGeneration = 8;
constexpr size_t kOffInstances = 16;
constexpr size_t kOffActive = 20;
constexpr size_t kOffSeq = 24;
constexpr size_t kOffLastBeat = 32;
constexpr size_t kOffHeartbeat = 40;
constexpr size_t kOffTtl = 48;
constexpr size_t kOffSessionKey = 64;
constexpr size_t kOffSignKey = 96;
constexpr size_t kOffIdLen = 128;
constexpr size_t kOffId = 130;
constexpr size_t kKeySize = 32;

}

uint64_t SharedState::U64(size_t off) const {
  uint64_t v = 0;
  for (int i = 7; i >= 0; i--) v = (v << 8) | b_[off + static_cast<size_t>(i)];
  return v;
}

uint32_t SharedState::U32(size_t off) const {
  uint32_t v = 0;
  for (int i = 3; i >= 0; i--) v = (v << 8) | b_[off + static_cast<size_t>(i)];
  return v;
}

void SharedState::Put64(size_t off, uint64_t v) {
  for (size_t i = 0; i < 8; i++) b_[off + i] = static_cast<uint8_t>(v >> (8 * i));
}

void SharedState::Put32(size_t off, uint32_t v) {
  for (size_t i = 0; i < 4; i++) b_[off + i] = static_cast<uint8_t>(v >> (8 * i));
}

void SharedState::Init() {
  if (U32(kOffMagic) == kMagic && U32(kOffLayout) == kLayout) return;
  std::memset(b_, 0, kSize);
  Put32(kOffMagic, kMagic);
  Put32(kOffLayout, kLayout);
}

uint64_t SharedState::Generation() const { return U64(kOffGeneration); }
uint32_t SharedState::Instances() const { return U32(kOffInstances); }
bool SharedState::Active() const { return U32(kOffActive) == 1; }
int64_t SharedState::LastBeatMs() const { return static_cast<int64_t>(U64(kOffLastBeat)); }
void SharedState::SetInstances(uint32_t n) { Put32(kOffInstances, n); }
void SharedState::SetLastBeatMs(int64_t ms) { Put64(kOffLastBeat, static_cast<uint64_t>(ms)); }

uint64_t SharedState::NextSeq() {
  const uint64_t seq = U64(kOffSeq) + 1;
  Put64(kOffSeq, seq);
  return seq;
}

SharedState::Session SharedState::ReadSession() const {
  const size_t n = std::min<size_t>(b_[kOffIdLen] | (b_[kOffIdLen + 1] << 8), kSessionIdMax);
  Session s;
  s.id.assign(reinterpret_cast<const char*>(b_ + kOffId), n);
  s.session_key.assign(reinterpret_cast<const char*>(b_ + kOffSessionKey), kKeySize);
  s.sign_key.assign(reinterpret_cast<const char*>(b_ + kOffSignKey), kKeySize);
  s.heartbeat_ms = U64(kOffHeartbeat);
  s.ttl_ms = U64(kOffTtl);
  return s;
}

void SharedState::SetSession(std::string_view id, std::string_view session_key,
                             std::string_view sign_key, uint64_t heartbeat_ms, uint64_t ttl_ms) {
  Put64(kOffGeneration, Generation() + 1);
  Put32(kOffActive, 1);
  Put64(kOffSeq, 0);
  Put64(kOffLastBeat, 0);
  Put64(kOffHeartbeat, heartbeat_ms);
  Put64(kOffTtl, ttl_ms);
  std::memset(b_ + kOffSessionKey, 0, 2 * kKeySize);
  std::memcpy(b_ + kOffSessionKey, session_key.data(), std::min(session_key.size(), kKeySize));
  std::memcpy(b_ + kOffSignKey, sign_key.data(), std::min(sign_key.size(), kKeySize));
  const size_t n = std::min(id.size(), kSessionIdMax);
  b_[kOffIdLen] = static_cast<uint8_t>(n & 0xFF);
  b_[kOffIdLen + 1] = static_cast<uint8_t>(n >> 8);
  // Go copies the cut ID over the field without clearing what follows; the length bounds it.
  std::memcpy(b_ + kOffId, id.data(), n);
}

void SharedState::EndSession() {
  Put64(kOffGeneration, Generation() + 1);
  Put32(kOffActive, 0);
  SecureZeroMemory(b_ + kOffSessionKey, kOffId + kSessionIdMax - kOffSessionKey);
}

void AreaLock::Unlock() {
  if (mutex_) {
    ReleaseMutex(mutex_);
    mutex_ = nullptr;
  }
}

SharedArea::~SharedArea() { Close(); }

void SharedArea::Close() {
  if (view_) UnmapViewOfFile(view_);
  if (mutex_) CloseHandle(mutex_);
  if (section_) CloseHandle(section_);
  view_ = nullptr;
  mutex_ = section_ = nullptr;
}

Error SharedArea::Open(std::string_view software_id) {
  Close();
  // Local\ keeps both objects inside the current logon session, so they never cross users. The
  // section disappears when the last instance closes its handles.
  const std::wstring base = L"Local\\HexLM-" + util::Widen(ObjectName(software_id));
  section_ = CreateFileMappingW(INVALID_HANDLE_VALUE, nullptr, PAGE_READWRITE, 0,
                                static_cast<DWORD>(SharedState::kSize),
                                (base + L"-session").c_str());
  if (!section_) {
    return Error::Of(ErrorCode::kSystem,
                     "CreateFileMapping failed with " + std::to_string(GetLastError()));
  }
  view_ = static_cast<uint8_t*>(
      MapViewOfFile(section_, FILE_MAP_WRITE, 0, 0, SharedState::kSize));
  if (!view_) {
    const DWORD code = GetLastError();
    Close();
    return Error::Of(ErrorCode::kSystem, "MapViewOfFile failed with " + std::to_string(code));
  }
  mutex_ = CreateMutexW(nullptr, FALSE, (base + L"-lock").c_str());
  if (!mutex_) {
    const DWORD code = GetLastError();
    Close();
    return Error::Of(ErrorCode::kSystem, "CreateMutex failed with " + std::to_string(code));
  }
  AreaLock lock;
  if (Error err = Lock(Ctx::WithTimeout(INT32_MAX), lock); !err.ok()) {
    Close();
    return err;
  }
  state().Init();
  return Error{};
}

Error SharedArea::Lock(const Ctx& ctx, AreaLock& out) {
  for (;;) {
    switch (WaitForSingleObject(mutex_, 100)) {
      case WAIT_OBJECT_0:
      case WAIT_ABANDONED:
        out = AreaLock(mutex_);
        return Error{};
      case WAIT_TIMEOUT:
        if (ctx.Done()) return Error::Of(ErrorCode::kCancelled, "waiting for the instance lock");
        break;
      default:
        return Error::Of(ErrorCode::kSystem,
                         "waiting for the instance lock failed with " +
                             std::to_string(GetLastError()));
    }
  }
}

std::string ObjectName(std::string_view software_id) {
  std::string out;
  for (char c : software_id) {
    if (c == '-' || c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') ||
        (c >= 'A' && c <= 'Z')) {
      out.push_back(c);
    }
  }
  return out;
}

}

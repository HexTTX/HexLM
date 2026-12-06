#include "session/shared_area.h"

#include <sddl.h>

#pragma comment(lib, "advapi32.lib")

#include <algorithm>
#include <chrono>
#include <cstring>
#include <vector>

#include "crypto/primitives.h"
#include "util/text.h"

namespace hexlm {

namespace {

// Offsets of the Go SDK's sharedState v2; changing any of them splits the two SDKs apart.
constexpr size_t kOffMagic = 0;
constexpr size_t kOffLayout = 4;
constexpr size_t kOffGeneration = 8;
constexpr size_t kOffInstances = 16;
constexpr size_t kOffActive = 20;
constexpr size_t kOffSeq = 24;
constexpr size_t kOffLastBeat = 32;
constexpr size_t kOffHeartbeat = 40;
constexpr size_t kOffTtl = 48;
constexpr size_t kOffReserved = 56;
constexpr size_t kOffSessionKey = 64;
constexpr size_t kOffSignKey = 96;
constexpr size_t kOffIdLen = 128;
constexpr size_t kOffId = 130;
constexpr size_t kOffSalt = 256;
constexpr size_t kOffTag = 288;
constexpr size_t kKeySize = 32;
constexpr size_t kSaltSize = 32;
constexpr size_t kTagSize = 32;

constexpr std::string_view kIpcV2Prefix("hexlm/ipc/v2\0", 13);

bool CurrentUserSid(std::wstring& wide_sid, std::string& utf8_sid) {
  HANDLE token = nullptr;
  if (!OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &token)) return false;
  struct TokenCloser {
    HANDLE h;
    ~TokenCloser() { CloseHandle(h); }
  } closer{token};
  DWORD needed = 0;
  GetTokenInformation(token, TokenUser, nullptr, 0, &needed);
  if (needed == 0) return false;
  std::vector<uint8_t> buf(needed);
  if (!GetTokenInformation(token, TokenUser, buf.data(), needed, &needed)) return false;
  const auto* user = reinterpret_cast<const TOKEN_USER*>(buf.data());
  LPWSTR sid_str = nullptr;
  if (!ConvertSidToStringSidW(user->User.Sid, &sid_str) || !sid_str) return false;
  wide_sid.assign(sid_str);
  LocalFree(sid_str);
  utf8_sid = util::Narrow(wide_sid);
  return !utf8_sid.empty();
}

bool DeriveMasks(std::string_view ipc_key, const uint8_t* salt, std::string& mask0,
                 std::string& mask1) {
  const std::string_view salt_view(reinterpret_cast<const char*>(salt), kSaltSize);
  return crypto::HmacSha256(ipc_key, {"mask0", salt_view}, mask0) && mask0.size() == kKeySize &&
         crypto::HmacSha256(ipc_key, {"mask1", salt_view}, mask1) && mask1.size() == kKeySize;
}

}

std::string DeriveIpcKey(std::string_view user_sid_utf8, std::string_view software_id) {
  std::string input;
  input.reserve(kIpcV2Prefix.size() + user_sid_utf8.size() + 1 + software_id.size());
  input.append(kIpcV2Prefix);
  input.append(user_sid_utf8);
  input.push_back('\0');
  input.append(software_id);
  std::string digest;
  crypto::Sha256(input, digest);
  crypto::Wipe(input);
  return digest;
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

void SharedState::Put64(size_t off, uint64_t v) const {
  for (size_t i = 0; i < 8; i++) b_[off + i] = static_cast<uint8_t>(v >> (8 * i));
}

void SharedState::Put32(size_t off, uint32_t v) const {
  for (size_t i = 0; i < 4; i++) b_[off + i] = static_cast<uint8_t>(v >> (8 * i));
}

bool SharedState::ComputeTag(std::string& tag) const {
  if (!b_ || ipc_key_.size() != kKeySize) return false;
  const std::string_view body(reinterpret_cast<const char*>(b_), kOffTag);
  return crypto::HmacSha256(ipc_key_, {body}, tag) && tag.size() == kTagSize;
}

void SharedState::UpdateTag() const {
  std::string tag;
  if (ComputeTag(tag)) {
    std::memcpy(b_ + kOffTag, tag.data(), kTagSize);
  }
}

bool SharedState::VerifyTag() const {
  if (!b_ || ipc_key_.size() != kKeySize) return false;
  if (U32(kOffMagic) != kMagic || U32(kOffLayout) != kLayout) return false;
  std::string want;
  if (!ComputeTag(want)) return false;
  const std::string_view got(reinterpret_cast<const char*>(b_ + kOffTag), kTagSize);
  return crypto::ConstantTimeEqual(want, got);
}

void SharedState::Reset() const {
  if (!b_) return;
  SecureZeroMemory(b_, kSize);
  Put32(kOffMagic, kMagic);
  Put32(kOffLayout, kLayout);
  UpdateTag();
}

void SharedState::Init() {
  if (VerifyTag()) return;
  Reset();
}

uint64_t SharedState::Generation() const {
  if (!VerifyTag()) return 0;
  return U64(kOffGeneration);
}

uint32_t SharedState::Instances() const {
  if (!VerifyTag()) return 0;
  return U32(kOffInstances);
}

bool SharedState::Active() const {
  if (!VerifyTag()) {
    Reset();
    return false;
  }
  return U32(kOffActive) == 1;
}

int64_t SharedState::LastBeatMs() const {
  if (!VerifyTag()) return 0;
  return static_cast<int64_t>(U64(kOffLastBeat));
}

void SharedState::SetInstances(uint32_t n) {
  if (!VerifyTag()) Reset();
  Put32(kOffInstances, n);
  UpdateTag();
}

void SharedState::SetLastBeatMs(int64_t ms) {
  if (!VerifyTag()) Reset();
  Put64(kOffLastBeat, static_cast<uint64_t>(ms));
  UpdateTag();
}

uint64_t SharedState::NextSeq() {
  if (!VerifyTag()) Reset();
  const uint64_t seq = U64(kOffSeq) + 1;
  Put64(kOffSeq, seq);
  UpdateTag();
  return seq;
}

SharedState::Session SharedState::ReadSession() const {
  if (!VerifyTag()) {
    Reset();
    return Session{};
  }
  if (U32(kOffActive) != 1) return Session{};
  std::string mask0, mask1;
  if (!DeriveMasks(ipc_key_, b_ + kOffSalt, mask0, mask1)) {
    crypto::Wipe(mask0);
    crypto::Wipe(mask1);
    return Session{};
  }
  const size_t n = std::min<size_t>(b_[kOffIdLen] | (b_[kOffIdLen + 1] << 8), kSessionIdMax);
  Session s;
  s.id.assign(reinterpret_cast<const char*>(b_ + kOffId), n);
  s.session_key.resize(kKeySize);
  s.sign_key.resize(kKeySize);
  for (size_t i = 0; i < kKeySize; i++) {
    s.session_key[i] = static_cast<char>(b_[kOffSessionKey + i] ^ static_cast<uint8_t>(mask0[i]));
    s.sign_key[i] = static_cast<char>(b_[kOffSignKey + i] ^ static_cast<uint8_t>(mask1[i]));
  }
  crypto::Wipe(mask0);
  crypto::Wipe(mask1);
  s.heartbeat_ms = std::clamp(U64(kOffHeartbeat), kMinHeartbeatMs, kMaxHeartbeatMs);
  s.ttl_ms = std::clamp(U64(kOffTtl), kMinTtlMs, kMaxTtlMs);
  return s;
}

void SharedState::SetSession(std::string_view id, std::string_view session_key,
                             std::string_view sign_key, uint64_t heartbeat_ms, uint64_t ttl_ms) {
  if (!VerifyTag()) Reset();
  Put64(kOffGeneration, U64(kOffGeneration) + 1);
  Put32(kOffActive, 1);
  Put64(kOffSeq, 0);
  Put64(kOffLastBeat, 0);
  Put64(kOffHeartbeat, heartbeat_ms);
  Put64(kOffTtl, ttl_ms);
  Put64(kOffReserved, 0);
  crypto::RandomBytes(b_ + kOffSalt, kSaltSize);
  std::string mask0, mask1;
  const bool masked = DeriveMasks(ipc_key_, b_ + kOffSalt, mask0, mask1);
  std::memset(b_ + kOffSessionKey, 0, 2 * kKeySize);
  std::memcpy(b_ + kOffSessionKey, session_key.data(), std::min(session_key.size(), kKeySize));
  std::memcpy(b_ + kOffSignKey, sign_key.data(), std::min(sign_key.size(), kKeySize));
  if (masked) {
    for (size_t i = 0; i < kKeySize; i++) {
      b_[kOffSessionKey + i] ^= static_cast<uint8_t>(mask0[i]);
      b_[kOffSignKey + i] ^= static_cast<uint8_t>(mask1[i]);
    }
  }
  crypto::Wipe(mask0);
  crypto::Wipe(mask1);
  const size_t n = std::min(id.size(), kSessionIdMax);
  b_[kOffIdLen] = static_cast<uint8_t>(n & 0xFF);
  b_[kOffIdLen + 1] = static_cast<uint8_t>(n >> 8);
  std::memset(b_ + kOffId, 0, kSessionIdMax);
  std::memcpy(b_ + kOffId, id.data(), n);
  UpdateTag();
}

void SharedState::EndSession() {
  if (!VerifyTag()) {
    Reset();
    return;
  }
  Put64(kOffGeneration, U64(kOffGeneration) + 1);
  Put32(kOffActive, 0);
  Put64(kOffSeq, 0);
  Put64(kOffLastBeat, 0);
  Put64(kOffHeartbeat, 0);
  Put64(kOffTtl, 0);
  Put64(kOffReserved, 0);
  SecureZeroMemory(b_ + kOffSessionKey, kOffTag - kOffSessionKey);
  UpdateTag();
}

void AreaLock::Unlock() {
  if (mutex_) {
    ReleaseMutex(mutex_);
    mutex_ = nullptr;
  }
  if (local_lock_.owns_lock()) {
    local_lock_.unlock();
  }
}

SharedArea::~SharedArea() { Close(); }

void SharedArea::Close() {
  if (isolated_) {
    SecureZeroMemory(local_buf_.data(), local_buf_.size());
    view_ = nullptr;
    isolated_ = false;
  } else {
    if (view_) UnmapViewOfFile(view_);
    if (mutex_) CloseHandle(mutex_);
    if (section_) CloseHandle(section_);
    view_ = nullptr;
    mutex_ = section_ = nullptr;
  }
  crypto::Wipe(ipc_key_);
}

Error SharedArea::Open(std::string_view software_id, bool isolate) {
  Close();
  if (isolate) {
    ipc_key_.assign(kKeySize, '\0');
    if (!crypto::RandomBytes(ipc_key_.data(), ipc_key_.size())) {
      Close();
      return Error::Of(ErrorCode::kSystem, "generating isolated IPC key failed");
    }
    SecureZeroMemory(local_buf_.data(), local_buf_.size());
    view_ = local_buf_.data();
    isolated_ = true;
    AreaLock lock;
    if (Error err = Lock(Ctx::WithTimeout(INT32_MAX), lock); !err.ok()) {
      Close();
      return err;
    }
    state().Init();
    return Error{};
  }

  std::wstring wide_sid;
  std::string utf8_sid;
  if (!CurrentUserSid(wide_sid, utf8_sid)) {
    return Error::Of(ErrorCode::kSystem,
                     "reading process user SID failed with " + std::to_string(GetLastError()));
  }
  ipc_key_ = DeriveIpcKey(utf8_sid, software_id);
  if (ipc_key_.size() != kKeySize) {
    Close();
    return Error::Of(ErrorCode::kSystem, "deriving IPC key failed");
  }

  // Restrict both named objects to the current user SID with a Medium Integrity NO_WRITE_UP
  // label so sandboxed/low-integrity or foreign-user processes cannot open or tamper with them.
  const std::wstring sddl = L"D:P(A;;GA;;;" + wide_sid + L")S:(ML;;NW;;;ME)";
  PSECURITY_DESCRIPTOR sd = nullptr;
  if (!ConvertStringSecurityDescriptorToSecurityDescriptorW(sddl.c_str(), SDDL_REVISION_1, &sd,
                                                            nullptr) ||
      !sd) {
    const DWORD code = GetLastError();
    Close();
    return Error::Of(ErrorCode::kSystem,
                     "ConvertStringSecurityDescriptorToSecurityDescriptorW failed with " +
                         std::to_string(code));
  }
  struct SdGuard {
    PSECURITY_DESCRIPTOR p;
    ~SdGuard() {
      if (p) LocalFree(p);
    }
  } sd_guard{sd};
  SECURITY_ATTRIBUTES sa{sizeof sa, sd, FALSE};

  // Local\ keeps both objects inside the current logon session, so they never cross users. The
  // section disappears when the last instance closes its handles.
  const std::wstring base = L"Local\\HexLM-" + util::Widen(ObjectName(software_id));
  section_ = CreateFileMappingW(INVALID_HANDLE_VALUE, &sa, PAGE_READWRITE, 0,
                                static_cast<DWORD>(SharedState::kSize),
                                (base + L"-session").c_str());
  if (!section_) {
    const DWORD code = GetLastError();
    Close();
    return Error::Of(ErrorCode::kSystem, "CreateFileMapping failed with " + std::to_string(code));
  }
  view_ = static_cast<uint8_t*>(
      MapViewOfFile(section_, FILE_MAP_WRITE, 0, 0, SharedState::kSize));
  if (!view_) {
    const DWORD code = GetLastError();
    Close();
    return Error::Of(ErrorCode::kSystem, "MapViewOfFile failed with " + std::to_string(code));
  }
  mutex_ = CreateMutexW(&sa, FALSE, (base + L"-lock").c_str());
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
  if (isolated_) {
    for (;;) {
      std::unique_lock<std::timed_mutex> lk(local_mu_, std::defer_lock);
      if (lk.try_lock_for(std::chrono::milliseconds(100))) {
        out = AreaLock(std::move(lk));
        return Error{};
      }
      if (ctx.Done()) return Error::Of(ErrorCode::kCancelled, "waiting for the instance lock");
    }
  }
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

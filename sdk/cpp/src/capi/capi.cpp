// The C interface over the session runtime: JSON in and out, callbacks for what the host does.
#include "hexlm/hexlm.h"

#include <windows.h>

#include <algorithm>
#include <cstddef>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <map>
#include <memory>
#include <new>
#include <string>
#include <utility>
#include <vector>

#include "crypto/primitives.h"
#include "session/client.h"
#ifdef HEXLM_ENABLE_SOFTDOG
#include "session/softdog.h"
#endif
#include "util/base64.h"
#include "util/json.h"
#include "util/text.h"
#include "wire/frame.h"

struct hexlm_client {
  std::unique_ptr<hexlm::Client> client;
  hexlm_hooks hooks{};
};

namespace {

using hexlm::Error;
using hexlm::ErrorCode;
using hexlm::json::Value;

constexpr int64_t kDefaultTimeoutMs = 60'000;
// A third-party sign-in waits for a person to scan and confirm.
constexpr int64_t kDefaultOAuthTimeoutMs = 300'000;
// Cap in-memory downloads so a misbehaving transfer endpoint cannot exhaust host memory.
constexpr size_t kMaxInMemoryDownloadBytes = 64u << 20;

void WipeString(std::string& s) {
  if (!s.empty()) SecureZeroMemory(s.data(), s.size());
  s.clear();
}

// Scrubs every string leaf in a mutable JSON value tree before it leaves scope.
void WipeJsonStrings(Value& v) {
  if (v.IsString()) {
    auto& s = const_cast<std::string&>(v.AsString());
    WipeString(s);
    return;
  }
  if (v.IsArray()) {
    auto& items = const_cast<std::vector<Value>&>(v.Items());
    for (Value& item : items) WipeJsonStrings(item);
    return;
  }
  if (v.IsObject()) {
    auto& members = const_cast<std::vector<std::pair<std::string, Value>>&>(v.Members());
    for (auto& entry : members) WipeJsonStrings(entry.second);
  }
}

struct ScopedStringWipe {
  std::string& s;
  ~ScopedStringWipe() { WipeString(s); }
};

struct ScopedJsonWipe {
  Value& v;
  ~ScopedJsonWipe() { WipeJsonStrings(v); }
};

struct ScopedOptionsWipe {
  hexlm::SignInOptions& opts;
  ~ScopedOptionsWipe() { WipeString(opts.rebind_code); }
};

struct ScopedIdentityWipe {
  hexlm::pb::IdentityPlain& plain;
  ~ScopedIdentityWipe() {
    WipeString(plain.rebind_code);
    WipeString(plain.inner_nonce);
    if (plain.account) {
      WipeString(plain.account->user_pass);
      WipeString(plain.account->verify_code);
      WipeString(plain.account->human_proof);
    }
    if (plain.one_card) WipeString(plain.one_card->card_number);
    if (plain.oauth) WipeString(plain.oauth->auth_ticket);
  }
};

struct ScopedDailyWipe {
  hexlm::pb::DailyPlain& plain;
  ~ScopedDailyWipe() {
    if (plain.change_pass) {
      WipeString(plain.change_pass->old_pass);
      WipeString(plain.change_pass->new_pass);
    }
    if (plain.redeem) WipeString(plain.redeem->card_code);
    if (plain.oauth_unbind) WipeString(plain.oauth_unbind->native_proof);
    if (plain.cred_store) {
      for (auto& entry : plain.cred_store->fields) WipeString(entry.second);
    }
    if (plain.oauth_bind) WipeString(plain.oauth_bind->auth_ticket);
  }
};

struct ScopedDailyResultWipe {
  hexlm::pb::DailyResult& out;
  ~ScopedDailyResultWipe() {
    if (out.cred_fetch) {
      for (auto& entry : out.cred_fetch->fields) WipeString(entry.second);
    }
  }
};

// Exclusive sibling temp file that renames into place while still holding the handle.
class ExclusiveTempFile {
 public:
  ExclusiveTempFile() = default;
  ExclusiveTempFile(const ExclusiveTempFile&) = delete;
  ExclusiveTempFile& operator=(const ExclusiveTempFile&) = delete;
  ~ExclusiveTempFile() { Abort(); }

  Error Open(const std::filesystem::path& path, const std::string& display_path) {
    Abort();
    std::error_code ec;
    target_ = std::filesystem::absolute(path, ec);
    if (ec || target_.empty() || target_.filename().empty()) {
      return Error::Of(ErrorCode::kInvalidArgument, "invalid path " + display_path);
    }
    target_.make_preferred();
    static const wchar_t kHex[] = L"0123456789abcdef";
    for (int attempt = 0; attempt < 16; attempt++) {
      uint8_t rnd[8] = {};
      if (!hexlm::crypto::RandomBytes(rnd, sizeof rnd)) {
        return Error::Of(ErrorCode::kSystem, "no randomness for " + display_path);
      }
      std::wstring name = target_.native() + L".part.";
      name.reserve(name.size() + sizeof(rnd) * 2);
      for (uint8_t b : rnd) {
        name.push_back(kHex[b >> 4]);
        name.push_back(kHex[b & 15]);
      }
      HANDLE h = CreateFileW(name.c_str(), GENERIC_WRITE | DELETE, 0, nullptr, CREATE_NEW,
                             FILE_ATTRIBUTE_NORMAL | FILE_FLAG_OPEN_REPARSE_POINT, nullptr);
      if (h != INVALID_HANDLE_VALUE) {
        handle_ = h;
        temp_ = std::move(name);
        return Error{};
      }
      const DWORD err = GetLastError();
      if (err != ERROR_FILE_EXISTS && err != ERROR_ALREADY_EXISTS) {
        return Error::Of(ErrorCode::kSystem,
                         "cannot write " + display_path + " (Win32 " + std::to_string(err) + ")");
      }
    }
    return Error::Of(ErrorCode::kSystem, "could not allocate temp file for " + display_path);
  }

  bool Write(std::string_view piece) {
    if (handle_ == INVALID_HANDLE_VALUE) return false;
    const char* ptr = piece.data();
    size_t remaining = piece.size();
    while (remaining > 0) {
      const DWORD chunk = static_cast<DWORD>(std::min<size_t>(remaining, 1u << 20));
      DWORD wrote = 0;
      if (!WriteFile(handle_, ptr, chunk, &wrote, nullptr) || wrote == 0) {
        write_error_ = GetLastError();
        return false;
      }
      ptr += wrote;
      remaining -= wrote;
    }
    return true;
  }

  DWORD write_error() const { return write_error_; }

  Error Commit(const std::string& display_path) {
    if (handle_ == INVALID_HANDLE_VALUE) {
      return Error::Of(ErrorCode::kSystem, "cannot flush " + display_path);
    }
    if (!FlushFileBuffers(handle_)) {
      const DWORD err = GetLastError();
      Abort();
      return Error::Of(ErrorCode::kSystem,
                       "cannot flush " + display_path + " (Win32 " + std::to_string(err) + ")");
    }
    const std::wstring dest_name = target_.native();
    const DWORD name_bytes = static_cast<DWORD>(dest_name.size() * sizeof(wchar_t));
    const size_t info_size =
        std::max<size_t>(sizeof(FILE_RENAME_INFO),
                         offsetof(FILE_RENAME_INFO, FileName) + static_cast<size_t>(name_bytes) +
                             sizeof(wchar_t));
    std::vector<uint8_t> rename_buf(info_size, 0);
    auto* rename_info = reinterpret_cast<FILE_RENAME_INFO*>(rename_buf.data());
    rename_info->ReplaceIfExists = TRUE;
    rename_info->RootDirectory = nullptr;
    rename_info->FileNameLength = name_bytes;
    std::memcpy(rename_info->FileName, dest_name.c_str(), name_bytes);
    if (!SetFileInformationByHandle(handle_, FileRenameInfo, rename_info,
                                    static_cast<DWORD>(rename_buf.size()))) {
      const DWORD err = GetLastError();
      Abort();
      return Error::Of(ErrorCode::kSystem,
                       "placing " + display_path + " failed with " + std::to_string(err));
    }
    HANDLE to_close = handle_;
    handle_ = INVALID_HANDLE_VALUE;
    temp_.clear();
    if (!CloseHandle(to_close)) {
      return Error::Of(ErrorCode::kSystem,
                       "closing " + display_path + " failed with " + std::to_string(GetLastError()));
    }
    return Error{};
  }

  void Abort() {
    if (handle_ == INVALID_HANDLE_VALUE) return;
    FILE_DISPOSITION_INFO disp{TRUE};
    const bool marked =
        SetFileInformationByHandle(handle_, FileDispositionInfo, &disp, sizeof disp) != 0;
    CloseHandle(handle_);
    handle_ = INVALID_HANDLE_VALUE;
    if (!marked && !temp_.empty()) DeleteFileW(temp_.c_str());
    temp_.clear();
  }

 private:
  HANDLE handle_ = INVALID_HANDLE_VALUE;
  std::filesystem::path target_;
  std::wstring temp_;
  DWORD write_error_ = 0;
};

const char* CodeName(ErrorCode code) {
  switch (code) {
    case ErrorCode::kOk: return "ok";
    case ErrorCode::kInvalidArgument: return "invalid_argument";
    case ErrorCode::kSignInRequired: return "sign_in_required";
    case ErrorCode::kNotSignedIn: return "not_signed_in";
    case ErrorCode::kClosed: return "closed";
    case ErrorCode::kRefused: return "refused";
    case ErrorCode::kNetwork: return "network";
    case ErrorCode::kNotFrame: return "not_frame";
    case ErrorCode::kBadResponse: return "bad_response";
    case ErrorCode::kCancelled: return "cancelled";
    case ErrorCode::kSystem: return "system";
    case ErrorCode::kHumanCheck: return "human_check";
    case ErrorCode::kTransferRefused: return "transfer_refused";
    case ErrorCode::kReleaseRejected: return "release_rejected";
    case ErrorCode::kEventInvalid: return "event_invalid";
    case ErrorCode::kPinMismatch: return "cert_pin_mismatch";
  }
  return "system";
}

// 0 for success, the server's status for a refusal, a negative SDK error otherwise.
int ResultCode(const Error& e) {
  switch (e.code) {
    case ErrorCode::kOk: return HEXLM_OK;
    case ErrorCode::kRefused:
    case ErrorCode::kHumanCheck: {
      const auto status = static_cast<int32_t>(e.status);
      // A refusal always carries a status from the frame header, a byte from 1 to 255.
      return status > 0 ? status : HEXLM_E_BAD_RESPONSE;
    }
    case ErrorCode::kInvalidArgument: return HEXLM_E_INVALID_ARGUMENT;
    case ErrorCode::kSignInRequired: return HEXLM_E_SIGN_IN_REQUIRED;
    case ErrorCode::kNotSignedIn: return HEXLM_E_NOT_SIGNED_IN;
    case ErrorCode::kClosed: return HEXLM_E_CLOSED;
    case ErrorCode::kNetwork: return HEXLM_E_NETWORK;
    case ErrorCode::kNotFrame: return HEXLM_E_NOT_FRAME;
    case ErrorCode::kBadResponse: return HEXLM_E_BAD_RESPONSE;
    case ErrorCode::kCancelled: return HEXLM_E_CANCELLED;
    case ErrorCode::kSystem: return HEXLM_E_SYSTEM;
    case ErrorCode::kTransferRefused: return HEXLM_E_TRANSFER_REFUSED;
    case ErrorCode::kReleaseRejected: return HEXLM_E_RELEASE_REJECTED;
    case ErrorCode::kEventInvalid: return HEXLM_E_EVENT_INVALID;
    case ErrorCode::kPinMismatch: return HEXLM_E_CERT_PIN_MISMATCH;
  }
  return HEXLM_E_SYSTEM;
}

const char* CategoryName(hexlm::pb::Status status) {
  switch (hexlm::wire::CategoryOf(status)) {
    case hexlm::wire::Category::kSuccess: return "success";
    case hexlm::wire::Category::kFrameProtocol: return "frame_protocol";
    case hexlm::wire::Category::kAuthSession: return "auth_session";
    case hexlm::wire::Category::kBizLogic: return "biz_logic";
    case hexlm::wire::Category::kRateRisk: return "rate_risk";
    case hexlm::wire::Category::kInternalError: return "internal_error";
  }
  return "internal_error";
}

Value ErrorJson(const Error& e) {
  Value v = Value::Object();
  v.Set("code", Value(CodeName(e.code)));
  if (e.status != hexlm::pb::Status::kSuccess) {
    v.Set("status", Value::FromInt(static_cast<int32_t>(e.status)));
    v.Set("category", Value(CategoryName(e.status)));
  }
  if (e.reject) v.Set("reject", e.reject->ToJson());
  if (e.http_status) v.Set("http_status", Value::FromInt(e.http_status));
  if (e.retry_after_ms) v.Set("retry_after_ms", Value::FromInt(e.retry_after_ms));
  if (!e.detail.empty()) v.Set("detail", Value(e.detail));
  return v;
}

char* Copy(const std::string& text) {
  char* out = new (std::nothrow) char[text.size() + 1];
  if (out) std::memcpy(out, text.c_str(), text.size() + 1);
  return out;
}

// Hands a result or an error back and returns the call's code.
int Finish(const Error& err, const Value& result, char** response) {
  if (response) {
    std::string dumped = err.ok() ? result.Dump() : ErrorJson(err).Dump();
    ScopedStringWipe wipe_dumped{dumped};
    *response = Copy(dumped);
  }
  return ResultCode(err);
}

Error Invalid(std::string detail) { return Error::Of(ErrorCode::kInvalidArgument, std::move(detail)); }

std::string Str(const Value& v, const char* key) {
  const Value* x = v.Get(key);
  return x && x->IsString() ? x->AsString() : std::string();
}

bool Bool(const Value& v, const char* key) {
  const Value* x = v.Get(key);
  return x && x->IsBool() && x->AsBool();
}

int64_t Int(const Value& v, const char* key, int64_t fallback) {
  const Value* x = v.Get(key);
  int64_t n = fallback;
  if (x && !x->IsNull()) x->ToInt(n);
  return n;
}

void Emit(const hexlm_hooks& hooks, const Value& event) {
  if (hooks.on_event) hooks.on_event(hooks.user, event.Dump().c_str());
}

class HookDog final : public hexlm::Dog {
 public:
  HookDog(hexlm_hooks hooks, std::string key_ver, std::string public_key)
      : hooks_(hooks), key_ver_(std::move(key_ver)), public_key_(std::move(public_key)) {}
  std::string KeyVer() const override { return key_ver_; }
  std::string PublicKey() const override { return public_key_; }
  bool Sign(const std::string& message, std::string& signature) override {
    uint8_t sig[64] = {};
    if (!hooks_.dog_sign(hooks_.user, reinterpret_cast<const uint8_t*>(message.data()),
                         message.size(), sig)) {
      return false;
    }
    signature.assign(reinterpret_cast<const char*>(sig), sizeof sig);
    return true;
  }

 private:
  hexlm_hooks hooks_;
  std::string key_ver_;
  std::string public_key_;
};

class HookStore final : public hexlm::Store {
 public:
  explicit HookStore(hexlm_hooks hooks) : hooks_(hooks) {}

  Error Load(std::string& data, bool& found) override {
    found = false;
    std::string buffer(4096, '\0');
    ScopedStringWipe wipe_buf{buffer};
    for (int round = 0; round < 2; round++) {
      size_t length = 0;
      const int rc = hooks_.store_load(hooks_.user, reinterpret_cast<uint8_t*>(buffer.data()),
                                       buffer.size(), &length);
      if (rc == 1) return Error{};
      if (rc != 0) return Error::Of(ErrorCode::kSystem, "the host store failed to load");
      if (length <= buffer.size()) {
        buffer.resize(length);
        data = std::move(buffer);
        found = true;
        return Error{};
      }
      WipeString(buffer);
      buffer.assign(length, '\0');
    }
    return Error::Of(ErrorCode::kSystem, "the host store keeps changing size");
  }

  Error Save(std::string_view data) override {
    return hooks_.store_save(hooks_.user, reinterpret_cast<const uint8_t*>(data.data()),
                             data.size()) == 0
               ? Error{}
               : Error::Of(ErrorCode::kSystem, "the host store failed to save");
  }

  Error Delete() override {
    return hooks_.store_delete(hooks_.user) == 0
               ? Error{}
               : Error::Of(ErrorCode::kSystem, "the host store failed to delete");
  }

 private:
  hexlm_hooks hooks_;
};

Error BuildConfig(const Value& v, const hexlm_hooks& hooks, hexlm::Config& cfg) {
  if (!v.IsObject()) return Invalid("config is not a JSON object");
  cfg.server_url = Str(v, "server_url");
  cfg.software_id = Str(v, "software_id");
  cfg.version_id = Str(v, "version_id");
  cfg.version_key = Str(v, "version_key");
  cfg.app_version = Str(v, "app_version");
  cfg.platform = Str(v, "platform");
  cfg.version_code = Int(v, "version_code", 0);
  cfg.code_sign_key = Str(v, "code_sign_key");
  if (const Value* epoch = v.Get("min_manifest_epoch"); epoch && !epoch->IsNull()) {
    if (!epoch->ToInt(cfg.min_manifest_epoch) || cfg.min_manifest_epoch < 0) {
      return Invalid("min_manifest_epoch must be a non-negative integer");
    }
  }
  cfg.device_id = Str(v, "device_id");
  cfg.store_dir = hexlm::util::Widen(Str(v, "store_dir"));
  cfg.start_jitter_ms = Int(v, "start_jitter_ms", 0);
  cfg.pin_mode = Str(v, "pin_mode");
  cfg.allow_insecure_http = Bool(v, "allow_insecure_http");
  cfg.allow_unauthenticated_rejects = Bool(v, "allow_unauthenticated_rejects");
  cfg.isolate_session = Bool(v, "isolate_session");
  if (const Value* sso = v.Get("sso"); sso && sso->IsObject()) {
    for (const auto& [provider, endpoint] : sso->Members()) {
      if (endpoint.IsString()) cfg.sso[provider] = endpoint.AsString();
    }
  }
  // A malformed pin list is refused rather than skipped: dropping it would turn the check off.
  if (const Value* pins = v.Get("cert_pins"); pins && !pins->IsNull()) {
    if (!pins->IsArray()) return Invalid("cert_pins is not an array of strings");
    for (const Value& pin : pins->Items()) {
      if (!pin.IsString()) return Invalid("cert_pins is not an array of strings");
      cfg.cert_pins.push_back(pin.AsString());
    }
  }
  if (const Value* dog = v.Get("dog"); dog && dog->IsObject()) {
    if (!hooks.dog_sign) return Invalid("a host dog needs hooks->dog_sign");
    cfg.dog = std::make_shared<HookDog>(hooks, Str(*dog, "key_ver"), Str(*dog, "public_key"));
  } else if (const Value* soft = v.Get("soft_dog"); soft && soft->IsObject()) {
#ifdef HEXLM_ENABLE_SOFTDOG
    std::string seed_b64 = Str(*soft, "seed");
    ScopedStringWipe wipe_b64{seed_b64};
    std::string seed;
    ScopedStringWipe wipe_seed{seed};
    if (!seed_b64.empty() && !hexlm::util::Base64Decode(seed_b64, seed)) {
      return Invalid("soft_dog.seed is not base64");
    }
    if (Error err = hexlm::NewSoftDog(Str(*soft, "key_ver"), seed, cfg.dog); !err.ok()) return err;
#else
    return Invalid("soft_dog is disabled in release builds; supply a host dog via hooks->dog_sign");
#endif
  }
  const bool any_store = hooks.store_load || hooks.store_save || hooks.store_delete;
  if (any_store) {
    if (!hooks.store_load || !hooks.store_save || !hooks.store_delete) {
      return Invalid("store callbacks come all three or none");
    }
    cfg.store = std::make_shared<HookStore>(hooks);
  }
  cfg.on_message = [hooks](const hexlm::Message& m) {
    Value message = Value::Object();
    message.Set("id", Value(m.id));
    message.Set("style_id", Value::FromUint(m.style_id));
    message.Set("content", Value(m.content));
    message.Set("priority", Value::FromInt(static_cast<int32_t>(m.priority)));
    message.Set("record_id", Value(m.record_id));
    Value event = Value::Object();
    event.Set("type", Value("message"));
    event.Set("message", std::move(message));
    Emit(hooks, event);
  };
  cfg.on_session_end = [hooks](const hexlm::SessionEnd& end) {
    Value event = Value::Object();
    event.Set("type", Value("session_end"));
    event.Set("status", Value::FromInt(static_cast<int32_t>(end.status)));
    if (end.reject) event.Set("reject", end.reject->ToJson());
    event.Set("sign_in_required", Value(end.sign_in_required));
    Emit(hooks, event);
  };
  return Error{};
}

hexlm::SignInOptions Options(const Value& v) {
  hexlm::SignInOptions o;
  o.rebind_confirm = Bool(v, "rebind_confirm");
  o.rebind_code = Str(v, "rebind_code");
  o.device_label = Str(v, "device_label");
  o.invite_code = Str(v, "invite_code");
  return o;
}

hexlm::OAuthHandlers Handlers(const hexlm_hooks& hooks) {
  hexlm::OAuthHandlers h;
  h.show = [hooks](const hexlm::OAuthPrompt& p) {
    Value event = Value::Object();
    event.Set("type", Value("oauth_prompt"));
    event.Set("provider_id", Value(p.provider_id));
    event.Set("url", Value(p.url));
    event.Set("browser", Value(p.browser));
    event.Set("agreement_url", Value(p.agreement_url));
    Emit(hooks, event);
  };
  if (hooks.on_confirm) {
    h.confirm_rebind = [hooks] {
      return hooks.on_confirm(hooks.user, R"({"type":"rebind"})") != 0;
    };
  }
  return h;
}

Value ManifestJson(const hexlm::codesign::Manifest& m) {
  Value v = Value::Object();
  v.Set("format", Value(m.format));
  v.Set("software_id", Value(m.software_id));
  v.Set("version_id", Value(m.version_id));
  v.Set("version_number", Value(m.version_number));
  v.Set("version_code", Value::FromInt(m.version_code));
  v.Set("platform", Value(m.platform));
  v.Set("download_url", Value(m.download_url));
  v.Set("size_bytes", Value::FromInt(m.size_bytes));
  v.Set("sha256", Value(m.sha256));
  v.Set("min_version_code", Value::FromInt(m.min_version_code));
  if (m.issued_at != 0) v.Set("issued_at", Value::FromInt(m.issued_at));
  if (m.expires_at != 0) v.Set("expires_at", Value::FromInt(m.expires_at));
  if (m.min_epoch != 0) v.Set("min_epoch", Value::FromInt(m.min_epoch));
  return v;
}

Error ReadOffer(const Value& request, hexlm::pb::ReleaseOffer& offer) {
  const Value* o = request.Get("offer");
  if (!o || !offer.FromJson(*o)) return Invalid("offer is not a ReleaseOffer");
  return Error{};
}

// The host-facing actions: the request's message field in DailyPlain, and whether it changes
// something and so carries an op_id. The other five go through their own methods: oauth_bind
// (bind_oauth), msg_fetch (check_messages), session_end (close, sign_out), telemetry (track,
// flush) and data_presign (upload, download).
struct ActionSpec {
  hexlm::pb::Action action;
  const char* field;
  bool write;
};

const std::map<std::string, ActionSpec>& Actions() {
  using hexlm::pb::Action;
  static const std::map<std::string, ActionSpec> actions = {
      {"redeem", {Action::kRedeem, "redeem", true}},
      {"coin_spend", {Action::kCoinSpend, "coin_spend", true}},
      {"change_pass", {Action::kChangePass, "change_pass", true}},
      {"promo_opt_out", {Action::kPromoOptOut, "promo_opt_out", true}},
      {"unfreeze", {Action::kUnfreeze, "unfreeze", true}},
      {"oauth_unbind", {Action::kOauthUnbind, "oauth_unbind", true}},
      {"oauth_list", {Action::kOauthList, "oauth_list", false}},
      {"var_fetch", {Action::kVarFetch, "var_fetch", false}},
      {"var_store", {Action::kVarStore, "var_store", true}},
      {"var_delete", {Action::kVarDelete, "var_delete", true}},
      {"link_fetch", {Action::kLinkFetch, "link_fetch", false}},
      {"cred_store", {Action::kCredStore, "cred_store", true}},
      {"cred_fetch", {Action::kCredFetch, "cred_fetch", false}},
      {"release_check", {Action::kReleaseCheck, "release_check", false}},
      {"price_list", {Action::kPriceList, "price_list", false}},
      {"buy_in_app", {Action::kBuyInApp, "buy_in_app", true}},
      {"order_state", {Action::kOrderState, "order_state", false}},
      {"invite_info", {Action::kInviteInfo, "invite_info", false}},
      {"appeal_submit", {Action::kAppealSubmit, "appeal_submit", false}},
      {"func_ticket", {Action::kFuncTicket, "func_ticket", false}},
      {"data_list", {Action::kDataList, "data_list", false}},
      {"data_delete", {Action::kDataDelete, "data_delete", true}},
  };
  return actions;
}

Error ReadFile(const std::string& path, std::string& out) {
  std::ifstream in(std::filesystem::path(hexlm::util::Widen(path)), std::ios::binary);
  if (!in) return Error::Of(ErrorCode::kSystem, "cannot read " + path);
  out.assign(std::istreambuf_iterator<char>(in), std::istreambuf_iterator<char>());
  return Error{};
}

Error Dispatch(hexlm_client& h, const std::string& method, const Value& req, Value& result) {
  hexlm::Client& c = *h.client;
  const bool oauth = method == "sign_in_oauth" || method == "bind_oauth";
  const int64_t timeout = Int(req, "timeout_ms", oauth ? kDefaultOAuthTimeoutMs : kDefaultTimeoutMs);
  result = Value::Object();

  if (const auto it = Actions().find(method); it != Actions().end()) {
    Value plain = Value::Object();
    ScopedJsonWipe wipe_plain{plain};
    plain.Set("action", Value::FromInt(static_cast<int32_t>(it->second.action)));
    plain.Set(it->second.field, req);
    hexlm::pb::DailyPlain daily;
    ScopedDailyWipe wipe_daily{daily};
    if (!daily.FromJson(plain)) return Invalid("the request does not fit " + method);
    hexlm::pb::DailyResult out;
    ScopedDailyResultWipe wipe_out{out};
    Error err = c.Act(std::move(daily), it->second.write, Str(req, "op_id"), out, timeout);
    if (err.ok()) result = out.ToJson();
    return err;
  }
  if (method == "dog") {
    result = Value();
    if (const std::shared_ptr<hexlm::Dog>& dog = c.dog()) {
      result = Value::Object();
      result.Set("key_ver", Value(dog->KeyVer()));
      result.Set("public_key", Value(dog->PublicKey()));
    }
    return Error{};
  }
  if (method == "device_id") {
    result.Set("device_id", Value(c.device_id()));
    return Error{};
  }
  if (method == "rights" || method == "release_offer" || method == "lease") {
    result = Value();
    if (method == "rights") {
      if (auto rights = c.Rights()) result = rights->ToJson();
    } else if (method == "release_offer") {
      if (auto offer = c.Release()) result = offer->ToJson();
    } else if (auto lease = c.Lease()) {
      result = Value::Object();
      result.Set("lease", Value(hexlm::util::Base64Encode(lease->lease)));
      result.Set("lease_sig", Value(hexlm::util::Base64Encode(lease->lease_sig)));
      result.Set("parsed", lease->parsed.ToJson());
    }
    return Error{};
  }
  if (method == "attest") {
    std::string nonce;
    const Value* nonce_val = req.Get("nonce");
    if (!nonce_val) nonce_val = req.Get("host_nonce");
    if (nonce_val && !nonce_val->IsNull()) {
      if (!nonce_val->IsString() || !hexlm::util::Base64Decode(nonce_val->AsString(), nonce)) {
        return Invalid("nonce is not base64");
      }
    }
    hexlm::AttestResult att;
    Error err = c.Attest(nonce, att, timeout);
    if (err.ok()) {
      result.Set("lease", Value(hexlm::util::Base64Encode(att.lease)));
      result.Set("lease_sig", Value(hexlm::util::Base64Encode(att.lease_sig)));
      result.Set("parsed", att.parsed.ToJson());
    }
    return err;
  }
  if (method == "verify_lease") {
    const Value* lease_val = req.Get("lease");
    const Value* sig_val = req.Get("lease_sig");
    std::string lease_bytes, sig_bytes;
    if (!lease_val || !lease_val->IsString() ||
        !hexlm::util::Base64Decode(lease_val->AsString(), lease_bytes)) {
      return Invalid("lease is not base64");
    }
    if (!sig_val || !sig_val->IsString() ||
        !hexlm::util::Base64Decode(sig_val->AsString(), sig_bytes)) {
      return Invalid("lease_sig is not base64");
    }
    std::optional<std::string> expected_nonce;
    const Value* nonce_val = req.Get("nonce");
    if (!nonce_val) nonce_val = req.Get("host_nonce");
    if (nonce_val && !nonce_val->IsNull()) {
      std::string decoded_nonce;
      if (!nonce_val->IsString() ||
          !hexlm::util::Base64Decode(nonce_val->AsString(), decoded_nonce)) {
        return Invalid("nonce is not base64");
      }
      expected_nonce = std::move(decoded_nonce);
    }
    hexlm::pb::EntitlementLease parsed;
    if (Error err = c.VerifyLease(lease_bytes, sig_bytes, expected_nonce, parsed); !err.ok()) {
      return err;
    }
    result.Set("valid", Value(true));
    result.Set("parsed", parsed.ToJson());
    return Error{};
  }
  if (method == "resume") return c.Resume(timeout);
  if (method == "sign_out") return c.SignOut(timeout);
  if (method == "close") return c.Close();
  if (method == "check_messages") {
    c.CheckMessages(timeout);
    return Error{};
  }
  if (method == "flush") return c.Flush(timeout);
  if (method == "offline") {
    hexlm::Grace grace;
    Error err = c.Offline(grace, timeout);
    result.Set("allowed", Value(grace.allowed));
    result.Set("until_ms", Value::FromInt(grace.until_ms));
    result.Set("rolled_back", Value(grace.rolled_back));
    return err;
  }
  if (method == "sign_in") {
    hexlm::pb::IdentityPlain identity;
    ScopedIdentityWipe wipe_identity{identity};
    const Value* id = req.Get("identity");
    if (!id || !identity.FromJson(*id)) return Invalid("identity is not an IdentityPlain");
    return c.SignIn(identity, timeout);
  }
  if (method == "sign_in_account") {
    std::string password = Str(req, "password");
    ScopedStringWipe wipe_pw{password};
    hexlm::SignInOptions opts = Options(req);
    ScopedOptionsWipe wipe_opts{opts};
    return c.SignInAccount(Str(req, "user_name"), password, opts, timeout);
  }
  if (method == "sign_in_card") {
    std::string card = Str(req, "card");
    ScopedStringWipe wipe_card{card};
    hexlm::SignInOptions opts = Options(req);
    ScopedOptionsWipe wipe_opts{opts};
    return c.SignInCard(card, opts, timeout);
  }
  if (method == "sign_in_dog") {
    hexlm::SignInOptions opts = Options(req);
    ScopedOptionsWipe wipe_opts{opts};
    return c.SignInDog(opts, timeout);
  }
  if (method == "sign_in_oauth") {
    hexlm::SignInOptions opts = Options(req);
    ScopedOptionsWipe wipe_opts{opts};
    return c.SignInOAuth(Str(req, "provider_id"), Handlers(h.hooks), opts, timeout);
  }
  if (method == "bind_oauth") return c.BindOAuth(Str(req, "provider_id"), Handlers(h.hooks), timeout);
  if (method == "request_sign_up_code" || method == "request_recover_code") {
    hexlm::CodeSent sent;
    const hexlm::HumanAnswer answer{Str(req, "human_id"), Str(req, "human_text")};
    Error err = method == "request_sign_up_code"
                    ? c.RequestSignUpCode(Str(req, "user_name"), answer, sent, timeout)
                    : c.RequestRecoverCode(Str(req, "user_name"), answer, sent, timeout);
    result.Set("retry_after_ms", Value::FromInt(sent.retry_after_ms));
    result.Set("agreement_url", Value(sent.agreement_url));
    return err;
  }
  if (method == "sign_up") {
    std::string code = Str(req, "code");
    ScopedStringWipe wipe_code{code};
    std::string password = Str(req, "password");
    ScopedStringWipe wipe_pw{password};
    hexlm::SignInOptions opts = Options(req);
    ScopedOptionsWipe wipe_opts{opts};
    return c.SignUp(Str(req, "user_name"), code, password, opts, timeout);
  }
  if (method == "recover") {
    std::string code = Str(req, "code");
    ScopedStringWipe wipe_code{code};
    std::string password = Str(req, "password");
    ScopedStringWipe wipe_pw{password};
    hexlm::SignInOptions opts = Options(req);
    ScopedOptionsWipe wipe_opts{opts};
    return c.Recover(Str(req, "user_name"), code, password, opts, timeout);
  }
  if (method == "track") {
    hexlm::Event e;
    e.type = Str(req, "type");
    e.feat_code = Str(req, "feat_code");
    e.at_ms = Int(req, "at_ms", 0);
    if (const Value* extra = req.Get("extra"); extra && extra->IsObject()) {
      for (const auto& [key, value] : extra->Members()) {
        if (!value.IsString()) return Invalid("extra values are strings");
        e.extra[key] = value.AsString();
      }
    }
    return c.Track(std::move(e));
  }
  if (method == "upload") {
    std::string data;
    if (!Str(req, "path").empty()) {
      if (Error err = ReadFile(Str(req, "path"), data); !err.ok()) return err;
    } else if (!hexlm::util::Base64Decode(Str(req, "data"), data)) {
      return Invalid("data is not base64");
    }
    return c.Upload(Str(req, "key"), data, timeout);
  }
  if (method == "download") {
    const std::string path = Str(req, "path");
    std::string data;
    ScopedStringWipe wipe_data{data};
    ExclusiveTempFile temp_file;
    if (!path.empty()) {
      if (Error open_err = temp_file.Open(std::filesystem::path(hexlm::util::Widen(path)), path);
          !open_err.ok()) {
        return open_err;
      }
    }
    bool too_large = false;
    int64_t written = 0;
    Error err = c.Download(Str(req, "key"), [&](std::string_view piece) {
      if (path.empty()) {
        if (piece.size() > kMaxInMemoryDownloadBytes - data.size()) {
          too_large = true;
          return false;
        }
        data.append(piece);
        return true;
      }
      return temp_file.Write(piece);
    }, written, timeout);
    if (path.empty()) {
      if (too_large) {
        return Error::Of(ErrorCode::kNetwork, "in-memory download exceeds the 64 MiB limit");
      }
      if (!err.ok()) return err;
      result.Set("size", Value::FromInt(written));
      result.Set("data", Value(hexlm::util::Base64Encode(data)));
      return Error{};
    }
    if (temp_file.write_error() != 0) {
      temp_file.Abort();
      return Error::Of(ErrorCode::kSystem,
                       "cannot write " + path + " (Win32 " +
                           std::to_string(temp_file.write_error()) + ")");
    }
    if (!err.ok()) {
      temp_file.Abort();
      return err;
    }
    if (Error commit_err = temp_file.Commit(path); !commit_err.ok()) return commit_err;
    result.Set("size", Value::FromInt(written));
    return Error{};
  }
  if (method == "verify_release" || method == "download_release") {
    hexlm::pb::ReleaseOffer offer;
    if (Error err = ReadOffer(req, offer); !err.ok()) return err;
    hexlm::VerifiedRelease release;
    if (Error err = c.VerifyRelease(offer, release); !err.ok()) return err;
    if (method == "download_release") {
      const std::string path = Str(req, "path");
      if (path.empty()) return Invalid("download_release needs a path");
      return c.DownloadRelease(release, std::filesystem::path(hexlm::util::Widen(path)), timeout);
    }
    result.Set("manifest", ManifestJson(release.manifest));
    result.Set("title", Value(release.title));
    result.Set("notes", Value(release.notes));
    return Error{};
  }
  return Invalid("unknown method " + method);
}

}

extern "C" {

HEXLM_API const char* HEXLM_CALL hexlm_version(void) { return hexlm::kSdkVersion; }

HEXLM_API int HEXLM_CALL hexlm_create(const char* config_json, const hexlm_hooks* hooks,
                                      hexlm_client** out, char** error_json) {
  if (out) *out = nullptr;
  if (error_json) *error_json = nullptr;
  try {
    if (!out || !config_json) return Finish(Invalid("config_json and out are required"), {}, error_json);
    Value config;
    ScopedJsonWipe wipe_config{config};
    if (!Value::Parse(config_json, config)) {
      return Finish(Invalid("config_json is not JSON"), {}, error_json);
    }
    auto handle = std::make_unique<hexlm_client>();
    if (hooks) handle->hooks = *hooks;
    hexlm::Config cfg;
    if (Error err = BuildConfig(config, handle->hooks, cfg); !err.ok()) {
      return Finish(err, {}, error_json);
    }
    if (Error err = hexlm::Client::Create(std::move(cfg), handle->client); !err.ok()) {
      return Finish(err, {}, error_json);
    }
    *out = handle.release();
    return HEXLM_OK;
  } catch (...) {
    return Finish(Error::Of(ErrorCode::kSystem, "out of memory"), {}, error_json);
  }
}

HEXLM_API int HEXLM_CALL hexlm_call(hexlm_client* client, const char* method,
                                    const char* request_json, char** response) {
  if (response) *response = nullptr;
  try {
    if (!client || !method) return Finish(Invalid("client and method are required"), {}, response);
    Value request = Value::Object();
    ScopedJsonWipe wipe_request{request};
    if (request_json && !Value::Parse(request_json, request)) {
      return Finish(Invalid("request_json is not JSON"), {}, response);
    }
    if (!request.IsObject()) return Finish(Invalid("request_json is not an object"), {}, response);
    Value result;
    ScopedJsonWipe wipe_result{result};
    const Error err = Dispatch(*client, method, request, result);
    return Finish(err, result, response);
  } catch (...) {
    return Finish(Error::Of(ErrorCode::kSystem, "out of memory"), {}, response);
  }
}

HEXLM_API void HEXLM_CALL hexlm_destroy(hexlm_client* client) {
  try {
    delete client;
  } catch (...) {
  }
}

HEXLM_API void HEXLM_CALL hexlm_free(char* text) {
  if (text) SecureZeroMemory(text, std::strlen(text));
  delete[] text;
}

}

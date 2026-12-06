// The Client's sign-in flows, actions, telemetry, hosted file transfers and upgrade checks: the
// Go SDK's signin.go, actions.go, telemetry.go and transfer.go.
#include <windows.h>

#include <algorithm>
#include <cstddef>
#include <cstring>
#include <map>
#include <system_error>
#include <utility>
#include <vector>

#include "crypto/primitives.h"
#include "session/client.h"
#include "session/clock.h"

namespace hexlm {

namespace {

constexpr int64_t kTransferTimeoutMs = 5 * 60'000;
constexpr int64_t kOAuthDefaultWaitMs = 2'000;
constexpr int64_t kOAuthMaxWaitMs = 10'000;
constexpr size_t kTeleBatch = 100;
constexpr size_t kTeleKeep = 1000;
constexpr size_t kTeleNameChars = 64;
constexpr size_t kTeleValueChars = 256;
constexpr size_t kTeleExtra = 20;
constexpr const char* kIssuerOidc = "oidc";

// Characters as Go's utf8.RuneCountInString counts them for valid text.
size_t RuneCount(std::string_view s) {
  return static_cast<size_t>(
      std::count_if(s.begin(), s.end(), [](char c) { return (static_cast<unsigned char>(c) & 0xC0) != 0x80; }));
}

// url.QueryEscape: letters, digits and -_.~ stay, a space becomes '+', the rest %XX.
std::string QueryEscape(std::string_view s) {
  static const char kHex[] = "0123456789ABCDEF";
  std::string out;
  for (unsigned char c : s) {
    if ((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' ||
        c == '_' || c == '.' || c == '~') {
      out.push_back(static_cast<char>(c));
    } else if (c == ' ') {
      out.push_back('+');
    } else {
      out.push_back('%');
      out.push_back(kHex[c >> 4]);
      out.push_back(kHex[c & 15]);
    }
  }
  return out;
}

// url.Values.Encode: keys sorted, each pair escaped and joined with '&'.
std::string EncodeQuery(const std::map<std::string, std::string>& values) {
  std::string out;
  for (const auto& [key, value] : values) {
    if (!out.empty()) out.push_back('&');
    out += QueryEscape(key) + "=" + QueryEscape(value);
  }
  return out;
}

std::string NewOpId() {
  std::string raw(16, '\0');
  crypto::RandomBytes(raw.data(), raw.size());
  static const char kDigits[] = "0123456789abcdef";
  std::string out;
  for (unsigned char c : raw) {
    out.push_back(kDigits[c >> 4]);
    out.push_back(kDigits[c & 15]);
  }
  return out;
}

void Apply(const SignInOptions& opts, pb::IdentityPlain& plain) {
  plain.rebind_confirm = opts.rebind_confirm;
  plain.rebind_code = opts.rebind_code;
  plain.device_label = opts.device_label;
}

void WipeIdentity(pb::IdentityPlain& plain) {
  crypto::Wipe(plain.rebind_code);
  crypto::Wipe(plain.inner_nonce);
  if (plain.account) {
    crypto::Wipe(plain.account->user_pass);
    crypto::Wipe(plain.account->verify_code);
    crypto::Wipe(plain.account->human_proof);
  }
  if (plain.one_card) {
    crypto::Wipe(plain.one_card->card_number);
  }
  if (plain.oauth) {
    crypto::Wipe(plain.oauth->auth_ticket);
  }
}

void WipeDaily(pb::DailyPlain& plain) {
  if (plain.change_pass) {
    crypto::Wipe(plain.change_pass->old_pass);
    crypto::Wipe(plain.change_pass->new_pass);
  }
  if (plain.redeem) {
    crypto::Wipe(plain.redeem->card_code);
  }
  if (plain.oauth_unbind) {
    crypto::Wipe(plain.oauth_unbind->native_proof);
  }
  if (plain.cred_store) {
    for (auto& entry : plain.cred_store->fields) crypto::Wipe(entry.second);
  }
  if (plain.oauth_bind) {
    crypto::Wipe(plain.oauth_bind->auth_ticket);
  }
}

struct IdentityWiper {
  pb::IdentityPlain& plain;
  ~IdentityWiper() { WipeIdentity(plain); }
};

struct DailyWiper {
  pb::DailyPlain& plain;
  ~DailyWiper() { WipeDaily(plain); }
};

bool IsHttpServerUrl(std::string_view server_url) {
  if (server_url.size() < 7) return false;
  auto eq = [](char a, char b) {
    return (a >= 'A' && a <= 'Z' ? static_cast<char>(a - 'A' + 'a') : a) == b;
  };
  return eq(server_url[0], 'h') && eq(server_url[1], 't') && eq(server_url[2], 't') &&
         eq(server_url[3], 'p') && server_url[4] == ':' && server_url[5] == '/' &&
         server_url[6] == '/';
}

bool IsLoopbackHost(std::string_view host) {
  std::string lower;
  lower.reserve(host.size());
  for (char c : host) {
    lower.push_back(c >= 'A' && c <= 'Z' ? static_cast<char>(c - 'A' + 'a') : c);
  }
  return lower == "localhost" || lower == "127.0.0.1" || lower == "::1";
}

// Validates URLs received in unauthenticated RejectPayload frames so a spoofed refusal cannot
// smuggle control characters or non-https schemes (http is allowed only for loopback or when
// Config::server_url itself is http://).
bool IsSafeRejectUrl(std::string_view raw, std::string_view server_url, bool allow_empty) {
  if (raw.empty()) return allow_empty;
  for (unsigned char c : raw) {
    if (c < 0x20 || c == 0x7F) return false;
  }
  const size_t sep = raw.find("://");
  if (sep == std::string_view::npos || sep == 0) return false;
  std::string scheme;
  scheme.reserve(sep);
  for (size_t i = 0; i < sep; i++) {
    const unsigned char c = static_cast<unsigned char>(raw[i]);
    scheme.push_back(c >= 'A' && c <= 'Z' ? static_cast<char>(c - 'A' + 'a')
                                          : static_cast<char>(c));
  }
  if (scheme != "https" && scheme != "http") return false;
  const std::string_view rest = raw.substr(sep + 3);
  const size_t auth_end = rest.find_first_of("/?#");
  const std::string_view authority =
      auth_end == std::string_view::npos ? rest : rest.substr(0, auth_end);
  if (authority.empty()) return false;
  if (authority.find('\\') != std::string_view::npos ||
      authority.find('@') != std::string_view::npos) {
    return false;
  }
  std::string_view host = authority;
  if (host.front() == '[') {
    const size_t close = host.find(']');
    if (close == std::string_view::npos || close <= 1) return false;
    const std::string_view after = host.substr(close + 1);
    if (!after.empty()) {
      if (after.front() != ':' || after.size() == 1 ||
          !std::all_of(after.begin() + 1, after.end(),
                       [](char c) { return c >= '0' && c <= '9'; })) {
        return false;
      }
    }
    host = host.substr(1, close - 1);
  } else {
    const size_t colon = host.rfind(':');
    if (colon != std::string_view::npos) {
      const std::string_view port = host.substr(colon + 1);
      if (port.empty() ||
          !std::all_of(port.begin(), port.end(), [](char c) { return c >= '0' && c <= '9'; })) {
        return false;
      }
      host = host.substr(0, colon);
    }
  }
  if (host.empty()) return false;
  for (unsigned char c : host) {
    if (c <= 0x20 || c >= 0x7F) return false;
  }
  if (scheme == "http" && !IsLoopbackHost(host) && !IsHttpServerUrl(server_url)) {
    return false;
  }
  return true;
}

Error Rejected(std::string why) { return Error::Of(ErrorCode::kReleaseRejected, std::move(why)); }

}

Error Client::SignInAccount(const std::string& user_name, const std::string& password,
                            const SignInOptions& opts, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  IdentityWiper wipe{plain};
  plain.account = pb::AccountIdentity{};
  plain.account->user_name = user_name;
  plain.account->user_pass = password;
  Apply(opts, plain);
  return SignIn(plain, timeout_ms);
}

Error Client::SignInCard(const std::string& card, const SignInOptions& opts, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  IdentityWiper wipe{plain};
  plain.one_card = pb::OneCardIdentity{};
  plain.one_card->card_number = card;
  Apply(opts, plain);
  return SignIn(plain, timeout_ms);
}

Error Client::SignInDog(const SignInOptions& opts, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  IdentityWiper wipe{plain};
  plain.hard_key = pb::HardKeyIdentity{};
  Apply(opts, plain);
  return SignIn(plain, timeout_ms);
}

Error Client::RequestSignUpCode(const std::string& user_name, const HumanAnswer& answer,
                                CodeSent& out, int64_t timeout_ms) {
  return RequestCode(pb::AcctIntent::kSignupCode, user_name, answer, out, timeout_ms);
}

Error Client::RequestRecoverCode(const std::string& user_name, const HumanAnswer& answer,
                                 CodeSent& out, int64_t timeout_ms) {
  return RequestCode(pb::AcctIntent::kRecoverCode, user_name, answer, out, timeout_ms);
}

// A code request is a first authentication the server always refuses: 36 when the code went
// out, 66 with a picture check to answer first.
Error Client::RequestCode(pb::AcctIntent intent, const std::string& user_name,
                          const HumanAnswer& answer, CodeSent& out, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  IdentityWiper wipe{plain};
  plain.account = pb::AccountIdentity{};
  plain.account->user_name = user_name;
  plain.account->acct_intent = intent;
  if (!answer.id.empty()) plain.account->human_proof = answer.id + ":" + answer.text;
  Error err = SignIn(plain, timeout_ms);
  if (err.ok()) return Error::Of(ErrorCode::kBadResponse, "the server opened a session for a code request");
  if (err.code != ErrorCode::kRefused) return err;
  const pb::RejectPayload reject = err.reject.value_or(pb::RejectPayload{});
  if (err.status == pb::Status::kVerifyCodeSent) {
    if (!IsSafeRejectUrl(reject.agreement_url, cfg_.server_url, true)) {
      return Error::Of(ErrorCode::kBadResponse, "the server sent an unsafe agreement_url");
    }
    out = CodeSent{static_cast<int64_t>(reject.retry_after), reject.agreement_url};
    return Error{};
  }
  if (err.status == pb::Status::kHumanCheckFailed) {
    if (!IsSafeRejectUrl(reject.agreement_url, cfg_.server_url, true)) {
      return Error::Of(ErrorCode::kBadResponse, "the server sent an unsafe agreement_url");
    }
    err.code = ErrorCode::kHumanCheck;
  }
  return err;
}

Error Client::SignUp(const std::string& user_name, const std::string& code,
                     const std::string& password, const SignInOptions& opts, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  IdentityWiper wipe{plain};
  plain.account = pb::AccountIdentity{};
  plain.account->user_name = user_name;
  plain.account->user_pass = password;
  plain.account->acct_intent = pb::AcctIntent::kSignup;
  plain.account->verify_code = code;
  plain.account->invite_code = opts.invite_code;
  Apply(opts, plain);
  return SignIn(plain, timeout_ms);
}

Error Client::Recover(const std::string& user_name, const std::string& code,
                      const std::string& password, const SignInOptions& opts, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  IdentityWiper wipe{plain};
  plain.account = pb::AccountIdentity{};
  plain.account->user_name = user_name;
  plain.account->user_pass = password;
  plain.account->acct_intent = pb::AcctIntent::kRecover;
  plain.account->verify_code = code;
  Apply(opts, plain);
  return SignIn(plain, timeout_ms);
}

Error Client::SignInOAuth(const std::string& provider_id, const OAuthHandlers& handlers,
                          const SignInOptions& opts, int64_t timeout_ms) {
  const Ctx ctx = Ctx::WithTimeout(timeout_ms);
  pb::IdentityPlain plain;
  IdentityWiper wipe{plain};
  plain.oauth = pb::OAuthIdentity{};
  plain.oauth->provider_id = provider_id;
  plain.oauth->invite_code = opts.invite_code;
  Apply(opts, plain);
  return PollOAuth(
      ctx, provider_id, handlers, [&] { return SignIn(plain, ctx.RemainingMs()); },
      [&](const std::string& ticket) { plain.oauth->auth_ticket = ticket; },
      [&] {
        if (plain.rebind_confirm || !handlers.confirm_rebind || !handlers.confirm_rebind()) {
          return false;
        }
        plain.rebind_confirm = true;
        return true;
      });
}

Error Client::BindOAuth(const std::string& provider_id, const OAuthHandlers& handlers,
                        int64_t timeout_ms) {
  const Ctx ctx = Ctx::WithTimeout(timeout_ms);
  const std::string op_id = NewOpId();
  pb::OAuthBindReq req;
  struct TicketWiper {
    std::string& ticket;
    ~TicketWiper() { crypto::Wipe(ticket); }
  } wipe_ticket{req.auth_ticket};
  req.provider_id = provider_id;
  return PollOAuth(
      ctx, provider_id, handlers,
      [&] {
        pb::DailyPlain plain;
        DailyWiper wipe{plain};
        plain.action = pb::Action::kOauthBind;
        plain.op_id = op_id;
        plain.oauth_bind = req;
        pb::DailyResult out;
        return DoCtx(ctx, std::move(plain), out);
      },
      [&](const std::string& ticket) { req.auth_ticket = ticket; }, [] { return false; });
}

// One third-party flow: try, and on 27 take the ticket, show the page once, and try again when
// the server says.
Error Client::PollOAuth(const Ctx& ctx, const std::string& provider_id,
                        const OAuthHandlers& handlers, const std::function<Error()>& attempt,
                        const std::function<void(const std::string&)>& use_ticket,
                        const std::function<bool()>& rebind) {
  bool shown = false;
  for (;;) {
    Error err = attempt();
    if (err.code != ErrorCode::kRefused) return err;
    const pb::RejectPayload reject = err.reject.value_or(pb::RejectPayload{});
    if (err.status == pb::Status::kAuthPending) {
      if (!err.authenticated && !cfg_.allow_unauthenticated_rejects) {
        return Error::Of(ErrorCode::kBadResponse, "unauthenticated AUTH_PENDING rejection refused");
      }
      if (!shown) {
        use_ticket(reject.auth_ticket);
        OAuthPrompt prompt;
        if (Error bad = OAuthPromptFor(provider_id, reject, prompt); !bad.ok()) return bad;
        if (handlers.show) handlers.show(prompt);
        shown = true;
      }
      int64_t wait = reject.retry_after ? static_cast<int64_t>(reject.retry_after) - Now() : 0;
      if (wait <= 0 || wait > kOAuthMaxWaitMs) wait = kOAuthDefaultWaitMs;
      if (!Sleep(ctx, wait)) return Error::Of(ErrorCode::kCancelled);
    } else if (err.status == pb::Status::kDeviceQuotaFull) {
      if (!rebind()) return err;
    } else {
      return err;
    }
  }
}

// The provider's authorization link from what 27 carried. The personal providers' addresses
// are fixed; an enterprise's comes from Config::sso.
Error Client::OAuthPromptFor(const std::string& provider_id, const pb::RejectPayload& r,
                             OAuthPrompt& out) const {
  if (!IsSafeRejectUrl(r.agreement_url, cfg_.server_url, true)) {
    return Error::Of(ErrorCode::kBadResponse, "the server sent an unsafe agreement_url");
  }
  if (!IsSafeRejectUrl(r.redirect_uri, cfg_.server_url, false)) {
    return Error::Of(ErrorCode::kBadResponse, "the server sent an unsafe redirect_uri");
  }
  out = OAuthPrompt{};
  out.provider_id = provider_id;
  out.agreement_url = r.agreement_url;
  std::map<std::string, std::string> query = {
      {"redirect_uri", r.redirect_uri}, {"state", r.state}, {"response_type", "code"}};
  std::string base;
  if (r.issuer == kProviderWechat) {
    query["appid"] = r.app_id;
    query["scope"] = "snsapi_login";
    out.url = "https://open.weixin.qq.com/connect/qrconnect?" + EncodeQuery(query) +
              "#wechat_redirect";
    return Error{};
  }
  if (r.issuer == kProviderQq) {
    base = "https://graph.qq.com/oauth2.0/authorize";
    query["client_id"] = r.app_id;
  } else if (r.issuer == kProviderDouyin) {
    base = "https://open.douyin.com/platform/oauth/connect/";
    query["client_key"] = r.app_id;
    query["scope"] = "user_info";
  } else if (r.issuer == kIssuerOidc) {
    const auto it = cfg_.sso.find(provider_id);
    if (it == cfg_.sso.end() || it->second.empty()) {
      return Error::Of(ErrorCode::kInvalidArgument,
                       "Config::sso has no authorization endpoint for " + provider_id);
    }
    base = it->second;
    query["client_id"] = r.app_id;
    query["scope"] = "openid";
    query["nonce"] = r.nonce;
    query["code_challenge"] = r.code_challenge;
    query["code_challenge_method"] = "S256";
    out.browser = true;
  } else {
    return Error::Of(ErrorCode::kBadResponse, "the server named an unknown provider kind " + r.issuer);
  }
  out.url = base + (base.find('?') == std::string::npos ? "?" : "&") + EncodeQuery(query);
  return Error{};
}

Error Client::Act(pb::DailyPlain plain, bool write, const std::string& op_id,
                  pb::DailyResult& out, int64_t timeout_ms) {
  DailyWiper wipe{plain};
  if (write) plain.op_id = op_id.empty() ? NewOpId() : op_id;
  return DoCtx(Ctx::WithTimeout(timeout_ms), std::move(plain), out);
}

void Client::CheckMessages(int64_t timeout_ms) { FetchMessages(Ctx::WithTimeout(timeout_ms)); }

Error Client::Track(Event e) {
  bool valid = !e.type.empty() && RuneCount(e.type) <= kTeleNameChars &&
               RuneCount(e.feat_code) <= kTeleNameChars && e.extra.size() <= kTeleExtra;
  for (const auto& [key, value] : e.extra) {
    valid = valid && RuneCount(key) <= kTeleNameChars && RuneCount(value) <= kTeleValueChars;
  }
  if (!valid) return Error::Of(ErrorCode::kEventInvalid, "telemetry event out of bounds");
  pb::TelemetryEvent event;
  event.event_type = std::move(e.type);
  event.feat_code = std::move(e.feat_code);
  event.occurred_at = static_cast<uint64_t>(std::max<int64_t>(e.at_ms ? e.at_ms : Now(), 0));
  event.extra = std::move(e.extra);
  bool due = false;
  {
    std::lock_guard<std::mutex> lock(mu_);
    events_.push_back(std::move(event));
    while (events_.size() > kTeleKeep) events_.pop_front();
    // A batch already due needs no second signal.
    if (events_.size() >= kTeleBatch && !tele_due_) tele_due_ = due = true;
  }
  if (due) wake_.notify_all();
  return Error{};
}

Error Client::Flush(int64_t timeout_ms) { return FlushCtx(Ctx::WithTimeout(timeout_ms), false); }

Error Client::FlushCtx(const Ctx& ctx, bool full_only) {
  for (;;) {
    std::vector<pb::TelemetryEvent> batch;
    {
      std::lock_guard<std::mutex> lock(mu_);
      size_t n = std::min(events_.size(), kTeleBatch);
      if (full_only && n < kTeleBatch) n = 0;
      batch.assign(std::make_move_iterator(events_.begin()),
                   std::make_move_iterator(events_.begin() + static_cast<ptrdiff_t>(n)));
      events_.erase(events_.begin(), events_.begin() + static_cast<ptrdiff_t>(n));
    }
    if (batch.empty()) return Error{};
    // A batch is never deduplicated, so it carries no op_id: a resend counts again.
    pb::DailyPlain plain;
    plain.action = pb::Action::kTelemetryBatch;
    plain.telemetry = pb::TelemetryReq{};
    plain.telemetry->events = batch;
    pb::DailyResult out;
    if (Error err = DoCtx(ctx, std::move(plain), out); !err.ok()) {
      std::lock_guard<std::mutex> lock(mu_);
      events_.insert(events_.begin(), std::make_move_iterator(batch.begin()),
                     std::make_move_iterator(batch.end()));
      while (events_.size() > kTeleKeep) events_.pop_front();
      return err;
    }
  }
}

Error Client::Presign(const Ctx& ctx, const std::string& key, bool upload, uint64_t size,
                      std::string& url) {
  pb::DailyPlain plain;
  plain.action = pb::Action::kDataPresign;
  plain.data_presign = pb::DataPresignReq{key, upload, size};
  pb::DailyResult out;
  if (Error err = DoCtx(ctx, std::move(plain), out); !err.ok()) return err;
  url = out.data_presign ? out.data_presign->url : std::string();
  if (url.empty()) return Error::Of(ErrorCode::kBadResponse, "the server signed no transfer address");
  // The server knows no public address of its own; it is the one this client talks to.
  if (url.front() == '/') url = cfg_.server_url + url;
  return Error{};
}

Error Client::Transfer(const Ctx& ctx, std::string_view method, const std::string& url,
                       std::string_view body, const BodySink& sink, HttpResponse& out) {
  const std::string_view type = method == "PUT" ? "application/octet-stream" : "";
  if (Error err = transport_->Send(method, url, type, body, ctx, out, sink); !err.ok()) return err;
  if (out.status != 200) {
    Error refused = Error::Of(ErrorCode::kTransferRefused,
                              "transfer refused with HTTP " + std::to_string(out.status));
    refused.http_status = out.status;
    const std::string& seconds = out.retry_after;
    if (!seconds.empty() &&
        std::all_of(seconds.begin(), seconds.end(), [](char c) { return c >= '0' && c <= '9'; }) &&
        seconds.size() < 10) {
      refused.retry_after_ms = std::stoll(seconds) * 1000;
    }
    return refused;
  }
  return Error{};
}

Error Client::Upload(const std::string& key, std::string_view data, int64_t timeout_ms) {
  const Ctx ctx = Ctx::WithTimeout(timeout_ms).Shorter(kTransferTimeoutMs);
  std::string url;
  if (Error err = Presign(ctx, key, true, data.size(), url); !err.ok()) return err;
  HttpResponse out;
  return Transfer(ctx, "PUT", url, data, nullptr, out);
}

Error Client::Download(const std::string& key, const BodySink& sink, int64_t& written,
                       int64_t timeout_ms) {
  written = 0;
  const Ctx ctx = Ctx::WithTimeout(timeout_ms).Shorter(kTransferTimeoutMs);
  std::string url;
  if (Error err = Presign(ctx, key, false, 0, url); !err.ok()) return err;
  HttpResponse out;
  return Transfer(ctx, "GET", url, {}, [&](std::string_view piece) {
    written += static_cast<int64_t>(piece.size());
    return sink(piece);
  }, out);
}

Error Client::VerifyRelease(const pb::ReleaseOffer& offer, VerifiedRelease& out) const {
  if (cfg_.code_sign_key.empty()) {
    return Error::Of(ErrorCode::kInvalidArgument, "Config::code_sign_key is not set");
  }
  if (cfg_.version_code <= 0) {
    return Error::Of(ErrorCode::kInvalidArgument, "Config::version_code must be positive");
  }
  if (cfg_.min_manifest_epoch < 0) {
    return Error::Of(ErrorCode::kInvalidArgument, "Config::min_manifest_epoch must not be negative");
  }
  std::string key;
  if (!codesign::ParsePublicKey(cfg_.code_sign_key, key)) {
    return Error::Of(ErrorCode::kInvalidArgument, "Config::code_sign_key is not base64 of an Ed25519 key");
  }
  if (!codesign::Verify(key, offer.manifest, offer.manifest_sig)) {
    return Rejected("the manifest signature does not verify");
  }
  codesign::Manifest manifest;
  std::string why;
  if (!codesign::Parse(offer.manifest, manifest, why)) return Rejected(why);
  if (!codesign::SameId(manifest.software_id, cfg_.software_id)) {
    return Rejected("the manifest is for another software line");
  }
  if (!cfg_.platform.empty() && manifest.platform != cfg_.platform && manifest.platform != "all") {
    return Rejected("the manifest is for another platform");
  }
  if (manifest.version_code <= cfg_.version_code) {
    return Rejected("the manifest is not newer than this build");
  }
  if (cfg_.version_code < manifest.min_version_code) {
    return Rejected("this build is older than the manifest installs over");
  }
  if (!offer.latest_version_id.empty() &&
      !codesign::SameId(manifest.version_id, offer.latest_version_id)) {
    return Rejected("the manifest names another version than the offer");
  }
  if (!codesign::CheckFreshness(manifest, Now(), cfg_.min_manifest_epoch, why)) {
    return Rejected(why);
  }
  out = VerifiedRelease{std::move(manifest), offer.latest_title, offer.latest_notes};
  return Error{};
}

Error Client::DownloadRelease(const VerifiedRelease& release, const std::filesystem::path& path,
                              int64_t timeout_ms) {
  if (release.manifest.format == codesign::kFormatV2 &&
      !codesign::ValidHttpsUrl(release.manifest.download_url, codesign::kMaxUrlChars)) {
    return Rejected("manifest v2 requires an https download URL");
  }
  const Ctx ctx = Ctx::WithTimeout(timeout_ms).Shorter(kTransferTimeoutMs);
  std::error_code ec;
  std::filesystem::path target = std::filesystem::absolute(path, ec);
  if (ec || target.empty() || target.filename().empty()) {
    return Error::Of(ErrorCode::kInvalidArgument, "invalid package path: " + path.u8string());
  }
  target.make_preferred();

  // Create a randomized exclusive sibling file without following reparse points, and rename it
  // via the open handle once size and SHA-256 match to eliminate close-to-rename TOCTOU.
  HANDLE handle = INVALID_HANDLE_VALUE;
  std::wstring temp;
  static const wchar_t kHex[] = L"0123456789abcdef";
  for (int attempt = 0; attempt < 16; attempt++) {
    uint8_t rnd[8] = {};
    if (!crypto::RandomBytes(rnd, sizeof rnd)) {
      return Error::Of(ErrorCode::kSystem, "no randomness for temporary package file");
    }
    temp = target.native() + L".part.";
    temp.reserve(temp.size() + sizeof(rnd) * 2);
    for (uint8_t b : rnd) {
      temp.push_back(kHex[b >> 4]);
      temp.push_back(kHex[b & 15]);
    }
    handle = CreateFileW(temp.c_str(), GENERIC_WRITE | DELETE, 0, nullptr, CREATE_NEW,
                         FILE_ATTRIBUTE_NORMAL | FILE_FLAG_OPEN_REPARSE_POINT, nullptr);
    if (handle != INVALID_HANDLE_VALUE) break;
    const DWORD err = GetLastError();
    if (err != ERROR_FILE_EXISTS && err != ERROR_ALREADY_EXISTS) {
      return Error::Of(ErrorCode::kSystem,
                       "creating package temp file failed with " + std::to_string(err));
    }
  }
  if (handle == INVALID_HANDLE_VALUE) {
    return Error::Of(ErrorCode::kSystem, "could not allocate package temp file");
  }

  auto abort_temp = [&] {
    if (handle == INVALID_HANDLE_VALUE) return;
    FILE_DISPOSITION_INFO disp{TRUE};
    const bool marked =
        SetFileInformationByHandle(handle, FileDispositionInfo, &disp, sizeof disp) != 0;
    CloseHandle(handle);
    handle = INVALID_HANDLE_VALUE;
    if (!marked) DeleteFileW(temp.c_str());
  };

  crypto::Sha256Stream digest;
  const int64_t want = release.manifest.size_bytes;
  int64_t written = 0;
  bool too_long = false;
  DWORD write_err = 0;
  HttpResponse out;
  Error err = Transfer(ctx, "GET", release.manifest.download_url, {},
                       [&](std::string_view piece) {
                         if (piece.size() > static_cast<size_t>(std::max<int64_t>(want - written, 0))) {
                           too_long = true;
                           return false;
                         }
                         const char* ptr = piece.data();
                         size_t remaining = piece.size();
                         while (remaining > 0) {
                           const DWORD chunk =
                               static_cast<DWORD>(std::min<size_t>(remaining, 1u << 20));
                           DWORD wrote = 0;
                           if (!WriteFile(handle, ptr, chunk, &wrote, nullptr) || wrote == 0) {
                             write_err = GetLastError();
                             return false;
                           }
                           ptr += wrote;
                           remaining -= wrote;
                         }
                         written += static_cast<int64_t>(piece.size());
                         return digest.Update(piece);
                       },
                       out);
  if (write_err != 0) {
    abort_temp();
    return Error::Of(ErrorCode::kSystem,
                     "writing the package failed with " + std::to_string(write_err));
  }
  std::string sum;
  if (err.ok() || too_long) {
    static const char kDigits[] = "0123456789abcdef";
    std::string hex;
    if (!too_long && digest.Finish(sum)) {
      for (unsigned char c : sum) {
        hex.push_back(kDigits[c >> 4]);
        hex.push_back(kDigits[c & 15]);
      }
    }
    if (too_long || written != want || hex != release.manifest.sha256) {
      err = Rejected("the package differs from its manifest");
    }
  }
  if (!err.ok()) {
    abort_temp();
    return err;
  }
  if (!FlushFileBuffers(handle)) {
    const DWORD flush_err = GetLastError();
    abort_temp();
    return Error::Of(ErrorCode::kSystem,
                     "flushing the package failed with " + std::to_string(flush_err));
  }
  const std::wstring dest_name = target.native();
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
  if (!SetFileInformationByHandle(handle, FileRenameInfo, rename_info,
                                  static_cast<DWORD>(rename_buf.size()))) {
    const DWORD rename_err = GetLastError();
    abort_temp();
    return Error::Of(ErrorCode::kSystem,
                     "placing the package failed with " + std::to_string(rename_err));
  }
  HANDLE to_close = handle;
  handle = INVALID_HANDLE_VALUE;
  if (!CloseHandle(to_close)) {
    return Error::Of(ErrorCode::kSystem,
                     "closing the package failed with " + std::to_string(GetLastError()));
  }
  return Error{};
}

}

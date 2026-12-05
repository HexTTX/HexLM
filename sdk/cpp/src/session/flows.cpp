// The Client's sign-in flows, actions, telemetry, hosted file transfers and upgrade checks: the
// Go SDK's signin.go, actions.go, telemetry.go and transfer.go.
#include <windows.h>

#include <algorithm>
#include <fstream>
#include <map>
#include <system_error>
#include <utility>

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

pb::IdentityPlain Apply(const SignInOptions& opts, pb::IdentityPlain plain) {
  plain.rebind_confirm = opts.rebind_confirm;
  plain.rebind_code = opts.rebind_code;
  plain.device_label = opts.device_label;
  return plain;
}

Error Rejected(std::string why) { return Error::Of(ErrorCode::kReleaseRejected, std::move(why)); }

}

Error Client::SignInAccount(const std::string& user_name, const std::string& password,
                            const SignInOptions& opts, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  plain.account = pb::AccountIdentity{};
  plain.account->user_name = user_name;
  plain.account->user_pass = password;
  return SignIn(Apply(opts, std::move(plain)), timeout_ms);
}

Error Client::SignInCard(const std::string& card, const SignInOptions& opts, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  plain.one_card = pb::OneCardIdentity{};
  plain.one_card->card_number = card;
  return SignIn(Apply(opts, std::move(plain)), timeout_ms);
}

Error Client::SignInDog(const SignInOptions& opts, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  plain.hard_key = pb::HardKeyIdentity{};
  return SignIn(Apply(opts, std::move(plain)), timeout_ms);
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
  plain.account = pb::AccountIdentity{};
  plain.account->user_name = user_name;
  plain.account->acct_intent = intent;
  if (!answer.id.empty()) plain.account->human_proof = answer.id + ":" + answer.text;
  Error err = SignIn(plain, timeout_ms);
  if (err.ok()) return Error::Of(ErrorCode::kBadResponse, "the server opened a session for a code request");
  if (err.code != ErrorCode::kRefused) return err;
  const pb::RejectPayload reject = err.reject.value_or(pb::RejectPayload{});
  if (err.status == pb::Status::kVerifyCodeSent) {
    out = CodeSent{static_cast<int64_t>(reject.retry_after), reject.agreement_url};
    return Error{};
  }
  if (err.status == pb::Status::kHumanCheckFailed) err.code = ErrorCode::kHumanCheck;
  return err;
}

Error Client::SignUp(const std::string& user_name, const std::string& code,
                     const std::string& password, const SignInOptions& opts, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  plain.account = pb::AccountIdentity{};
  plain.account->user_name = user_name;
  plain.account->user_pass = password;
  plain.account->acct_intent = pb::AcctIntent::kSignup;
  plain.account->verify_code = code;
  plain.account->invite_code = opts.invite_code;
  return SignIn(Apply(opts, std::move(plain)), timeout_ms);
}

Error Client::Recover(const std::string& user_name, const std::string& code,
                      const std::string& password, const SignInOptions& opts, int64_t timeout_ms) {
  pb::IdentityPlain plain;
  plain.account = pb::AccountIdentity{};
  plain.account->user_name = user_name;
  plain.account->user_pass = password;
  plain.account->acct_intent = pb::AcctIntent::kRecover;
  plain.account->verify_code = code;
  return SignIn(Apply(opts, std::move(plain)), timeout_ms);
}

Error Client::SignInOAuth(const std::string& provider_id, const OAuthHandlers& handlers,
                          const SignInOptions& opts, int64_t timeout_ms) {
  const Ctx ctx = Ctx::WithTimeout(timeout_ms);
  pb::IdentityPlain plain;
  plain.oauth = pb::OAuthIdentity{};
  plain.oauth->provider_id = provider_id;
  plain.oauth->invite_code = opts.invite_code;
  plain = Apply(opts, std::move(plain));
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
  req.provider_id = provider_id;
  return PollOAuth(
      ctx, provider_id, handlers,
      [&] {
        pb::DailyPlain plain;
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
  out = VerifiedRelease{std::move(manifest), offer.latest_title, offer.latest_notes};
  return Error{};
}

Error Client::DownloadRelease(const VerifiedRelease& release, const std::filesystem::path& path,
                              int64_t timeout_ms) {
  const Ctx ctx = Ctx::WithTimeout(timeout_ms).Shorter(kTransferTimeoutMs);
  const std::filesystem::path temp = path.native() + L".part";
  std::ofstream file(temp, std::ios::binary | std::ios::trunc);
  if (!file) return Error::Of(ErrorCode::kSystem, "cannot write " + temp.u8string());
  crypto::Sha256Stream digest;
  const int64_t want = release.manifest.size_bytes;
  int64_t written = 0;
  bool too_long = false;
  HttpResponse out;
  Error err = Transfer(ctx, "GET", release.manifest.download_url, {},
                       [&](std::string_view piece) {
                         written += static_cast<int64_t>(piece.size());
                         if (written > want) {
                           too_long = true;
                           return false;
                         }
                         file.write(piece.data(), static_cast<std::streamsize>(piece.size()));
                         return digest.Update(piece) && static_cast<bool>(file);
                       },
                       out);
  file.close();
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
  std::error_code ec;
  if (!err.ok()) {
    std::filesystem::remove(temp, ec);
    return err;
  }
  if (!MoveFileExW(temp.c_str(), path.c_str(), MOVEFILE_REPLACE_EXISTING)) {
    std::filesystem::remove(temp, ec);
    return Error::Of(ErrorCode::kSystem, "placing the package failed with " + std::to_string(GetLastError()));
  }
  return Error{};
}

}

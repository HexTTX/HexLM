// The C interface through hexlm.dll, as a host uses it, against the real terminal server.
#include <windows.h>

#include <chrono>
#include <cstring>
#include <fstream>
#include <iterator>
#include <mutex>
#include <string>
#include <thread>

#include "crypto/primitives.h"
#include "hexlm/hexlm.h"
#include "monocypher-ed25519.h"
#include "server_fixture.h"
#include "session/clock.h"
#include "session/softdog.h"
#include "test.h"
#include "util/base64.h"
#include "util/json.h"

namespace {

using hexlm::json::Value;
using hexlm::test::DirGuard;
using hexlm::test::Inbox;
using hexlm::test::TestServer;

// What the host side of one client keeps: events seen, a chain store, work to join.
struct Host {
  Inbox events;
  std::mutex mu;
  std::string chain;
  bool stored = false;
  int saves = 0;
  std::shared_ptr<hexlm::Dog> dog;
  std::thread worker;
  TestServer* server = nullptr;
  ~Host() {
    if (worker.joinable()) worker.join();
  }
};

void HEXLM_CALL OnEvent(void* user, const char* event_json) {
  static_cast<Host*>(user)->events.Push(event_json);
}

int HEXLM_CALL DogSign(void* user, const uint8_t* message, size_t length, uint8_t signature[64]) {
  Host* h = static_cast<Host*>(user);
  if (!h->dog) return 0;
  std::string sig;
  if (!h->dog->Sign(std::string(reinterpret_cast<const char*>(message), length), sig) ||
      sig.size() != 64) {
    return 0;
  }
  std::memcpy(signature, sig.data(), 64);
  return 1;
}

int HEXLM_CALL Load(void* user, uint8_t* buffer, size_t capacity, size_t* length) {
  Host* h = static_cast<Host*>(user);
  std::lock_guard<std::mutex> lock(h->mu);
  if (!h->stored) return 1;
  *length = h->chain.size();
  if (buffer && capacity >= h->chain.size()) std::memcpy(buffer, h->chain.data(), h->chain.size());
  return 0;
}

int HEXLM_CALL Save(void* user, const uint8_t* data, size_t length) {
  Host* h = static_cast<Host*>(user);
  std::lock_guard<std::mutex> lock(h->mu);
  h->chain.assign(reinterpret_cast<const char*>(data), length);
  h->stored = true;
  h->saves++;
  return 0;
}

int HEXLM_CALL Delete(void* user) {
  Host* h = static_cast<Host*>(user);
  std::lock_guard<std::mutex> lock(h->mu);
  h->chain.clear();
  h->stored = false;
  return 0;
}

// One client handle, destroyed with the object.
class Api {
 public:
  Api(const std::string& config, Host& host, bool own_store = false) {
    hexlm_hooks hooks{};
    hooks.user = &host;
    hooks.on_event = OnEvent;
    if (host.dog) hooks.dog_sign = DogSign;
    if (own_store) {
      hooks.store_load = Load;
      hooks.store_save = Save;
      hooks.store_delete = Delete;
    }
    char* error = nullptr;
    code_ = hexlm_create(config.c_str(), &hooks, &client_, &error);
    if (code_ != HEXLM_OK) {
      hexlm::test::Fail(__FILE__, __LINE__, std::string("hexlm_create: ") + (error ? error : ""));
    }
    hexlm_free(error);
  }
  ~Api() { hexlm_destroy(client_); }
  bool ok() const { return client_ != nullptr; }

  // Calls a method; returns its code and leaves the response in out.
  int Call(const char* method, const std::string& request, Value& out) {
    char* response = nullptr;
    const int code = hexlm_call(client_, method, request.c_str(), &response);
    out = Value();
    if (!response || !Value::Parse(response, out)) {
      hexlm::test::Fail(__FILE__, __LINE__, std::string(method) + " returned no JSON");
    }
    hexlm_free(response);
    return code;
  }
  // Calls a method that must succeed.
  Value Must(const char* method, const std::string& request = "{}") {
    Value out;
    const int code = Call(method, request, out);
    if (code != HEXLM_OK) {
      hexlm::test::Fail(__FILE__, __LINE__, std::string(method) + " failed: " + out.Dump());
    }
    return out;
  }

 private:
  hexlm_client* client_ = nullptr;
  int code_ = 0;
};

std::string Get(const Value& v, const char* a, const char* b = nullptr, const char* c = nullptr) {
  const Value* x = v.Get(a);
  if (x && b) x = x->Get(b);
  if (x && c) x = x->Get(c);
  return x && x->IsString() ? x->AsString() : std::string();
}

std::string Sha256Hex(const std::string& data) {
  std::string digest;
  hexlm::crypto::Sha256(data, digest);
  return hexlm::test::Hex(digest);
}

}

HEXLM_TEST(CApiExportsUndecoratedNamesAndReportsErrors) {
  HMODULE dll = GetModuleHandleW(L"hexlm.dll");
  HEXLM_REQUIRE(dll != nullptr);
  for (const char* name : {"hexlm_version", "hexlm_create", "hexlm_call", "hexlm_destroy", "hexlm_free"}) {
    HEXLM_CHECK(GetProcAddress(dll, name) != nullptr);
  }
  HEXLM_CHECK(std::string(hexlm_version()) == "1.0.1");

  char* response = nullptr;
  HEXLM_CHECK(hexlm_call(nullptr, "device_id", nullptr, &response) == HEXLM_E_INVALID_ARGUMENT);
  Value error;
  HEXLM_CHECK(response && Value::Parse(response, error) && Get(error, "code") == "invalid_argument");
  hexlm_free(response);

  hexlm_client* client = nullptr;
  char* error_json = nullptr;
  HEXLM_CHECK(hexlm_create("{not json", nullptr, &client, &error_json) == HEXLM_E_INVALID_ARGUMENT);
  HEXLM_CHECK(client == nullptr && error_json != nullptr);
  hexlm_free(error_json);
  HEXLM_CHECK(hexlm_create(R"({"server_url":"http://127.0.0.1:1","software_id":"Hex-0000-0000",)"
                           R"("version_id":"v1","version_key":"hlmv1:AAAA"})",
                           nullptr, &client, nullptr) == HEXLM_E_INVALID_ARGUMENT);
}

HEXLM_TEST(CApiTakesCertPinsAndRefusesMalformedOnes) {
  TestServer server;
  HEXLM_REQUIRE(server.Start());
  DirGuard dir;
  const std::string pin = hexlm::util::Base64Encode(std::string(32, '\x07'));
  for (const std::string bad : {std::string(R"("cert_pins":")") + pin + "\"",
                                std::string(R"("cert_pins":[7])"),
                                std::string(R"("cert_pins":["nope"])"),
                                std::string(R"("cert_pins":[")") + pin + R"(","sha1/)" + pin + "\"]"}) {
    hexlm_client* client = nullptr;
    char* error_json = nullptr;
    HEXLM_CHECK(hexlm_create(server.ConfigJson(dir.path, bad).c_str(), nullptr, &client,
                             &error_json) == HEXLM_E_INVALID_ARGUMENT);
    HEXLM_CHECK(client == nullptr && error_json != nullptr);
    hexlm_free(error_json);
  }
  Host host;
  Api api(server.ConfigJson(dir.path, R"("cert_pins":[")" + pin + R"(","sha256/)" + pin + "\"]"),
          host);
  HEXLM_REQUIRE(api.ok());
  // Plain http carries no certificate, so nothing is checked: the probe before the first
  // authentication is harmless and the server answers the sign-in itself.
  Value out;
  HEXLM_CHECK(api.Call("resume", "{}", out) == HEXLM_E_SIGN_IN_REQUIRED);
  const int refused = api.Call(
      "sign_in_account", R"({"user_name":"nobody@example.com","password":"Wrong-Horse-1"})", out);
  int64_t status = 0;
  HEXLM_CHECK(refused > 0 && out.Get("status") && out.Get("status")->ToInt(status) &&
              status == refused);
}

HEXLM_TEST(CApiSignsUpActsAndTransfersThroughAHostStore) {
  TestServer server;
  HEXLM_REQUIRE(server.Start());
  DirGuard dir;
  Host host;
  {
    Api api(server.ConfigJson(dir.path), host, true);
    HEXLM_REQUIRE(api.ok());

    Value out;
    // A refusal returns the server's status itself: 66 asks for the picture check.
    HEXLM_CHECK(api.Call("request_sign_up_code", R"({"user_name":"dave@example.com"})", out) == 66);
    HEXLM_CHECK(Get(out, "code") == "human_check");
    HEXLM_CHECK(Get(out, "reject", "human_id") == "q1");
    HEXLM_CHECK(Get(out, "reject", "agreement_url") == "https://example.com/terms");
    const Value sent = api.Must("request_sign_up_code",
                                R"({"user_name":"dave@example.com","human_id":"q1","human_text":"right"})");
    int64_t retry_after = 0;
    HEXLM_CHECK(sent.Get("retry_after_ms") && sent.Get("retry_after_ms")->ToInt(retry_after) &&
                retry_after > hexlm::LocalMs());
    std::string code;
    for (int i = 0; i < 250 && code.empty(); i++) {
      code = Get(server.Call("GET", "/_test/codes/last"), "code");
      if (code.empty()) std::this_thread::sleep_for(std::chrono::milliseconds(20));
    }
    HEXLM_REQUIRE(!code.empty());
    api.Must("sign_up", R"({"user_name":"dave@example.com","code":")" + code +
                            R"(","password":"Fresh-Horse-42"})");
    {
      std::lock_guard<std::mutex> lock(host.mu);
      HEXLM_CHECK(host.stored && host.chain.find("\"key_id\"") != std::string::npos);
    }

    api.Must("change_pass", R"({"old_pass":"Fresh-Horse-42","new_pass":"Newer-Horse-43"})");
    const Value opt = api.Must("promo_opt_out", R"({"opt_out":true})");
    HEXLM_CHECK(opt.Get("promo_opt_out") && opt.Get("promo_opt_out")->Get("promo_opt_out") &&
                opt.Get("promo_opt_out")->Get("promo_opt_out")->AsBool());
    api.Must("var_store", R"({"key":"theme","value":"dark","op_id":"keep-1"})");
    HEXLM_CHECK(Get(api.Must("var_fetch", R"({"keys":["theme"]})"), "var_fetch", "values", "theme") == "dark");

    for (const char* kind : {"open", "export", "export"}) {
      api.Must("track", std::string(R"({"type":")") + kind + R"(","extra":{"from":"test"}})");
    }
    HEXLM_CHECK(api.Call("track", R"({"type":""})", out) == HEXLM_E_EVENT_INVALID);
    api.Must("flush");
    HEXLM_CHECK(server.Count("/_test/telemetry") == 3);

    const std::string data = "hosted bytes \x01\x02";
    api.Must("upload", R"({"key":"saves/slot1.dat","data":")" + hexlm::util::Base64Encode(data) + "\"}");
    const Value got = api.Must("download", R"({"key":"saves/slot1.dat"})");
    std::string back;
    HEXLM_CHECK(hexlm::util::Base64Decode(Get(got, "data"), back) && back == data);
    const Value listed = api.Must("data_list");
    const Value* objects = listed.Get("data_list") ? listed.Get("data_list")->Get("objects") : nullptr;
    HEXLM_CHECK(objects && objects->Items().size() == 1 && Get(objects->Items()[0], "key") == "saves/slot1.dat");
    HEXLM_CHECK(api.Call("download", R"({"key":"missing.dat"})", out) == 50);
    HEXLM_CHECK(Get(out, "code") == "refused");

    // Downloading to an existing file path must not truncate the target when the download fails,
    // and must replace it cleanly on success with no temporary sibling left behind.
    std::filesystem::create_directories(dir.path);
    const std::filesystem::path target = dir.path / "existing.bin";
    {
      std::ofstream seed_file(target, std::ios::binary | std::ios::trunc);
      seed_file << "keep-original-contents";
    }
    HEXLM_CHECK(api.Call("download",
                         R"({"key":"missing.dat","path":)" + Value(target.u8string()).Dump() + "}",
                         out) == 50);
    {
      std::ifstream check_in(target, std::ios::binary);
      const std::string intact((std::istreambuf_iterator<char>(check_in)),
                               std::istreambuf_iterator<char>());
      HEXLM_CHECK(intact == "keep-original-contents");
    }
    api.Must("download",
             R"({"key":"saves/slot1.dat","path":)" + Value(target.u8string()).Dump() + "}");
    {
      std::ifstream check_in(target, std::ios::binary);
      const std::string replaced((std::istreambuf_iterator<char>(check_in)),
                                 std::istreambuf_iterator<char>());
      HEXLM_CHECK(replaced == data);
    }
    bool leftover_part = false;
    for (const auto& entry : std::filesystem::directory_iterator(dir.path)) {
      if (entry.path().filename().u8string().find(".part.") != std::string::npos) {
        leftover_part = true;
      }
    }
    HEXLM_CHECK(!leftover_part);
  }

  // The host store carried the chain: a new client resumes from it alone.
  {
    Api again(server.ConfigJson(dir.path), host, true);
    HEXLM_REQUIRE(again.ok());
    again.Must("resume");
    again.Must("check_messages");
    again.Must("sign_out");
    Value out;
    const int refused = again.Call("sign_in_account",
                                   R"({"user_name":"dave@example.com","password":"Fresh-Horse-42"})", out);
    int64_t status = 0;
    HEXLM_CHECK(refused > 0 && out.Get("status") && out.Get("status")->ToInt(status) && status == refused);
    HEXLM_CHECK(Get(out, "category") == "auth_session");
    again.Must("sign_in_account", R"({"user_name":"dave@example.com","password":"Newer-Horse-43"})");
  }
  std::lock_guard<std::mutex> lock(host.mu);
  HEXLM_CHECK(host.saves >= 2);
}

HEXLM_TEST(CApiSignsInByWechatScan) {
  TestServer server;
  HEXLM_REQUIRE(server.Start());
  server.Call("POST", "/_test/signup_policy", R"({"mode":"scan"})");
  DirGuard dir;
  Host host;
  host.server = &server;
  Api api(server.ConfigJson(dir.path), host);
  HEXLM_REQUIRE(api.ok());

  // The user scans while the SDK polls: the provider's callback lands from another thread.
  std::string url;
  std::thread waiter([&] {
    std::string event;
    if (!host.events.Next(event, std::chrono::seconds(30))) return;
    Value e;
    if (!Value::Parse(event, e) || Get(e, "type") != "oauth_prompt") return;
    url = Get(e, "url");
    const size_t at = url.find("state=");
    const std::string state = url.substr(at + 6, url.find_first_of("&#", at) - at - 6);
    const Value done = server.Call("POST", "/_test/oauth/complete",
                                   R"({"state":")" + state + R"(","code":"code-1","subject":"openid-1"})");
    if (Get(done, "result") != "done") hexlm::test::Fail(__FILE__, __LINE__, done.Dump());
  });
  Value out;
  const int code = api.Call("sign_in_oauth", R"({"provider_id":"wechat","timeout_ms":60000})", out);
  waiter.join();
  HEXLM_CHECK(code == HEXLM_OK);
  HEXLM_CHECK(url.rfind("https://open.weixin.qq.com/connect/qrconnect?", 0) == 0);
  HEXLM_CHECK(url.size() > 16 && url.substr(url.size() - 16) == "#wechat_redirect");
  // url.Values.Encode: sorted keys, query-escaped values.
  std::string redirect = server.public_base_url + "/api/oauth/callback/wechat";
  std::string escaped;
  for (char c : redirect) {
    if (c == ':') escaped += "%3A";
    else if (c == '/') escaped += "%2F";
    else escaped.push_back(c);
  }
  HEXLM_CHECK(url.find("appid=app-wechat&redirect_uri=" + escaped + "&response_type=code&scope=snsapi_login&state=") !=
              std::string::npos);
  const Value bindings = api.Must("oauth_list");
  const Value* list = bindings.Get("oauth_list") ? bindings.Get("oauth_list")->Get("bindings") : nullptr;
  HEXLM_CHECK(list && list->Items().size() == 1 && Get(list->Items()[0], "provider_id") == "wechat");
}

HEXLM_TEST(CApiSignsInWithDogsAndVerifiesAnUpgrade) {
  TestServer server;
  HEXLM_REQUIRE(server.Start());
  const std::string seed(32, '\x42');
  DirGuard dir;
  Host host;

#ifndef HEXLM_ENABLE_SOFTDOG
  // Release builds gate out soft_dog so callers must supply a host hardware-key callback.
  {
    hexlm_client* refused = nullptr;
    char* error_json = nullptr;
    const std::string soft_extra = R"("soft_dog":{"key_ver":"ed25519","seed":")" +
                                   hexlm::util::Base64Encode(seed) + "\"}";
    HEXLM_CHECK(hexlm_create(server.ConfigJson(dir.path, soft_extra).c_str(), nullptr, &refused,
                             &error_json) == HEXLM_E_INVALID_ARGUMENT);
    Value err_val;
    HEXLM_CHECK(refused == nullptr && error_json != nullptr && Value::Parse(error_json, err_val));
    HEXLM_CHECK(Get(err_val, "code") == "invalid_argument");
    HEXLM_CHECK(Get(err_val, "detail").find("soft_dog") != std::string::npos);
    hexlm_free(error_json);
  }
#endif

  {
    HEXLM_REQUIRE(hexlm::NewSoftDog("ed25519", seed, host.dog).ok());
    const std::string extra = R"("platform":"windows","version_code":1,"code_sign_key":")" +
                              server.code_sign_key + R"(","dog":{"key_ver":")" +
                              host.dog->KeyVer() + R"(","public_key":")" +
                              host.dog->PublicKey() + "\"}";
    Api api(server.ConfigJson(dir.path, extra), host);
    HEXLM_REQUIRE(api.ok());

    // The seeded dog is RFC 8032's key for that seed, as Go's ed25519.NewKeyFromSeed makes it.
    uint8_t secret[64], pub[32], copy[32];
    std::memcpy(copy, seed.data(), 32);
    hexlm_monocypher::crypto_ed25519_key_pair(secret, pub, copy);
    const Value dog = api.Must("dog");
    HEXLM_CHECK(Get(dog, "key_ver") == "ed25519");
    HEXLM_CHECK(Get(dog, "public_key") == hexlm::test::Hex(std::string(reinterpret_cast<char*>(pub), 32)));
    server.Call("POST", "/_test/dogs", R"({"key_ver":"ed25519","public_key":")" + Get(dog, "public_key") +
                                           R"(","serial":"SN-ED"})");
    api.Must("sign_in_dog");
    const Value grace = api.Must("offline");
    int64_t until = 0;
    HEXLM_CHECK(grace.Get("allowed") && grace.Get("allowed")->AsBool());
    HEXLM_CHECK(grace.Get("until_ms")->ToInt(until) && until > hexlm::LocalMs() + 3600'000);

    const Value published = server.Call("POST", "/_test/releases", R"({"version_code":2,"platform":"windows"})");
    const Value checked = api.Must("release_check");
    const Value* offer = checked.Get("release_check");
    HEXLM_REQUIRE(offer && !Get(*offer, "latest_version_id").empty());
    const std::string offer_json = offer->Dump();
    const Value verified = api.Must("verify_release", R"({"offer":)" + offer_json + "}");
    int64_t version_code = 0;
    HEXLM_CHECK(verified.Get("manifest")->Get("version_code")->ToInt(version_code) && version_code == 2);
    HEXLM_CHECK(Get(verified, "manifest", "sha256") == Get(published, "sha256"));

    const std::filesystem::path package = dir.path / "package.bin";
    api.Must("download_release", R"({"offer":)" + offer_json + R"(,"path":)" +
                                     Value(package.u8string()).Dump() + "}");
    std::ifstream in(package, std::ios::binary);
    const std::string bytes((std::istreambuf_iterator<char>(in)), std::istreambuf_iterator<char>());
    HEXLM_CHECK(Sha256Hex(bytes) == Get(published, "sha256"));
    bool leftover_part = false;
    for (const auto& entry : std::filesystem::directory_iterator(dir.path)) {
      if (entry.path().filename().u8string().find(".part") != std::string::npos) {
        leftover_part = true;
      }
    }
    HEXLM_CHECK(!leftover_part);

    // A manifest altered after signing is refused.
    Value tampered = *offer;
    std::string raw;
    hexlm::util::Base64Decode(Get(tampered, "manifest"), raw);
    tampered.Set("manifest", Value(hexlm::util::Base64Encode(raw + " ")));
    Value out;
    HEXLM_CHECK(api.Call("verify_release", R"({"offer":)" + tampered.Dump() + "}", out) ==
                HEXLM_E_RELEASE_REJECTED);
    HEXLM_CHECK(Get(out, "code") == "release_rejected");

    // A build with version_code == 0 must fail closed on verify_release.
    DirGuard zero_dir;
    Host zero_host;
    Api zero_vc(server.ConfigJson(zero_dir.path,
                                  R"("platform":"windows","version_code":0,"code_sign_key":")" +
                                      server.code_sign_key + "\""),
                zero_host);
    HEXLM_REQUIRE(zero_vc.ok());
    HEXLM_CHECK(zero_vc.Call("verify_release", R"({"offer":)" + offer_json + "}", out) ==
                HEXLM_E_INVALID_ARGUMENT);
    HEXLM_CHECK(Get(out, "code") == "invalid_argument");
  }

  // A P-256 dog signs r||s over SHA-256, which the server checks the same way.
  DirGuard p256_dir;
  Host p256_host;
  HEXLM_REQUIRE(hexlm::NewSoftDog("p256", "", p256_host.dog).ok());
  const std::string p256_extra = R"("dog":{"key_ver":")" + p256_host.dog->KeyVer() +
                                 R"(","public_key":")" + p256_host.dog->PublicKey() + "\"}";
  Api p256(server.ConfigJson(p256_dir.path, p256_extra), p256_host);
  HEXLM_REQUIRE(p256.ok());
  const Value dog = p256.Must("dog");
  const std::string pub = Get(dog, "public_key");
  HEXLM_CHECK(pub.size() == 66 && (pub.rfind("02", 0) == 0 || pub.rfind("03", 0) == 0));
  server.Call("POST", "/_test/dogs", R"({"key_ver":"p256","public_key":")" + pub + R"(","serial":"SN-P256"})");
  p256.Must("sign_in_dog");
  p256.Must("check_messages");
}

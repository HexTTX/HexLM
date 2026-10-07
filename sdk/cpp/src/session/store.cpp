#include "session/store.h"

#include <windows.h>
#include <dpapi.h>

#pragma comment(lib, "crypt32.lib")

#include <fstream>
#include <iterator>
#include <system_error>
#include <utility>

#include "crypto/primitives.h"
#include "util/base64.h"
#include "util/json.h"

namespace hexlm {

namespace {

Error Dpapi(std::string_view in, std::string_view entropy, bool protect, std::string& out) {
  if (in.empty()) {
    out.clear();
    return Error{};
  }
  DATA_BLOB input{static_cast<DWORD>(in.size()),
                  reinterpret_cast<BYTE*>(const_cast<char*>(in.data()))};
  DATA_BLOB extra{static_cast<DWORD>(entropy.size()),
                  reinterpret_cast<BYTE*>(const_cast<char*>(entropy.data()))};
  DATA_BLOB output{};
  const BOOL ok =
      protect ? CryptProtectData(&input, nullptr, &extra, nullptr, nullptr,
                                 CRYPTPROTECT_UI_FORBIDDEN, &output)
              : CryptUnprotectData(&input, nullptr, &extra, nullptr, nullptr,
                                   CRYPTPROTECT_UI_FORBIDDEN, &output);
  if (!ok) {
    return Error::Of(ErrorCode::kSystem, std::string(protect ? "CryptProtectData" : "CryptUnprotectData") +
                                             " failed with " + std::to_string(GetLastError()));
  }
  out.assign(reinterpret_cast<const char*>(output.pbData), output.cbData);
  if (!protect) SecureZeroMemory(output.pbData, output.cbData);
  LocalFree(output.pbData);
  return Error{};
}

class FileStore final : public Store {
 public:
  FileStore(std::filesystem::path dir, std::string_view software_id)
      : dir_(std::move(dir)), path_(dir_ / "chain.bin") {
    entropy_ = std::string("hexlm/chain/v1", 14);
    entropy_.push_back('\0');
    entropy_.append(software_id);
  }

  Error Load(std::string& data, bool& found) override {
    found = false;
    std::ifstream in(path_, std::ios::binary);
    if (!in) {
      std::error_code ec;
      if (!std::filesystem::exists(path_, ec)) return Error{};
      return Error::Of(ErrorCode::kSystem, "cannot read " + path_.u8string());
    }
    const std::string sealed((std::istreambuf_iterator<char>(in)), std::istreambuf_iterator<char>());
    if (Error err = Dpapi(sealed, entropy_, false, data); !err.ok()) return err;
    found = true;
    return Error{};
  }

  Error Save(std::string_view data) override {
    std::string sealed;
    if (Error err = Dpapi(data, entropy_, true, sealed); !err.ok()) return err;
    std::error_code ec;
    std::filesystem::create_directories(dir_, ec);
    if (ec) return Error::Of(ErrorCode::kSystem, "cannot create " + dir_.u8string());
    const std::filesystem::path temp = path_.native() + L".tmp";
    {
      std::ofstream out(temp, std::ios::binary | std::ios::trunc);
      out.write(sealed.data(), static_cast<std::streamsize>(sealed.size()));
      if (!out.flush()) return Error::Of(ErrorCode::kSystem, "cannot write " + temp.u8string());
    }
    if (!MoveFileExW(temp.c_str(), path_.c_str(), MOVEFILE_REPLACE_EXISTING)) {
      return Error::Of(ErrorCode::kSystem,
                       "replacing the chain file failed with " + std::to_string(GetLastError()));
    }
    return Error{};
  }

  Error Delete() override {
    std::error_code ec;
    std::filesystem::remove(path_, ec);
    if (ec) return Error::Of(ErrorCode::kSystem, "cannot delete " + path_.u8string());
    return Error{};
  }

 private:
  std::filesystem::path dir_;
  std::filesystem::path path_;
  std::string entropy_;
};

bool ReadInt(const json::Value& v, const char* key, int64_t& out) {
  const json::Value* x = v.Get(key);
  return !x || x->IsNull() || (x->IsNumber() && x->ToInt(out));
}

bool ReadBytes(const json::Value& v, const char* key, std::string& out) {
  const json::Value* x = v.Get(key);
  if (!x || x->IsNull()) return true;
  return x->IsString() && util::Base64Decode(x->AsString(), out);
}

bool ReadString(const json::Value& v, const char* key, std::string& out) {
  const json::Value* x = v.Get(key);
  if (!x || x->IsNull()) return true;
  if (!x->IsString()) return false;
  out = x->AsString();
  return true;
}

}

std::unique_ptr<Store> NewFileStore(const std::filesystem::path& dir,
                                    std::string_view software_id) {
  return std::make_unique<FileStore>(dir, software_id);
}

std::string EncodeChain(const ChainRecord& r) {
  json::Value v = json::Value::Object();
  v.Set("key_id", json::Value(r.key_id));
  v.Set("key", json::Value(util::Base64Encode(r.key)));
  v.Set("kind", json::Value(r.kind));
  v.Set("grace_ms", json::Value::FromUint(r.grace_ms));
  v.Set("anchor_ms", json::Value::FromInt(r.anchor_ms));
  v.Set("local_ms", json::Value::FromInt(r.local_ms));
  v.Set("offset_ms", json::Value::FromInt(r.offset_ms));
  if (!r.rights.empty()) v.Set("rights", json::Value(util::Base64Encode(r.rights)));
  return v.Dump();
}

bool DecodeChain(std::string_view text, ChainRecord& out) {
  json::Value v;
  if (!json::Value::Parse(std::string(text), v) || !v.IsObject()) return false;
  ChainRecord r;
  uint64_t grace = 0;
  if (const json::Value* g = v.Get("grace_ms"); g && !g->IsNull() && !(g->IsNumber() && g->ToUint(grace))) {
    return false;
  }
  r.grace_ms = grace;
  if (!ReadString(v, "key_id", r.key_id) || !ReadBytes(v, "key", r.key) ||
      !ReadString(v, "kind", r.kind) || !ReadInt(v, "anchor_ms", r.anchor_ms) ||
      !ReadInt(v, "local_ms", r.local_ms) || !ReadInt(v, "offset_ms", r.offset_ms) ||
      !ReadBytes(v, "rights", r.rights)) {
    return false;
  }
  out = std::move(r);
  return true;
}

Error LoadChain(Store& store, std::optional<ChainRecord>& out) {
  out.reset();
  std::string raw;
  bool found = false;
  if (Error err = store.Load(raw, found); !err.ok() || !found) return err;
  ChainRecord record;
  const bool ok = DecodeChain(raw, record);
  crypto::Wipe(raw);
  if (!ok) return Error::Of(ErrorCode::kSystem, "the stored device chain is not readable");
  if (record.key_id.empty() || record.key.empty()) return Error{};
  out = std::move(record);
  return Error{};
}

Error SaveChain(Store& store, const ChainRecord& record) {
  std::string raw = EncodeChain(record);
  Error err = store.Save(raw);
  crypto::Wipe(raw);
  return err;
}

}

#include "session/store.h"

#include <windows.h>
#include <dpapi.h>

#pragma comment(lib, "crypt32.lib")

#include <algorithm>
#include <cstddef>
#include <cstring>
#include <fstream>
#include <iterator>
#include <system_error>
#include <utility>
#include <vector>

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

    std::filesystem::path target = std::filesystem::absolute(path_, ec);
    if (ec || target.empty() || target.filename().empty()) {
      return Error::Of(ErrorCode::kSystem, "invalid chain path " + path_.u8string());
    }
    target.make_preferred();

    // Create a uniquely named sibling file with exclusive access and no reparse-point following,
    // then rename it into place via the open handle to eliminate close-to-rename TOCTOU.
    HANDLE handle = INVALID_HANDLE_VALUE;
    std::wstring temp;
    static const wchar_t kHex[] = L"0123456789abcdef";
    for (int attempt = 0; attempt < 16; attempt++) {
      uint8_t rnd[8] = {};
      if (!crypto::RandomBytes(rnd, sizeof rnd)) {
        return Error::Of(ErrorCode::kSystem, "no randomness for chain temp file");
      }
      temp = target.native() + L".tmp.";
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
                         "creating chain temp file failed with " + std::to_string(err));
      }
    }
    if (handle == INVALID_HANDLE_VALUE) {
      return Error::Of(ErrorCode::kSystem, "could not allocate chain temp file");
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

    const char* ptr = sealed.data();
    size_t remaining = sealed.size();
    while (remaining > 0) {
      const DWORD chunk = static_cast<DWORD>(std::min<size_t>(remaining, 1u << 20));
      DWORD written = 0;
      if (!WriteFile(handle, ptr, chunk, &written, nullptr) || written == 0) {
        const DWORD err = GetLastError();
        abort_temp();
        return Error::Of(ErrorCode::kSystem,
                         "writing chain temp file failed with " + std::to_string(err));
      }
      ptr += written;
      remaining -= written;
    }
    if (!FlushFileBuffers(handle)) {
      const DWORD err = GetLastError();
      abort_temp();
      return Error::Of(ErrorCode::kSystem,
                       "flushing chain temp file failed with " + std::to_string(err));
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
      const DWORD err = GetLastError();
      abort_temp();
      return Error::Of(ErrorCode::kSystem,
                       "replacing the chain file failed with " + std::to_string(err));
    }
    HANDLE to_close = handle;
    handle = INVALID_HANDLE_VALUE;
    if (!CloseHandle(to_close)) {
      return Error::Of(ErrorCode::kSystem,
                       "closing the chain file failed with " + std::to_string(GetLastError()));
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

bool ReadBool(const json::Value& v, const char* key, bool& out) {
  const json::Value* x = v.Get(key);
  if (!x || x->IsNull()) return true;
  if (!x->IsBool()) return false;
  out = x->AsBool();
  return true;
}

bool DecodeHexBytes(std::string_view hex, std::string& out) {
  if (hex.size() % 2 != 0) return false;
  std::string decoded;
  decoded.reserve(hex.size() / 2);
  auto nibble = [](char c) -> int {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
  };
  for (size_t i = 0; i < hex.size(); i += 2) {
    const int hi = nibble(hex[i]);
    const int lo = nibble(hex[i + 1]);
    if (hi < 0 || lo < 0) return false;
    decoded.push_back(static_cast<char>((hi << 4) | lo));
  }
  out = std::move(decoded);
  return true;
}

// Accepts either 32-char hex (16 raw bytes) or standard base64 for pending_reissue_nonce so
// chains interoperate cleanly with both hex and []byte JSON encoders.
bool ReadNonceBytes(const json::Value& v, const char* key, std::string& out) {
  const json::Value* x = v.Get(key);
  if (!x || x->IsNull()) return true;
  if (!x->IsString()) return false;
  const std::string& text = x->AsString();
  if (text.empty()) {
    out.clear();
    return true;
  }
  if (text.size() == 32 && DecodeHexBytes(text, out)) return true;
  return util::Base64Decode(text, out);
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
  if (r.rolled_back) v.Set("rolled_back", json::Value(true));
  if (!r.grace_grant.empty()) v.Set("grace_grant", json::Value(util::Base64Encode(r.grace_grant)));
  if (!r.grace_grant_sig.empty()) {
    v.Set("grace_grant_sig", json::Value(util::Base64Encode(r.grace_grant_sig)));
  }
  if (!r.pending_reissue_key_id.empty()) {
    v.Set("pending_reissue_key_id", json::Value(r.pending_reissue_key_id));
  }
  if (!r.pending_reissue_nonce.empty()) {
    v.Set("pending_reissue_nonce", json::Value(util::Base64Encode(r.pending_reissue_nonce)));
  }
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
      !ReadBytes(v, "rights", r.rights) || !ReadBool(v, "rolled_back", r.rolled_back) ||
      !ReadBytes(v, "grace_grant", r.grace_grant) ||
      !ReadBytes(v, "grace_grant_sig", r.grace_grant_sig) ||
      !ReadString(v, "pending_reissue_key_id", r.pending_reissue_key_id) ||
      !ReadNonceBytes(v, "pending_reissue_nonce", r.pending_reissue_nonce)) {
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

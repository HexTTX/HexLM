#include "session/device.h"

#include <windows.h>
#include <knownfolders.h>
#include <objbase.h>
#include <shlobj.h>

#pragma comment(lib, "advapi32.lib")
#pragma comment(lib, "ole32.lib")
#pragma comment(lib, "shell32.lib")

#include <fstream>
#include <iterator>
#include <system_error>

#include "crypto/primitives.h"
#include "session/shared_area.h"
#include "util/text.h"

namespace hexlm {

namespace {

std::string MachineGuid() {
  wchar_t value[128] = {};
  DWORD size = sizeof value;
  // The 64-bit view, as Go reads it, so x86 and x64 builds of one host agree.
  if (RegGetValueW(HKEY_LOCAL_MACHINE, L"SOFTWARE\\Microsoft\\Cryptography", L"MachineGuid",
                   RRF_RT_REG_SZ | RRF_SUBKEY_WOW6464KEY, nullptr, value, &size) != ERROR_SUCCESS) {
    return {};
  }
  return util::Narrow(value);
}

// Go's crypto/rand.Text: 26 characters of the standard base32 alphabet, 128 bits and more.
std::string RandomText() {
  static const char kAlphabet[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  unsigned char raw[26];
  if (!crypto::RandomBytes(raw, sizeof raw)) return {};
  std::string out;
  for (unsigned char c : raw) out.push_back(kAlphabet[c & 31]);
  return out;
}

Error LocalMachineId(const std::filesystem::path& dir, std::string& out) {
  const std::filesystem::path path = dir / "device.id";
  {
    std::ifstream in(path, std::ios::binary);
    if (in) {
      const std::string raw((std::istreambuf_iterator<char>(in)), std::istreambuf_iterator<char>());
      out = util::TrimSpace(raw);
      if (!out.empty()) return Error{};
    }
  }
  std::error_code ec;
  std::filesystem::create_directories(dir, ec);
  if (ec) return Error::Of(ErrorCode::kSystem, "cannot create " + dir.u8string());
  out = RandomText();
  if (out.empty()) return Error::Of(ErrorCode::kSystem, "no randomness for a device identifier");
  std::ofstream file(path, std::ios::binary | std::ios::trunc);
  file << out;
  if (!file.flush()) return Error::Of(ErrorCode::kSystem, "cannot write " + path.u8string());
  return Error{};
}

}

Error DefaultDir(std::string_view software_id, std::filesystem::path& out) {
  PWSTR known = nullptr;
  // Query Shell Known Folders instead of %LOCALAPPDATA% so an untrusted environment cannot
  // redirect the chain store and local device identifier.
  const HRESULT hr =
      SHGetKnownFolderPath(FOLDERID_LocalAppData, KF_FLAG_DONT_VERIFY, nullptr, &known);
  if (FAILED(hr) || !known || !*known) {
    if (known) CoTaskMemFree(known);
    return Error::Of(ErrorCode::kSystem,
                     "SHGetKnownFolderPath(FOLDERID_LocalAppData) failed with " +
                         std::to_string(hr));
  }
  out = std::filesystem::path(known) / "HexLM" / util::Widen(ObjectName(software_id));
  CoTaskMemFree(known);
  return Error{};
}

Error DeviceId(std::string_view software_id, const std::filesystem::path& dir, std::string& out) {
  std::string machine = util::TrimSpace(MachineGuid());
  if (machine.empty()) {
    if (Error err = LocalMachineId(dir, machine); !err.ok()) return err;
  }
  std::string input("hexlm/device/v1", 15);
  input.push_back('\0');
  input.append(machine);
  input.push_back('\0');
  input.append(software_id);
  std::string digest;
  if (!crypto::Sha256(input, digest)) return Error::Of(ErrorCode::kSystem, "SHA-256 failed");
  static const char kHex[] = "0123456789abcdef";
  out.clear();
  for (size_t i = 0; i < 16; i++) {
    const auto c = static_cast<unsigned char>(digest[i]);
    out.push_back(kHex[c >> 4]);
    out.push_back(kHex[c & 15]);
  }
  return Error{};
}

}

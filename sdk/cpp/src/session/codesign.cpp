#include "session/codesign.h"

#include <algorithm>
#include <cctype>
#include <set>

#include "crypto/primitives.h"
#include "util/base64.h"
#include "util/json.h"
#include "util/text.h"

namespace hexlm::codesign {

namespace {

// Decodes the next UTF-8 code point at i; false on an invalid sequence, as Go's utf8.Valid sees
// it (no overlongs, no surrogates, nothing past U+10FFFF).
bool NextRune(std::string_view s, size_t& i, uint32_t& cp) {
  const auto b0 = static_cast<unsigned char>(s[i]);
  if (b0 < 0x80) {
    cp = b0;
    i++;
    return true;
  }
  int n = 0;
  uint32_t min = 0;
  if ((b0 & 0xE0) == 0xC0) {
    n = 1;
    cp = b0 & 0x1F;
    min = 0x80;
  } else if ((b0 & 0xF0) == 0xE0) {
    n = 2;
    cp = b0 & 0x0F;
    min = 0x800;
  } else if ((b0 & 0xF8) == 0xF0) {
    n = 3;
    cp = b0 & 0x07;
    min = 0x10000;
  } else {
    return false;
  }
  if (i + static_cast<size_t>(n) >= s.size()) return false;
  for (int k = 1; k <= n; k++) {
    const auto b = static_cast<unsigned char>(s[i + static_cast<size_t>(k)]);
    if ((b & 0xC0) != 0x80) return false;
    cp = (cp << 6) | (b & 0x3F);
  }
  if (cp < min || cp > 0x10FFFF || (cp >= 0xD800 && cp <= 0xDFFF)) return false;
  i += static_cast<size_t>(n) + 1;
  return true;
}

bool ValidUtf8(std::string_view s, size_t* runes = nullptr) {
  size_t count = 0;
  for (size_t i = 0; i < s.size(); count++) {
    uint32_t cp = 0;
    if (!NextRune(s, i, cp)) return false;
  }
  if (runes) *runes = count;
  return true;
}

// unicode.IsSpace and unicode.IsControl, for the code points they cover.
bool SpaceOrControl(uint32_t cp) {
  if (cp < 0x20 || (cp >= 0x7F && cp <= 0x9F)) return true;
  switch (cp) {
    case ' ':
    case 0x85:
    case 0xA0:
    case 0x1680:
    case 0x2028:
    case 0x2029:
    case 0x202F:
    case 0x205F:
    case 0x3000:
      return true;
    default:
      return cp >= 0x2000 && cp <= 0x200A;
  }
}

bool Blank(std::string_view s) { return util::TrimSpace(s).empty(); }

bool ValidDigest(std::string_view d) {
  if (d.size() != 64) return false;
  return std::all_of(d.begin(), d.end(),
                     [](char c) { return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'); });
}

// Inspects the top-level JSON "format" member to choose the signing domain prefix; anything else
// falls back to kFormat so legacy v1 and raw-byte callers keep working identically.
std::string_view DetectFormat(std::string_view raw) {
  if (raw.empty() || raw.size() > kMaxManifestBytes) return kFormat;
  json::Value v;
  if (json::Value::Parse(std::string(raw), v) && v.IsObject()) {
    if (const json::Value* fmt = v.Get("format");
        fmt && fmt->IsString() && fmt->AsString() == kFormatV2) {
      return kFormatV2;
    }
  }
  return kFormat;
}

bool ValidUrlImpl(std::string_view raw, size_t max_chars, bool https_only) {
  size_t runes = 0;
  if (raw.empty() || !ValidUtf8(raw, &runes) || runes > max_chars) return false;
  for (size_t i = 0; i < raw.size();) {
    uint32_t cp = 0;
    if (!NextRune(raw, i, cp) || SpaceOrControl(cp)) return false;
  }
  // As net/url reads it: a scheme, then "//" and an authority. Without the slashes there is no
  // host, and an authority with '@' or '\' carries user info or ambiguous host separators.
  const size_t colon = raw.find(':');
  if (colon == std::string_view::npos) return false;
  std::string scheme(raw.substr(0, colon));
  std::transform(scheme.begin(), scheme.end(), scheme.begin(),
                 [](unsigned char c) { return static_cast<char>(std::tolower(c)); });
  if (https_only) {
    if (scheme != "https") return false;
  } else if (scheme != "http" && scheme != "https") {
    return false;
  }
  const std::string_view rest = raw.substr(colon + 1);
  if (rest.substr(0, 2) != "//") return false;
  const std::string_view after = rest.substr(2);
  const std::string_view authority = after.substr(0, after.find_first_of("/?#"));
  if (authority.empty() || authority.find('@') != std::string_view::npos ||
      authority.find('\\') != std::string_view::npos) {
    return false;
  }
  std::string_view host = authority;
  if (host.front() == '[') {
    const size_t close = host.find(']');
    if (close == std::string_view::npos || close <= 1) return false;
    const std::string_view tail = host.substr(close + 1);
    if (!tail.empty()) {
      if (tail.front() != ':') return false;
      const std::string_view port = tail.substr(1);
      if (!std::all_of(port.begin(), port.end(), [](char c) { return c >= '0' && c <= '9'; })) {
        return false;
      }
    }
    host = host.substr(1, close - 1);
  } else {
    const size_t port_colon = authority.rfind(':');
    if (port_colon != std::string_view::npos) {
      const std::string_view port = authority.substr(port_colon + 1);
      if (!std::all_of(port.begin(), port.end(), [](char c) { return c >= '0' && c <= '9'; })) {
        return false;
      }
      host = authority.substr(0, port_colon);
    }
  }
  return !host.empty();
}

}

bool Parse(std::string_view raw, Manifest& out, std::string& why) {
  why.clear();
  if (raw.empty() || raw.size() > kMaxManifestBytes || !ValidUtf8(raw)) {
    why = "the manifest is malformed";
    return false;
  }
  json::Value v;
  if (!json::Value::Parse(std::string(raw), v) || !v.IsObject()) {
    why = "the manifest is malformed";
    return false;
  }
  static const std::set<std::string> kStrings = {"format", "software_id", "version_id",
                                                 "version_number", "platform", "download_url",
                                                 "sha256"};
  static const std::set<std::string> kInts = {"version_code", "size_bytes", "min_version_code",
                                              "issued_at", "expires_at", "min_epoch"};
  Manifest m;
  for (const auto& [key, value] : v.Members()) {
    // Go's decoder fills a JSON null as the zero value; the field checks below then decide.
    if (kStrings.count(key)) {
      if (value.IsNull()) continue;
      if (!value.IsString()) {
        why = "the manifest is malformed";
        return false;
      }
      std::string text = value.AsString();
      if (key == "format") m.format = std::move(text);
      if (key == "software_id") m.software_id = std::move(text);
      if (key == "version_id") m.version_id = std::move(text);
      if (key == "version_number") m.version_number = std::move(text);
      if (key == "platform") m.platform = std::move(text);
      if (key == "download_url") m.download_url = std::move(text);
      if (key == "sha256") m.sha256 = std::move(text);
    } else if (kInts.count(key)) {
      if (value.IsNull()) continue;
      int64_t n = 0;
      if (!value.IsNumber() || !value.ToInt(n)) {
        why = "the manifest is malformed";
        return false;
      }
      if (key == "version_code") m.version_code = n;
      if (key == "size_bytes") m.size_bytes = n;
      if (key == "min_version_code") m.min_version_code = n;
      if (key == "issued_at") m.issued_at = n;
      if (key == "expires_at") m.expires_at = n;
      if (key == "min_epoch") m.min_epoch = n;
    } else {
      why = "the manifest is malformed";
      return false;
    }
  }
  if (m.format != kFormat && m.format != kFormatV2) {
    why = "the manifest is malformed";
    return false;
  }
  const char* field = nullptr;
  if (Blank(m.software_id)) {
    field = "software_id";
  } else if (Blank(m.version_id)) {
    field = "version_id";
  } else if (Blank(m.version_number)) {
    field = "version_number";
  } else if (m.version_code < 1 || m.version_code > kMaxVersionCode) {
    field = "version_code";
  } else if (Blank(m.platform)) {
    field = "platform";
  } else if (m.format == kFormat && !ValidUrl(m.download_url, kMaxUrlChars)) {
    field = "download_url";
  } else if (m.format == kFormatV2 && !ValidHttpsUrl(m.download_url, kMaxUrlChars)) {
    field = "download_url";
  } else if (m.size_bytes < 1) {
    field = "size_bytes";
  } else if (!ValidDigest(m.sha256)) {
    field = "sha256";
  } else if (m.min_version_code < 0 || m.min_version_code >= m.version_code) {
    field = "min_version_code";
  } else if (m.format == kFormat) {
    if (m.issued_at != 0) {
      field = "issued_at";
    } else if (m.expires_at != 0) {
      field = "expires_at";
    } else if (m.min_epoch != 0) {
      field = "min_epoch";
    }
  } else {
    if (m.issued_at <= 0) {
      field = "issued_at";
    } else if (m.expires_at <= m.issued_at) {
      field = "expires_at";
    } else if (m.min_epoch < 0) {
      field = "min_epoch";
    }
  }
  if (field) {
    why = std::string("the manifest field ") + field + " is invalid";
    return false;
  }
  out = std::move(m);
  return true;
}

bool Verify(std::string_view key, std::string_view raw, std::string_view sig) {
  if (key.size() != crypto::kEd25519PublicKeySize || sig.size() != crypto::kEd25519SignatureSize) {
    return false;
  }
  const std::string_view format = DetectFormat(raw);
  std::string message(format);
  message.push_back('\0');
  message.append(raw);
  return crypto::Ed25519Verify(key, message, sig);
}

bool CheckFreshness(const Manifest& m, int64_t now_ms, int64_t min_epoch, std::string& why) {
  why.clear();
  if (m.format == kFormat) {
    if (min_epoch > 0) {
      why = "the legacy manifest carries no revocation epoch";
      return false;
    }
    return true;
  }
  if (m.format != kFormatV2) {
    why = "the manifest is malformed";
    return false;
  }
  if (m.issued_at <= 0 || m.expires_at <= m.issued_at) {
    why = "the manifest has invalid issued_at/expires_at bounds";
    return false;
  }
  if (now_ms > 0 && now_ms >= m.expires_at) {
    why = "the manifest has expired";
    return false;
  }
  if (now_ms > 0 && m.issued_at > now_ms && (m.issued_at - now_ms) > kMaxIssuedSkewMs) {
    why = "the manifest issued_at exceeds forward clock tolerance";
    return false;
  }
  if (min_epoch > 0 && m.min_epoch < min_epoch) {
    why = "the manifest epoch is below the minimum required";
    return false;
  }
  return true;
}

bool ParsePublicKey(std::string_view encoded, std::string& key) {
  std::string raw;
  if (!util::Base64Decode(util::TrimSpace(encoded), raw) ||
      raw.size() != crypto::kEd25519PublicKeySize) {
    return false;
  }
  key = std::move(raw);
  return true;
}

bool SameId(std::string_view a, std::string_view b) {
  auto strip = [](std::string_view s) {
    std::string out;
    for (char c : s) {
      if (c != '-') out.push_back(c);
    }
    return out;
  };
  return strip(a) == strip(b);
}

bool ValidUrl(std::string_view raw, size_t max_chars) { return ValidUrlImpl(raw, max_chars, false); }

bool ValidHttpsUrl(std::string_view raw, size_t max_chars) {
  return ValidUrlImpl(raw, max_chars, true);
}

}

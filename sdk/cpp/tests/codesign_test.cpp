// Upgrade manifests as the Go codesign package reads them: what parses, what verifies, and every
// field that keeps a manifest out.
#include <string>

#include "monocypher-ed25519.h"
#include "session/codesign.h"
#include "test.h"
#include "util/base64.h"

namespace {

namespace cs = hexlm::codesign;

const std::string kGood =
    R"({"format":"hexlm-manifest-1","software_id":"Hex-5d6e-7f80","version_id":"vr-ATvK-TH4U",)"
    R"("version_number":"2.0.0","version_code":2,"platform":"windows",)"
    R"("download_url":"https://dl.example.com/pkg.zip?x=1","size_bytes":4096,)"
    R"("sha256":"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",)"
    R"("min_version_code":0})";

std::string Replace(std::string s, const std::string& from, const std::string& to) {
  s.replace(s.find(from), from.size(), to);
  return s;
}

}

HEXLM_TEST(ManifestParsesEveryField) {
  cs::Manifest m;
  std::string why;
  HEXLM_REQUIRE(cs::Parse(kGood, m, why));
  HEXLM_CHECK(m.software_id == "Hex-5d6e-7f80" && m.version_code == 2 && m.size_bytes == 4096);
  HEXLM_CHECK(m.platform == "windows" && m.min_version_code == 0);
  // The signing tool writes indented JSON with a trailing newline.
  HEXLM_CHECK(cs::Parse("\n  " + kGood + "\n", m, why));
}

HEXLM_TEST(ManifestRejectsWhatGoRejects) {
  cs::Manifest m;
  std::string why;
  const std::string bad[] = {
      Replace(kGood, R"("format":"hexlm-manifest-1")", R"("format":"hexlm-manifest-2")"),
      Replace(kGood, R"("format":"hexlm-manifest-1")", R"("format":"hexlm-manifest-3")"),
      Replace(kGood, R"("min_version_code":0})", R"("min_version_code":0,"extra":1})"),
      Replace(kGood, R"("min_version_code":0})", R"("min_version_code":0,"issued_at":1700000000000})"),
      Replace(kGood, R"("min_version_code":0})", R"("min_version_code":0,"expires_at":1700086400000})"),
      Replace(kGood, R"("min_version_code":0})", R"("min_version_code":0,"min_epoch":1})"),
      Replace(kGood, R"("version_code":2)", R"("version_code":"2")"),
      Replace(kGood, R"("version_code":2)", R"("version_code":2.0)"),
      Replace(kGood, R"("version_code":2)", R"("version_code":0)"),
      Replace(kGood, R"("version_code":2)", R"("version_code":2147483648)"),
      Replace(kGood, R"("min_version_code":0)", R"("min_version_code":2)"),
      Replace(kGood, R"("size_bytes":4096)", R"("size_bytes":0)"),
      Replace(kGood, "9f86d081", "9F86D081"),
      Replace(kGood, R"("platform":"windows")", R"("platform":"  ")"),
      Replace(kGood, "https://dl.example.com/pkg.zip?x=1", "javascript:alert(1)"),
      Replace(kGood, "https://dl.example.com/pkg.zip?x=1", "ftp://dl.example.com/pkg.zip"),
      Replace(kGood, "https://dl.example.com/pkg.zip?x=1", "https://user@dl.example.com/pkg"),
      Replace(kGood, "https://dl.example.com/pkg.zip?x=1", "https:///pkg.zip"),
      Replace(kGood, "https://dl.example.com/pkg.zip?x=1", "https://dl.example.com/a b"),
      Replace(kGood, "https://dl.example.com/pkg.zip?x=1", "https://dl.example.com:80x/pkg"),
      kGood + "{}",
      "[" + kGood + "]",
      Replace(kGood, "2.0.0", "2.0.0\xff"),
      Replace(kGood, R"("version_number":"2.0.0")",
              R"("version_number":")" + std::string(4096, 'x') + R"(")"),
  };
  for (const std::string& manifest : bad) {
    HEXLM_CHECK(!cs::Parse(manifest, m, why));
    HEXLM_CHECK(!why.empty());
  }
}

HEXLM_TEST(ManifestSignatureCoversFormatAndBytes) {
  uint8_t seed[32] = {7};
  uint8_t secret[64], pub[32];
  hexlm_monocypher::crypto_ed25519_key_pair(secret, pub, seed);
  const std::string message = std::string("hexlm-manifest-1") + '\0' + kGood;
  uint8_t sig[64];
  hexlm_monocypher::crypto_ed25519_sign(sig, secret, reinterpret_cast<const uint8_t*>(message.data()),
                                        message.size());
  const std::string key(reinterpret_cast<char*>(pub), 32);
  const std::string signature(reinterpret_cast<char*>(sig), 64);
  HEXLM_CHECK(cs::Verify(key, kGood, signature));
  HEXLM_CHECK(!cs::Verify(key, kGood + " ", signature));

  // The same key's signature over the bare bytes is not a manifest signature.
  uint8_t bare[64];
  hexlm_monocypher::crypto_ed25519_sign(bare, secret, reinterpret_cast<const uint8_t*>(kGood.data()),
                                        kGood.size());
  HEXLM_CHECK(!cs::Verify(key, kGood, std::string(reinterpret_cast<char*>(bare), 64)));

  std::string parsed;
  HEXLM_CHECK(cs::ParsePublicKey("  " + hexlm::util::Base64Encode(key) + "\n", parsed) && parsed == key);
  HEXLM_CHECK(!cs::ParsePublicKey(hexlm::util::Base64Encode(key.substr(1)), parsed));
  HEXLM_CHECK(cs::SameId("vr-ATvK-TH4U", "vrATvKTH4U") && !cs::SameId("vr-ATvK", "vr-ATvL"));
}

HEXLM_TEST(ManifestV2ParseSignVerifyAndFreshness) {
  const std::string kGoodV2 =
      R"({"format":"hexlm-manifest-2","software_id":"Hex-5d6e-7f80","version_id":"vr-ATvK-TH4U",)"
      R"("version_number":"2.0.0","version_code":2,"platform":"windows",)"
      R"("download_url":"https://dl.example.com/pkg.zip?x=1","size_bytes":4096,)"
      R"("sha256":"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",)"
      R"("min_version_code":0,"issued_at":1700000000000,"expires_at":1700086400000,"min_epoch":3})";

  cs::Manifest m;
  std::string why;
  HEXLM_REQUIRE(cs::Parse(kGoodV2, m, why));
  HEXLM_CHECK(m.format == cs::kFormatV2);
  HEXLM_CHECK(m.issued_at == 1700000000000LL);
  HEXLM_CHECK(m.expires_at == 1700086400000LL);
  HEXLM_CHECK(m.min_epoch == 3);

  // Legacy v1 still allows http:// while v2 strictly rejects http:// and invalid v2 fields.
  const std::string v1_http = Replace(kGood, "https://dl.example.com", "http://dl.example.com");
  HEXLM_CHECK(cs::Parse(v1_http, m, why));

  const std::string bad_v2[] = {
      Replace(kGoodV2, "https://dl.example.com", "http://dl.example.com"),
      Replace(kGoodV2, "https://dl.example.com", "http://127.0.0.1"),
      Replace(kGoodV2, "https://dl.example.com", "https://user@dl.example.com"),
      Replace(kGoodV2, "https://dl.example.com", "https://dl.example.com\\evil"),
      Replace(kGoodV2, "https://dl.example.com", "https://:443"),
      Replace(kGoodV2, R"("issued_at":1700000000000)", R"("issued_at":0)"),
      Replace(kGoodV2, R"("expires_at":1700086400000)", R"("expires_at":1700000000000)"),
      Replace(kGoodV2, R"("min_epoch":3)", R"("min_epoch":-1)"),
  };
  for (const std::string& raw : bad_v2) {
    HEXLM_CHECK(!cs::Parse(raw, m, why));
    HEXLM_CHECK(!why.empty());
  }

  // Domain-separated signing: v2 uses "hexlm-manifest-2\0" and rejects v1 cross-version signatures.
  uint8_t seed[32] = {11};
  uint8_t secret[64], pub[32];
  hexlm_monocypher::crypto_ed25519_key_pair(secret, pub, seed);
  const std::string key(reinterpret_cast<char*>(pub), 32);

  auto sign_with = [&](std::string_view prefix, std::string_view raw) {
    std::string msg(prefix);
    msg.push_back('\0');
    msg.append(raw);
    uint8_t sig[64];
    hexlm_monocypher::crypto_ed25519_sign(
        sig, secret, reinterpret_cast<const uint8_t*>(msg.data()), msg.size());
    return std::string(reinterpret_cast<char*>(sig), 64);
  };

  HEXLM_CHECK(cs::Verify(key, kGoodV2, sign_with(cs::kFormatV2, kGoodV2)));
  HEXLM_CHECK(!cs::Verify(key, kGoodV2, sign_with(cs::kFormat, kGoodV2)));
  HEXLM_CHECK(!cs::Verify(key, kGood, sign_with(cs::kFormatV2, kGood)));

  // Freshness & epoch checks.
  HEXLM_REQUIRE(cs::Parse(kGoodV2, m, why));
  const int64_t now = 1700000060000LL;
  HEXLM_CHECK(cs::CheckFreshness(m, now, 0, why));
  HEXLM_CHECK(cs::CheckFreshness(m, now, 3, why));
  HEXLM_CHECK(!cs::CheckFreshness(m, m.expires_at, 0, why));
  HEXLM_CHECK(!cs::CheckFreshness(m, m.expires_at + 1, 0, why));
  HEXLM_CHECK(!cs::CheckFreshness(m, now, 4, why));
  HEXLM_CHECK(cs::CheckFreshness(m, m.issued_at - cs::kMaxIssuedSkewMs, 0, why));
  HEXLM_CHECK(!cs::CheckFreshness(m, m.issued_at - cs::kMaxIssuedSkewMs - 1, 0, why));

  cs::Manifest v1;
  HEXLM_REQUIRE(cs::Parse(kGood, v1, why));
  HEXLM_CHECK(cs::CheckFreshness(v1, now, 0, why));
  HEXLM_CHECK(!cs::CheckFreshness(v1, now, 1, why));
}

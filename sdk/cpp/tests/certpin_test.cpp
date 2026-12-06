// Certificate pinning: configured pins, SPKI hashes of real certificates, chain verdicts, and
// which responses the pinned transport judges.
#include <initializer_list>
#include <memory>
#include <set>
#include <string>
#include <utility>
#include <vector>

#include "session/certpin.h"
#include "test.h"
#include "util/base64.h"

namespace {

using hexlm::test::Unhex;

// A P-256 leaf for lm.example.com issued by the CA below, and that CA, with the base64 SHA-256
// of each one's SubjectPublicKeyInfo as Go's crypto/x509 computes it.
const char* kLeafHex =
    "308201553081fda003020102020102300a06082a8648ce3d0403023011310f300d0603550403130650696e2043"
    "41301e170d3236303130313030303030305a170d3436303130313030303030305a3019311730150603550403"
    "130e6c6d2e6578616d706c652e636f6d3059301306072a8648ce3d020106082a8648ce3d03010703420004c053"
    "0a92a60766c1341e4a7015aaa1ab9710caebad174afe9dde1a8fd7055ce5ead79230bfb95147a1fcb0ecc54a29"
    "eca487a6c01fb7449a4dca77c661d02cd1a33e303c301f0603551d230418301680141cc4502deb1c76b8dd7d37"
    "1cb72317518ab0b69430190603551d1104123010820e6c6d2e6578616d706c652e636f6d300a06082a8648ce3d"
    "040302034700304402206e0d8f0ba77727185572090ff07e89a3407aa96c66f31909c79921b2a671c5f5022035"
    "9b637e922048df8f46e70e916ec66d41ecf8d2cfcb44d89208139c0964ccd8";
const char* kLeafPin = "cU2Drz/XTntZiA2Wt8fg2Fa5CBs5QSUuTLCHD5+Q168=";
const char* kCaHex =
    "308201523081f9a003020102020101300a06082a8648ce3d0403023011310f300d0603550403130650696e2043"
    "41301e170d3236303130313030303030305a170d3436303130313030303030305a3011310f300d060355040313"
    "0650696e2043413059301306072a8648ce3d020106082a8648ce3d0301070342000454018338edd7fc23e7412a"
    "2edc5171cb034589221233f02c9507c13c60d2cc316939d629768dae38db3089723577398a6e27549c7878b49b"
    "f29a31ead2a842c1a3423040300e0603551d0f0101ff040403020204300f0603551d130101ff040530030101ff"
    "301d0603551d0e041604141cc4502deb1c76b8dd7d371cb72317518ab0b694300a06082a8648ce3d0403020348"
    "003045022100da5aafed4820c5e0a983fc53c7cd03b887fd45c80690714c5b7e52d3605b6b3102204d64542037"
    "22910ac2b18401e3b6f50ada14ddc2c92fe4e6195b6b60d3bbfd5b";
const char* kCaPin = "N/kHXWnp0oID+XpXa9u+hu0ihgwYHG/KOxvHHsVgzlU=";

std::set<std::string> Pins(std::initializer_list<const char*> texts) {
  std::set<std::string> out;
  for (const char* text : texts) {
    std::string hash;
    HEXLM_CHECK(hexlm::ParsePin(text, hash));
    out.insert(hash);
  }
  return out;
}

// Answers every request with the chain it was given.
class ChainTransport final : public hexlm::Transport {
 public:
  std::vector<std::string> chain;
  hexlm::Error Send(std::string_view, std::string_view, std::string_view, std::string_view,
                    const hexlm::Ctx&, hexlm::HttpResponse& out,
                    const hexlm::BodySink&) override {
    out.status = 200;
    out.cert_chain = chain;
    return hexlm::Error{};
  }
};

}

HEXLM_TEST(CertPinsAreBase64OfASha256Hash) {
  std::string hash;
  HEXLM_CHECK(hexlm::ParsePin(kLeafPin, hash) && hash.size() == 32);
  std::string prefixed;
  HEXLM_CHECK(hexlm::ParsePin(std::string("sha256/") + kLeafPin, prefixed) && prefixed == hash);
  std::string padded;
  HEXLM_CHECK(hexlm::ParsePin(std::string("  sha256/") + kLeafPin + "\r\n", padded) &&
              padded == hash);
  for (const std::string bad : {std::string(), std::string("not base64"),
                                hexlm::util::Base64Encode(std::string(20, '\x07')),
                                std::string(kLeafPin).substr(0, 43),
                                std::string("sha1/") + kLeafPin}) {
    HEXLM_CHECK(!hexlm::ParsePin(bad, hash));
  }
}

HEXLM_TEST(SpkiHashesMatchGo) {
  const std::string leaf = Unhex(kLeafHex), ca = Unhex(kCaHex);
  std::string_view spki;
  HEXLM_REQUIRE(hexlm::SpkiOf(leaf, spki));
  HEXLM_CHECK(spki.size() == 91 && static_cast<uint8_t>(spki[0]) == 0x30);
  HEXLM_CHECK(!hexlm::SpkiOf(leaf.substr(0, leaf.size() - 1), spki));
  HEXLM_CHECK(!hexlm::SpkiOf("\x30\x03\x02\x01\x01", spki));

  const char* zero_pin = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=";
  HEXLM_CHECK(hexlm::JudgeChain({leaf, ca}, Pins({zero_pin})) ==
              std::string("sha256/") + kLeafPin);
  HEXLM_CHECK(hexlm::JudgeChain({leaf, ca}, Pins({kLeafPin})) == std::string());
  HEXLM_CHECK(hexlm::JudgeChain({leaf, ca}, Pins({kCaPin})) == std::string());
  HEXLM_CHECK(hexlm::JudgeChain({leaf}, Pins({kCaPin})) == std::string("sha256/") + kLeafPin);
  HEXLM_CHECK(!hexlm::JudgeChain({}, Pins({kCaPin})).has_value());
  HEXLM_CHECK(!hexlm::JudgeChain({"not a certificate", ca}, Pins({kCaPin})).has_value());
}

HEXLM_TEST(PinnedTransportJudgesOnlyTheServer) {
  const std::string leaf = Unhex(kLeafHex), ca = Unhex(kCaHex);
  auto base = std::make_shared<ChainTransport>();
  hexlm::PinnedTransport pinned(base, "https://LM.example.com", Pins({kCaPin}),
                                hexlm::PinMode::kReport);
  const hexlm::Ctx ctx = hexlm::Ctx::WithTimeout(1000);
  hexlm::HttpResponse out;

  base->chain = {leaf};
  HEXLM_CHECK(pinned.Send("POST", "https://dl.example.com/term", "", "", ctx, out).ok());
  HEXLM_CHECK(pinned.ObservedPin().empty());
  HEXLM_CHECK(pinned.Send("POST", "https://lm.example.com/term", "", "", ctx, out).ok());
  HEXLM_CHECK(pinned.ObservedPin() == std::string("sha256/") + kLeafPin);

  // A response without certificates says nothing; a matching connection clears the mismatch.
  base->chain = {};
  HEXLM_CHECK(pinned.Send("HEAD", "https://lm.example.com/term", "", "", ctx, out).ok());
  HEXLM_CHECK(pinned.ObservedPin() == std::string("sha256/") + kLeafPin);
  base->chain = {leaf, ca};
  HEXLM_CHECK(pinned.Send("POST", "https://lm.example.com/xfer/a", "", "", ctx, out).ok());
  HEXLM_CHECK(pinned.ObservedPin().empty());
}

HEXLM_TEST(StrictPinnedTransportAbortsOnMismatchAndAllowsMatchAndPlainHttp) {
  const std::string leaf = Unhex(kLeafHex), ca = Unhex(kCaHex);
  auto base = std::make_shared<ChainTransport>();
  // Default PinMode is strict.
  hexlm::PinnedTransport pinned(base, "https://LM.example.com", Pins({kCaPin}));
  HEXLM_CHECK(pinned.IsStrict());
  const hexlm::Ctx ctx = hexlm::Ctx::WithTimeout(1000);
  hexlm::HttpResponse out;

  // Mismatch on another origin is not blocked.
  base->chain = {leaf};
  HEXLM_CHECK(pinned.Send("GET", "https://dl.example.com/pkg.bin", "", "", ctx, out).ok());

  // Mismatch on the server origin fails with kPinMismatch.
  const hexlm::Error mismatch = pinned.Send("POST", "https://lm.example.com/term", "", "", ctx, out);
  HEXLM_CHECK(mismatch.code == hexlm::ErrorCode::kPinMismatch);

  // Unreadable leaf certificate also fails closed in strict mode.
  base->chain = {"not a cert"};
  HEXLM_CHECK(pinned.Send("POST", "https://lm.example.com/term", "", "", ctx, out).code ==
              hexlm::ErrorCode::kPinMismatch);

  // Plain HTTP (no cert_chain) passes unaffected.
  base->chain = {};
  HEXLM_CHECK(pinned.Send("POST", "https://lm.example.com/term", "", "", ctx, out).ok());

  // Matching chain passes.
  base->chain = {leaf, ca};
  HEXLM_CHECK(pinned.Send("POST", "https://lm.example.com/term", "", "", ctx, out).ok());
  HEXLM_CHECK(pinned.ObservedPin().empty());
}

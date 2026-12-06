#include "session/certpin.h"

#include <cctype>
#include <cstdint>
#include <utility>

#include "crypto/primitives.h"
#include "util/base64.h"

namespace hexlm {

namespace {

constexpr uint8_t kDerSequence = 0x30;
constexpr uint8_t kDerVersionTag = 0xA0;  // [0] EXPLICIT, the TBSCertificate version.

// One DER element: its tag, its whole encoding, and its contents.
struct DerElement {
  uint8_t tag = 0;
  std::string_view whole;
  std::string_view contents;
};

// Takes one element off the front of in. Certificates use single-byte tags and lengths that
// fit four bytes; anything else is not a certificate this SDK can judge.
bool ReadDer(std::string_view& in, DerElement& out) {
  if (in.size() < 2) return false;
  const uint8_t tag = static_cast<uint8_t>(in[0]);
  if ((tag & 0x1f) == 0x1f) return false;
  size_t length = static_cast<uint8_t>(in[1]);
  size_t header = 2;
  if (length & 0x80) {
    const size_t bytes = length & 0x7f;
    if (bytes == 0 || bytes > 4 || in.size() < header + bytes) return false;
    length = 0;
    for (size_t i = 0; i < bytes; i++) {
      length = (length << 8) | static_cast<uint8_t>(in[header + i]);
    }
    header += bytes;
  }
  if (in.size() - header < length) return false;
  out.tag = tag;
  out.whole = in.substr(0, header + length);
  out.contents = in.substr(header, length);
  in.remove_prefix(header + length);
  return true;
}

}

std::string OriginOf(std::string_view url) {
  const size_t scheme = url.find("://");
  if (scheme == std::string_view::npos) return std::string();
  const size_t end = url.find_first_of("/?#", scheme + 3);
  std::string origin(url.substr(0, end));
  for (char& c : origin) c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
  return origin;
}

bool ParsePin(std::string_view text, std::string& hash) {
  while (!text.empty() && std::isspace(static_cast<unsigned char>(text.front()))) {
    text.remove_prefix(1);
  }
  while (!text.empty() && std::isspace(static_cast<unsigned char>(text.back()))) {
    text.remove_suffix(1);
  }
  if (text.substr(0, kPinPrefix.size()) == kPinPrefix) text.remove_prefix(kPinPrefix.size());
  std::string raw;
  if (!util::Base64Decode(std::string(text), raw) || raw.size() != crypto::kSha256Size) {
    return false;
  }
  hash = std::move(raw);
  return true;
}

bool SpkiOf(std::string_view certificate, std::string_view& spki) {
  DerElement cert, tbs, field;
  if (!ReadDer(certificate, cert) || cert.tag != kDerSequence) return false;
  std::string_view body = cert.contents;
  if (!ReadDer(body, tbs) || tbs.tag != kDerSequence) return false;
  std::string_view fields = tbs.contents;
  if (!ReadDer(fields, field)) return false;
  if (field.tag == kDerVersionTag && !ReadDer(fields, field)) return false;
  // field is the serial number; the signature algorithm, issuer, validity and subject follow.
  for (int i = 0; i < 4; i++) {
    if (!ReadDer(fields, field)) return false;
  }
  if (!ReadDer(fields, field) || field.tag != kDerSequence) return false;
  spki = field.whole;
  return true;
}

std::optional<std::string> JudgeChain(const std::vector<std::string>& chain,
                                      const std::set<std::string>& pins) {
  std::string leaf;
  for (size_t i = 0; i < chain.size(); i++) {
    std::string_view spki;
    std::string hash;
    if (!SpkiOf(chain[i], spki) || !crypto::Sha256(spki, hash)) {
      // Without the leaf's key there is nothing to report; an unreadable link just never matches.
      if (i == 0) return std::nullopt;
      continue;
    }
    if (pins.count(hash)) return std::string();
    if (i == 0) leaf = std::string(kPinPrefix) + util::Base64Encode(hash);
  }
  if (leaf.empty()) return std::nullopt;
  return leaf;
}

PinnedTransport::PinnedTransport(std::shared_ptr<Transport> base, std::string_view server_url,
                                 std::set<std::string> pins, PinMode mode)
    : base_(std::move(base)),
      origin_(OriginOf(server_url)),
      pins_(std::move(pins)),
      mode_(mode) {}

Error PinnedTransport::Send(std::string_view method, std::string_view url,
                            std::string_view content_type, std::string_view body, const Ctx& ctx,
                            HttpResponse& out, const BodySink& sink) {
  Error err = base_->Send(method, url, content_type, body, ctx, out, sink);
  if (!err.ok() || out.cert_chain.empty() || OriginOf(url) != origin_) return err;
  const std::optional<std::string> verdict = JudgeChain(out.cert_chain, pins_);
  if (verdict) {
    std::lock_guard<std::mutex> lock(mu_);
    observed_ = *verdict;
  }
  if (mode_ == PinMode::kStrict && (!verdict || !verdict->empty())) {
    return Error::Of(ErrorCode::kPinMismatch, "server certificate chain matched no configured pin");
  }
  return err;
}

std::string PinnedTransport::ObservedPin() const {
  std::lock_guard<std::mutex> lock(mu_);
  return observed_;
}

}

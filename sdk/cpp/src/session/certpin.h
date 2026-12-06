#pragma once

/// @file certpin.h
/// @brief Certificate pinning: the server's certificate chain is checked against SHA-256
/// hashes of SubjectPublicKeyInfo. In strict mode (the default when pins are configured), a
/// mismatch aborts the request with ErrorCode::kPinMismatch; in report mode, the leaf's pin is
/// reported with the next first authentication and the server decides.

#include <memory>
#include <mutex>
#include <optional>
#include <set>
#include <string>
#include <string_view>
#include <vector>

#include "session/transport.h"

namespace hexlm {

/// Names the hash of a pin. Configured pins may carry it; reported pins always do.
inline constexpr std::string_view kPinPrefix = "sha256/";

/// How a certificate pin mismatch is handled.
enum class PinMode {
  kStrict,  ///< Abort mismatched TLS connections to server_url before transmitting frames.
  kReport,  ///< Legacy report-only mode: record leaf pin for the next FirstAuth.
};

/// Returns scheme://authority of a URL, lowercased, or empty if no scheme separator exists.
std::string OriginOf(std::string_view url);

/// Reads one configured pin, standard base64 of a 32-byte hash with or without "sha256/", into
/// the raw hash. Returns false for anything else.
bool ParsePin(std::string_view text, std::string& hash);

/// Finds the DER SubjectPublicKeyInfo inside a DER X.509 certificate. spki points into
/// certificate. Returns false when certificate is not one.
bool SpkiOf(std::string_view certificate, std::string_view& spki);

/// Judges one connection's certificates (DER, leaf first): empty when the SPKI hash of any of
/// them is in pins (raw hashes), else the leaf's pin as reported, "sha256/" and base64.
/// nullopt when there is no leaf to judge.
std::optional<std::string> JudgeChain(const std::vector<std::string>& chain,
                                      const std::set<std::string>& pins);

/// Wraps a transport and judges each https response that comes from the server's origin.
/// Requests to other origins, such as transfer hosts, are passed through unjudged.
/// Thread-safe.
class PinnedTransport final : public Transport {
 public:
  /// server_url is the configured address without a trailing slash; pins are raw hashes and
  /// must not be empty. base must fill HttpResponse::cert_chain for https.
  PinnedTransport(std::shared_ptr<Transport> base, std::string_view server_url,
                  std::set<std::string> pins, PinMode mode = PinMode::kStrict);

  Error Send(std::string_view method, std::string_view url, std::string_view content_type,
             std::string_view body, const Ctx& ctx, HttpResponse& out,
             const BodySink& sink = nullptr) override;

  /// What the next first authentication reports: the leaf's pin when the last judged
  /// connection matched no pin, else empty.
  std::string ObservedPin() const;

  PinMode mode() const { return mode_; }
  bool IsStrict() const { return mode_ == PinMode::kStrict; }

 private:
  const std::shared_ptr<Transport> base_;
  const std::string origin_;
  const std::set<std::string> pins_;
  const PinMode mode_;
  mutable std::mutex mu_;
  std::string observed_;  // Guarded by mu_.
};

}

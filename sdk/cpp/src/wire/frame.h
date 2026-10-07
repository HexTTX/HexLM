#pragma once

/// @file frame.h
/// @brief Fixed headers of terminal frames and the ranges of response status codes: the
/// client half of the Go SDK's termwire.
///
/// A frame is a 70-byte header followed by the payload. The first 38 header bytes are the
/// signed bytes every MAC, signature and associated data covers; a 32-byte signature follows.

#include <array>
#include <cstddef>
#include <cstdint>
#include <string>
#include <string_view>

#include "pb/term_pb.h"

namespace hexlm::wire {

inline constexpr size_t kHeaderSize = 70;
inline constexpr size_t kSignedHeaderSize = 38;
/// Length of the header nonce and of the inner nonce.
inline constexpr size_t kNonceSize = 16;
inline constexpr size_t kSignatureSize = 32;
/// The only frame format this code speaks.
inline constexpr uint8_t kVersion = 1;
/// Opens every frame; compared as bytes.
inline constexpr std::string_view kMagic = "HLMX";

/// Request flag bits; bit 0 is the lowest. BOOT alone is first authentication, BOOT with REIS
/// a reissue, PING a heartbeat, none of them a daily request. COMP marks a zlib-compressed
/// daily plaintext; this SDK never sets it.
inline constexpr uint8_t kFlagBoot = 1 << 0;
inline constexpr uint8_t kFlagComp = 1 << 1;
inline constexpr uint8_t kFlagReis = 1 << 2;
inline constexpr uint8_t kFlagPing = 1 << 3;

using Nonce = std::array<uint8_t, kNonceSize>;
using Signature = std::array<uint8_t, kSignatureSize>;

struct RequestHeader {
  uint8_t flag = 0;
  uint64_t timestamp = 0;  ///< Unix milliseconds.
  Nonce nonce{};
  uint64_t seq = 0;
  Signature signature{};

  /// The 38 header bytes before the signature.
  std::string SignedBytes() const;
};

/// Joins a request header and its payload into one frame.
std::string EncodeRequest(const RequestHeader& header, std::string_view payload);

struct ResponseHeader {
  uint8_t status = 0;  ///< A pb::Status value; codes this build does not name stay as sent.
  Nonce nonce_echo{};
  uint64_t srv_time = 0;  ///< Unix milliseconds.
  uint64_t seq = 0;
  Signature signature{};

  /// The 38 header bytes before the signature.
  std::string SignedBytes() const;
};

enum class ParseResult {
  kOk = 0,
  kNotFrame,  ///< Shorter than a header, or without the magic.
  kVersion,   ///< A frame version this code does not speak.
};

/// Reads a response frame before any signature check. On kOk, payload views frame and is valid
/// as long as frame is.
ParseResult ParseResponse(std::string_view frame, ResponseHeader& header,
                          std::string_view& payload);

/// The associated data of both bootstrap paths: the 38 signed request header bytes, then the
/// software ID and the version ID, each preceded by its byte length as 2 bytes big-endian, so
/// "ab"+"c" and "a"+"bc" never authenticate as the same bytes. Fails for an ID longer than
/// 65535 bytes.
bool BootAad(std::string_view signed_header, std::string_view software_id,
             std::string_view version_id, std::string& out);

/// The range a status code falls in. A client meeting a code it does not know handles it as
/// the generic failure of its range; the reserved 80-254 count as internal errors.
enum class Category {
  kSuccess = 0,
  kFrameProtocol,  ///< 1-19
  kAuthSession,    ///< 20-39
  kBizLogic,       ///< 40-59
  kRateRisk,       ///< 60-79
  kInternalError,  ///< 80-255
};

Category CategoryOf(pb::Status status);

}

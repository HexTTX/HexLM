#pragma once

/// @file codesign.h
/// @brief The signed manifest of one build's package, read and checked the way the Go SDK's
/// codesign package does: the owner signs it with the line's code signing key, the server checks
/// it before offering the build, and the terminal verifies it before installing.

#include <cstdint>
#include <string>
#include <string_view>

namespace hexlm::codesign {

/// Names this manifest layout; a later layout gets a new name rather than new fields.
inline constexpr std::string_view kFormat = "hexlm-manifest-1";
inline constexpr size_t kMaxManifestBytes = 4 << 10;
inline constexpr size_t kMaxUrlChars = 500;
inline constexpr int64_t kMaxVersionCode = 2147483647;

struct Manifest {
  std::string format;
  std::string software_id;  ///< With or without the hyphens of the stored form.
  std::string version_id;
  std::string version_number;
  int64_t version_code = 0;
  std::string platform;
  std::string download_url;
  int64_t size_bytes = 0;
  std::string sha256;  ///< Lowercase hex SHA-256 of the package.
  int64_t min_version_code = 0;  ///< Lowest version code the package installs over; 0 any.
};

/// Reads a manifest and checks every field on its own: at most 4 KiB of UTF-8, one JSON object
/// of exactly this format's fields with the right types, and every field holding a value a build
/// can have. Whether it matches a given build is for the caller to compare. On failure, why names
/// the problem.
bool Parse(std::string_view raw, Manifest& out, std::string& why);

/// Whether sig is the signature of the 32-byte Ed25519 key over "hexlm-manifest-1\0" + raw. The
/// prefix keeps a signature the same key made for anything else from passing as a manifest's.
bool Verify(std::string_view key, std::string_view raw, std::string_view sig);

/// Reads a code signing public key written as strict standard base64 of 32 bytes; surrounding
/// whitespace is ignored.
bool ParsePublicKey(std::string_view encoded, std::string& key);

/// Whether two IDs are the same, either written with or without the hyphens of the stored form.
bool SameId(std::string_view a, std::string_view b);

/// Complete http and https addresses only, at most max_chars characters, without whitespace,
/// control characters or user information. Anything a client would run rather than fetch, such
/// as javascript: or data:, is refused.
bool ValidUrl(std::string_view raw, size_t max_chars);

}

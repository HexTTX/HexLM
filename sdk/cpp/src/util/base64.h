#pragma once

/// @file base64.h
/// @brief Standard padded base64 (RFC 4648 section 4), as Protobuf JSON writes bytes and as
/// version public key strings carry their keys.

#include <string>

namespace hexlm::util {

std::string Base64Encode(const std::string& raw);
/// Rejects other alphabets, missing padding and non-zero trailing bits, as Go's strict decoder
/// does. raw is left unchanged on failure.
bool Base64Decode(const std::string& text, std::string& raw);

}

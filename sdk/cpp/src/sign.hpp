#pragma once

#include <cstddef>
#include <cstdint>
#include <vector>
#include <string>

namespace hexmlm {

std::string blake3_hex(const std::string& input);
std::vector<uint8_t> blake3_derive_key(const std::vector<uint8_t>& input, const std::string& context, size_t output_len);
std::string calculate_request_sign(const std::string& path,
                                   const std::string& body,
                                   const std::string& timestamp,
                                   const std::string& nonce,
                                   const std::string& sign_key);
bool mode_requires_sign(const std::string& encryption_mode);
std::string hmac_sha256_hex(const std::string& key, const std::string& message);
std::string hmac_sha256_hex(const std::string& key, const std::string& message);

} // namespace hexmlm

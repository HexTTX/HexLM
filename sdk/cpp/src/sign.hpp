#pragma once

#include <string>

namespace hexmlm {

std::string blake3_hex(const std::string& input);
std::string calculate_request_sign(const std::string& path,
                                   const std::string& body,
                                   const std::string& timestamp,
                                   const std::string& nonce,
                                   const std::string& sign_key);
bool mode_requires_sign(const std::string& encryption_mode);

} // namespace hexmlm

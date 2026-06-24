#pragma once

#include <string>

namespace hexmlm {

bool is_lightweight_mode(const std::string& encryption_mode);
bool validate_lightweight_version_key(const std::string& version_key, std::string* error);
bool lightweight_encrypt_base64(const std::string& plaintext, const std::string& version_key, std::string* output, std::string* error);
bool lightweight_encrypt_base64_with_nonce(const std::string& plaintext,
                                           const std::string& version_key,
                                           const std::string& nonce,
                                           std::string* output,
                                           std::string* error);
bool lightweight_decrypt_base64(const std::string& encrypted_base64, const std::string& version_key, std::string* output, std::string* error);

} // namespace hexmlm

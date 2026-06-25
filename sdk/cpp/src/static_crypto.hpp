#pragma once

#include <string>
#include <vector>

namespace hexmlm {

bool is_static_mode(const std::string& encryption_mode);
bool validate_static_consult_key(const std::string& consult_key, std::string* error);
bool static_encrypt_base64(const std::string& plaintext,
                           const std::string& peer_public_key_base64,
                           const std::string& app_id,
                           const std::string& timestamp,
                           std::string* output,
                           std::vector<uint8_t>* private_key,
                           std::string* error);
bool static_encrypt_base64_with_private_key_and_nonce(const std::string& plaintext,
                                                      const std::string& peer_public_key_base64,
                                                      const std::vector<uint8_t>& private_key,
                                                      const std::vector<uint8_t>& nonce,
                                                      const std::string& app_id,
                                                      const std::string& timestamp,
                                                      std::string* output,
                                                      std::string* error);
bool static_decrypt_base64_with_private_key(const std::string& encrypted_base64,
                                            const std::vector<uint8_t>& private_key,
                                            const std::string& app_id,
                                            const std::string& timestamp,
                                            std::string* output,
                                            std::string* error);
bool static_public_key_base64_from_private_key_for_test(const std::vector<uint8_t>& private_key, std::string* output, std::string* error);

} // namespace hexmlm

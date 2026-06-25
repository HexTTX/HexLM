#pragma once

#include <string>
#include <vector>

namespace hexmlm {

bool is_dynamic_mode(const std::string& encryption_mode);
bool validate_dynamic_consult_key(const std::string& consult_key, std::string* error);
bool dynamic_encrypt_base64_with_private_key_and_nonce(const std::string& plaintext,
                                                       const std::string& peer_public_key_base64,
                                                       const std::vector<uint8_t>& private_key,
                                                       const std::vector<uint8_t>& nonce,
                                                       const std::string& app_id,
                                                       const std::string& timestamp,
                                                       std::string* output,
                                                       std::string* error);
bool dynamic_encrypt_base64(const std::string& plaintext,
                            const std::string& peer_public_key_base64,
                            const std::string& app_id,
                            const std::string& timestamp,
                            std::string* output,
                            std::vector<uint8_t>* private_key,
                            std::string* error);
bool dynamic_shared_secret_from_private_key_and_peer_key(const std::vector<uint8_t>& private_key,
                                                         const std::string& peer_public_key_base64,
                                                         std::vector<uint8_t>* shared_secret,
                                                         std::string* error);
bool dynamic_encrypt_reuse_base64(const std::string& plaintext,
                                  const std::vector<uint8_t>& shared_secret,
                                  const std::string& app_id,
                                  const std::string& timestamp,
                                  std::string* output,
                                  std::string* error);
bool dynamic_decrypt_base64_with_private_key(const std::string& encrypted_base64,
                                             const std::vector<uint8_t>& private_key,
                                             const std::string& app_id,
                                             const std::string& timestamp,
                                             std::string* output,
                                             std::string* error);
bool dynamic_decrypt_reuse_base64_with_shared_secret(const std::string& encrypted_base64,
                                                     const std::vector<uint8_t>& shared_secret,
                                                     const std::string& app_id,
                                                     const std::string& timestamp,
                                                     std::string* output,
                                                     std::string* error);

} // namespace hexmlm

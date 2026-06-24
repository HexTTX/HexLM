#include "lightweight_crypto.hpp"

#include "nonce.hpp"
#include "sign.hpp"

#include <cstdint>
#include <random>
#include <string>
#include <vector>

namespace hexmlm {

namespace {

constexpr char BASE64_ALPHABET[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
constexpr const char* LIGHTWEIGHT_CONTEXT = "HEXLM-LIGHTWEIGHT-XOR";

std::string base64_encode(const std::vector<uint8_t>& input) {
    std::string output;
    output.reserve(((input.size() + 2) / 3) * 4);
    for (size_t i = 0; i < input.size(); i += 3) {
        const uint32_t b0 = input[i];
        const uint32_t b1 = i + 1 < input.size() ? input[i + 1] : 0;
        const uint32_t b2 = i + 2 < input.size() ? input[i + 2] : 0;
        const uint32_t value = (b0 << 16) | (b1 << 8) | b2;

        output.push_back(BASE64_ALPHABET[(value >> 18) & 0x3f]);
        output.push_back(BASE64_ALPHABET[(value >> 12) & 0x3f]);
        output.push_back(i + 1 < input.size() ? BASE64_ALPHABET[(value >> 6) & 0x3f] : '=');
        output.push_back(i + 2 < input.size() ? BASE64_ALPHABET[value & 0x3f] : '=');
    }
    return output;
}

int base64_value(char c) {
    if (c >= 'A' && c <= 'Z') return c - 'A';
    if (c >= 'a' && c <= 'z') return c - 'a' + 26;
    if (c >= '0' && c <= '9') return c - '0' + 52;
    if (c == '+') return 62;
    if (c == '/') return 63;
    return -1;
}

bool base64_decode(const std::string& input, std::vector<uint8_t>* output) {
    if (output == nullptr) {
        return false;
    }
    output->clear();

    int value = 0;
    int bits = -8;
    for (char c : input) {
        if (c == '=' || c == '\r' || c == '\n' || c == ' ' || c == '\t') {
            if (c == '=') {
                break;
            }
            continue;
        }
        const int decoded = base64_value(c);
        if (decoded < 0) {
            return false;
        }
        value = (value << 6) | decoded;
        bits += 6;
        if (bits >= 0) {
            output->push_back(static_cast<uint8_t>((value >> bits) & 0xff));
            bits -= 8;
        }
    }
    return true;
}

std::vector<uint8_t> random_nonce() {
    std::vector<uint8_t> nonce(16);
    std::random_device device;
    for (uint8_t& byte : nonce) {
        byte = static_cast<uint8_t>(device());
    }
    return nonce;
}

bool decode_version_key(const std::string& version_key, std::vector<uint8_t>* key_bytes, std::string* error) {
    if (version_key.empty()) {
        if (error != nullptr) *error = "lightweight version key is required";
        return false;
    }
    if (!base64_decode(version_key, key_bytes)) {
        if (error != nullptr) *error = "lightweight version key is not valid base64";
        return false;
    }
    if (key_bytes == nullptr || key_bytes->size() < 16) {
        if (error != nullptr) *error = "lightweight version key must decode to at least 16 bytes";
        return false;
    }
    return true;
}

std::vector<uint8_t> derive_stream(const std::vector<uint8_t>& key_bytes, const std::vector<uint8_t>& nonce, size_t length) {
    std::vector<uint8_t> material;
    material.reserve(16 + nonce.size());
    material.insert(material.end(), key_bytes.begin(), key_bytes.begin() + 16);
    material.insert(material.end(), nonce.begin(), nonce.end());
    return blake3_derive_key(material, LIGHTWEIGHT_CONTEXT, length);
}

bool crypt_base64_with_nonce(const std::string& plaintext,
                             const std::string& version_key,
                             const std::vector<uint8_t>& nonce,
                             std::string* output,
                             std::string* error) {
    if (nonce.size() != 16) {
        if (error != nullptr) *error = "lightweight nonce must be 16 bytes";
        return false;
    }

    std::vector<uint8_t> key_bytes;
    if (!decode_version_key(version_key, &key_bytes, error)) {
        return false;
    }

    const auto stream = derive_stream(key_bytes, nonce, plaintext.size());
    std::vector<uint8_t> payload;
    payload.reserve(16 + plaintext.size());
    payload.insert(payload.end(), nonce.begin(), nonce.end());
    for (size_t i = 0; i < plaintext.size(); ++i) {
        payload.push_back(static_cast<uint8_t>(plaintext[i]) ^ stream[i]);
    }

    if (output != nullptr) {
        *output = base64_encode(payload);
    }
    if (error != nullptr) {
        error->clear();
    }
    return true;
}

} // namespace

bool is_lightweight_mode(const std::string& encryption_mode) {
    return encryption_mode == "lightweight";
}

bool validate_lightweight_version_key(const std::string& version_key, std::string* error) {
    std::vector<uint8_t> key_bytes;
    return decode_version_key(version_key, &key_bytes, error);
}

bool lightweight_encrypt_base64(const std::string& plaintext, const std::string& version_key, std::string* output, std::string* error) {
    return crypt_base64_with_nonce(plaintext, version_key, random_nonce(), output, error);
}

bool lightweight_encrypt_base64_with_nonce(const std::string& plaintext,
                                           const std::string& version_key,
                                           const std::string& nonce,
                                           std::string* output,
                                           std::string* error) {
    return crypt_base64_with_nonce(plaintext, version_key, std::vector<uint8_t>(nonce.begin(), nonce.end()), output, error);
}

bool lightweight_decrypt_base64(const std::string& encrypted_base64, const std::string& version_key, std::string* output, std::string* error) {
    std::vector<uint8_t> key_bytes;
    if (!decode_version_key(version_key, &key_bytes, error)) {
        return false;
    }

    std::vector<uint8_t> payload;
    if (!base64_decode(encrypted_base64, &payload)) {
        if (error != nullptr) *error = "lightweight ciphertext is not valid base64";
        return false;
    }
    if (payload.size() < 16) {
        if (error != nullptr) *error = "lightweight ciphertext is shorter than nonce";
        return false;
    }

    const std::vector<uint8_t> nonce(payload.begin(), payload.begin() + 16);
    const size_t ciphertext_len = payload.size() - 16;
    const auto stream = derive_stream(key_bytes, nonce, ciphertext_len);

    std::string plaintext;
    plaintext.resize(ciphertext_len);
    for (size_t i = 0; i < ciphertext_len; ++i) {
        plaintext[i] = static_cast<char>(payload[16 + i] ^ stream[i]);
    }

    if (output != nullptr) {
        *output = plaintext;
    }
    if (error != nullptr) {
        error->clear();
    }
    return true;
}

} // namespace hexmlm

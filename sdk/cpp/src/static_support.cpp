#include "static_crypto.hpp"

#include <cstdint>
#include <string>
#include <vector>

namespace hexmlm {

namespace {

constexpr size_t X25519_SIZE = 32;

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

} // namespace

bool is_static_mode(const std::string& encryption_mode) {
    return encryption_mode == "static";
}

bool validate_static_consult_key(const std::string& consult_key, std::string* error) {
    if (consult_key.empty()) {
        if (error != nullptr) *error = "static consult key is required";
        return false;
    }

    std::vector<uint8_t> decoded;
    if (!base64_decode(consult_key, &decoded)) {
        if (error != nullptr) *error = "static consult key is not valid base64";
        return false;
    }
    if (decoded.size() != X25519_SIZE) {
        if (error != nullptr) *error = "static consult key must decode to 32 bytes";
        return false;
    }

    if (error != nullptr) {
        error->clear();
    }
    return true;
}

} // namespace hexmlm

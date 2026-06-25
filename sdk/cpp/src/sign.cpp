#include "sign.hpp"

#include <array>
#include <cstdint>
#include <iomanip>
#include <sstream>
#include <string>
#include <vector>

namespace hexmlm {

namespace {

constexpr uint32_t IV[8] = {
    0x6A09E667, 0xBB67AE85, 0x3C6EF372, 0xA54FF53A,
    0x510E527F, 0x9B05688C, 0x1F83D9AB, 0x5BE0CD19,
};

constexpr uint8_t MSG_PERMUTATION[16] = {
    2, 6, 3, 10, 7, 0, 4, 13, 1, 11, 12, 5, 9, 14, 15, 8,
};

constexpr uint32_t CHUNK_START = 1u << 0;
constexpr uint32_t CHUNK_END = 1u << 1;
constexpr uint32_t PARENT = 1u << 2;
constexpr uint32_t ROOT = 1u << 3;
constexpr uint32_t KEYED_HASH = 1u << 4;
constexpr uint32_t DERIVE_KEY_CONTEXT = 1u << 5;
constexpr uint32_t DERIVE_KEY_MATERIAL = 1u << 6;

uint32_t rotr32(uint32_t value, uint32_t bits) {
    return (value >> bits) | (value << (32 - bits));
}

uint32_t load32(const uint8_t* input) {
    return static_cast<uint32_t>(input[0]) |
           (static_cast<uint32_t>(input[1]) << 8) |
           (static_cast<uint32_t>(input[2]) << 16) |
           (static_cast<uint32_t>(input[3]) << 24);
}

void store32(uint8_t* output, uint32_t value) {
    output[0] = static_cast<uint8_t>(value);
    output[1] = static_cast<uint8_t>(value >> 8);
    output[2] = static_cast<uint8_t>(value >> 16);
    output[3] = static_cast<uint8_t>(value >> 24);
}

void g(uint32_t state[16], size_t a, size_t b, size_t c, size_t d, uint32_t mx, uint32_t my) {
    state[a] = state[a] + state[b] + mx;
    state[d] = rotr32(state[d] ^ state[a], 16);
    state[c] = state[c] + state[d];
    state[b] = rotr32(state[b] ^ state[c], 12);
    state[a] = state[a] + state[b] + my;
    state[d] = rotr32(state[d] ^ state[a], 8);
    state[c] = state[c] + state[d];
    state[b] = rotr32(state[b] ^ state[c], 7);
}

void round(uint32_t state[16], const uint32_t m[16]) {
    g(state, 0, 4, 8, 12, m[0], m[1]);
    g(state, 1, 5, 9, 13, m[2], m[3]);
    g(state, 2, 6, 10, 14, m[4], m[5]);
    g(state, 3, 7, 11, 15, m[6], m[7]);
    g(state, 0, 5, 10, 15, m[8], m[9]);
    g(state, 1, 6, 11, 12, m[10], m[11]);
    g(state, 2, 7, 8, 13, m[12], m[13]);
    g(state, 3, 4, 9, 14, m[14], m[15]);
}

void permute(uint32_t m[16]) {
    uint32_t original[16]{};
    for (size_t i = 0; i < 16; ++i) {
        original[i] = m[i];
    }
    for (size_t i = 0; i < 16; ++i) {
        m[i] = original[MSG_PERMUTATION[i]];
    }
}

std::array<uint32_t, 16> compress(const uint32_t cv[8],
                                  const uint8_t block[64],
                                  uint64_t counter,
                                  uint32_t block_len,
                                  uint32_t flags) {
    uint32_t block_words[16]{};
    for (size_t i = 0; i < 16; ++i) {
        block_words[i] = load32(block + i * 4);
    }

    uint32_t state[16] = {
        cv[0], cv[1], cv[2], cv[3], cv[4], cv[5], cv[6], cv[7],
        IV[0], IV[1], IV[2], IV[3],
        static_cast<uint32_t>(counter),
        static_cast<uint32_t>(counter >> 32),
        block_len,
        flags,
    };

    round(state, block_words);
    for (int i = 0; i < 6; ++i) {
        permute(block_words);
        round(state, block_words);
    }

    std::array<uint32_t, 16> output{};
    for (size_t i = 0; i < 8; ++i) {
        output[i] = state[i] ^ state[i + 8];
        output[i + 8] = state[i + 8] ^ cv[i];
    }
    return output;
}

std::string to_hex(const uint8_t bytes[32]) {
    std::ostringstream out;
    out << std::hex << std::setfill('0');
    for (size_t i = 0; i < 32; ++i) {
        out << std::setw(2) << static_cast<int>(bytes[i]);
    }
    return out.str();
}

void hash_bytes(const uint8_t* input, size_t input_size, const uint32_t key[8], uint32_t flags, uint32_t out_words[16]) {
    uint32_t cv[8] = {
        key[0], key[1], key[2], key[3], key[4], key[5], key[6], key[7],
    };

    size_t offset = 0;
    bool first_block = true;
    while (offset < input_size || first_block) {
        const size_t remaining = input_size - offset;
        const size_t block_size = remaining >= 64 ? 64 : remaining;
        const bool last_block = offset + block_size >= input_size;

        uint8_t block[64]{};
        if (block_size > 0) {
            for (size_t i = 0; i < block_size; ++i) {
                block[i] = input[offset + i];
            }
        }

        uint32_t block_flags = flags;
        if (first_block) {
            block_flags |= CHUNK_START;
        }
        if (last_block) {
            block_flags |= CHUNK_END | ROOT;
        }

        const auto output = compress(cv, block, 0, static_cast<uint32_t>(block_size), block_flags);
        if (last_block) {
            for (size_t i = 0; i < 16; ++i) {
                out_words[i] = output[i];
            }
            return;
        }

        for (size_t i = 0; i < 8; ++i) {
            cv[i] = output[i];
        }
        offset += block_size;
        first_block = false;
    }
}

void output_words_to_bytes(const uint32_t words[16], uint8_t* output) {
    for (size_t i = 0; i < 16; ++i) {
        store32(output + i * 4, words[i]);
    }
}

} // namespace

std::string blake3_hex(const std::string& input) {
    const uint32_t key[8] = {
        IV[0], IV[1], IV[2], IV[3], IV[4], IV[5], IV[6], IV[7],
    };
    uint32_t output_words[16]{};
    hash_bytes(reinterpret_cast<const uint8_t*>(input.data()), input.size(), key, 0, output_words);
    uint8_t digest[32]{};
    for (size_t i = 0; i < 8; ++i) {
        store32(digest + i * 4, output_words[i]);
    }
    return to_hex(digest);
}

std::vector<uint8_t> blake3_derive_key(const std::vector<uint8_t>& input, const std::string& context, size_t output_len) {
    const uint32_t iv_key[8] = {
        IV[0], IV[1], IV[2], IV[3], IV[4], IV[5], IV[6], IV[7],
    };

    uint32_t context_words[16]{};
    hash_bytes(reinterpret_cast<const uint8_t*>(context.data()), context.size(), iv_key, DERIVE_KEY_CONTEXT, context_words);

    uint32_t context_key[8]{};
    for (size_t i = 0; i < 8; ++i) {
        context_key[i] = context_words[i];
    }

    std::vector<uint8_t> output(output_len);
    uint8_t block[64]{};
    const size_t block_size = input.size() < 64 ? input.size() : 64;
    for (size_t i = 0; i < block_size; ++i) {
        block[i] = input[i];
    }

    size_t written = 0;
    uint64_t counter = 0;
    const uint32_t flags = DERIVE_KEY_MATERIAL | CHUNK_START | CHUNK_END | ROOT;
    while (written < output_len) {
        const auto block_words = compress(context_key, block, counter, static_cast<uint32_t>(block_size), flags);
        uint8_t block_bytes[64]{};
        for (size_t i = 0; i < 16; ++i) {
            store32(block_bytes + i * 4, block_words[i]);
        }
        const size_t copy_len = (output_len - written) < 64 ? (output_len - written) : 64;
        for (size_t i = 0; i < copy_len; ++i) {
            output[written + i] = block_bytes[i];
        }
        written += copy_len;
        ++counter;
    }
    return output;
}

std::string calculate_request_sign(const std::string& path,
                                   const std::string& body,
                                   const std::string& timestamp,
                                   const std::string& nonce,
                                   const std::string& sign_key) {
    return blake3_hex(path + body + timestamp + nonce + sign_key);
}

#if defined(_WIN32)
#include <windows.h>
#include <bcrypt.h>
#endif

std::string hmac_sha256_hex(const std::string& key, const std::string& message) {
#if !defined(_WIN32)
    return "";
#else
    // Use BCryptHash (Win8+) directly for SHA256, then do HMAC padding manually
    BCRYPT_ALG_HANDLE alg = nullptr;
    if (BCryptOpenAlgorithmProvider(&alg, BCRYPT_SHA256_ALGORITHM, nullptr, 0) < 0) return "";
    DWORD len = 0;
    BCryptGetProperty(alg, BCRYPT_HASH_LENGTH, (PUCHAR)&len, sizeof(len), &len, 0);

    auto sha = [&](const std::vector<uint8_t>& d, std::vector<uint8_t>& out) -> bool {
        return BCryptHash(alg, nullptr, 0, (PUCHAR)d.data(), (ULONG)d.size(), out.data(), (ULONG)out.size()) >= 0;
    };
    // Key preparation
    std::vector<uint8_t> k(64, 0);
    if (key.size() > 64) {
        std::vector<uint8_t> hk(len);
        if (!sha(std::vector<uint8_t>(key.begin(), key.end()), hk)) { BCryptCloseAlgorithmProvider(alg, 0); return ""; }
        memcpy(k.data(), hk.data(), hk.size());
    } else {
        memcpy(k.data(), key.data(), key.size());
    }
    std::vector<uint8_t> ipad(64), opad(64), ihash(len), ohash(len);
    for (int i = 0; i < 64; i++) { ipad[i] = k[i] ^ 0x36; opad[i] = k[i] ^ 0x5c; }
    std::vector<uint8_t> inner_input = ipad;
    inner_input.insert(inner_input.end(), message.begin(), message.end());
    if (!sha(inner_input, ihash)) { BCryptCloseAlgorithmProvider(alg, 0); return ""; }
    std::vector<uint8_t> outer_input = opad;
    outer_input.insert(outer_input.end(), ihash.begin(), ihash.end());
    if (!sha(outer_input, ohash)) { BCryptCloseAlgorithmProvider(alg, 0); return ""; }
    BCryptCloseAlgorithmProvider(alg, 0);
    std::ostringstream hx;
    hx << std::hex << std::setfill('0');
    for (uint8_t b : ohash) hx << std::setw(2) << (int)b;
    return hx.str();
#endif
}
bool mode_requires_sign(const std::string& encryption_mode) {
    return !(encryption_mode.empty() || encryption_mode == "plain" || encryption_mode == "stone" || encryption_mode == "stoneage");
}

} // namespace hexmlm

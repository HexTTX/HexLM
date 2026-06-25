#include "dynamic_crypto.hpp"

#include "sign.hpp"

#if defined(_WIN32)
#include <windows.h>
#include <bcrypt.h>
#endif

#include <algorithm>
#include <array>
#include <cstdint>
#include <string>
#include <vector>

namespace hexmlm {

namespace {

constexpr size_t X25519_SIZE = 32;
constexpr size_t AES_GCM_NONCE_SIZE = 12;
constexpr size_t AES_GCM_TAG_SIZE = 16;
constexpr const char* DYNAMIC_CONTEXT = "HEXLM-DYNAMIC-AES-128-GCM";
constexpr char BASE64_ALPHABET[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

using gf = std::array<int64_t, 16>;

const gf GF_121665 = {0xdb41, 1};

int base64_value(char c) {
    if (c >= 'A' && c <= 'Z') return c - 'A';
    if (c >= 'a' && c <= 'z') return c - 'a' + 26;
    if (c >= '0' && c <= '9') return c - '0' + 52;
    if (c == '+') return 62;
    if (c == '/') return 63;
    return -1;
}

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

void car25519(gf& o) {
    for (size_t i = 0; i < 16; ++i) {
        o[i] += 1LL << 16;
        const int64_t c = o[i] >> 16;
        if (i < 15) {
            o[i + 1] += c - 1;
        } else {
            o[0] += 38 * (c - 1);
        }
        o[i] -= c << 16;
    }
}

void sel25519(gf& p, gf& q, int b) {
    const int64_t mask = -static_cast<int64_t>(b);
    for (size_t i = 0; i < 16; ++i) {
        const int64_t t = mask & (p[i] ^ q[i]);
        p[i] ^= t;
        q[i] ^= t;
    }
}

void pack25519(uint8_t* output, const gf& n) {
    gf t = n;
    gf m{};
    car25519(t);
    car25519(t);
    car25519(t);

    for (int j = 0; j < 2; ++j) {
        m[0] = t[0] - 0xffed;
        for (size_t i = 1; i < 15; ++i) {
            m[i] = t[i] - 0xffff - ((m[i - 1] >> 16) & 1);
            m[i - 1] &= 0xffff;
        }
        m[15] = t[15] - 0x7fff - ((m[14] >> 16) & 1);
        const int b = static_cast<int>((m[15] >> 16) & 1);
        m[14] &= 0xffff;
        sel25519(t, m, 1 - b);
    }

    for (size_t i = 0; i < 16; ++i) {
        output[2 * i] = static_cast<uint8_t>(t[i] & 0xff);
        output[2 * i + 1] = static_cast<uint8_t>(t[i] >> 8);
    }
}

void unpack25519(gf& output, const uint8_t* input) {
    for (size_t i = 0; i < 16; ++i) {
        output[i] = static_cast<int64_t>(input[2 * i]) + (static_cast<int64_t>(input[2 * i + 1]) << 8);
    }
    output[15] &= 0x7fff;
}

void add25519(gf& output, const gf& a, const gf& b) {
    for (size_t i = 0; i < 16; ++i) {
        output[i] = a[i] + b[i];
    }
}

void sub25519(gf& output, const gf& a, const gf& b) {
    for (size_t i = 0; i < 16; ++i) {
        output[i] = a[i] - b[i];
    }
}

void mul25519(gf& output, const gf& a, const gf& b) {
    std::array<int64_t, 31> t{};
    for (size_t i = 0; i < 16; ++i) {
        for (size_t j = 0; j < 16; ++j) {
            t[i + j] += a[i] * b[j];
        }
    }
    for (int i = 30; i >= 16; --i) {
        t[static_cast<size_t>(i - 16)] += 38 * t[static_cast<size_t>(i)];
    }
    for (size_t i = 0; i < 16; ++i) {
        output[i] = t[i];
    }
    car25519(output);
    car25519(output);
}

void square25519(gf& output, const gf& a) {
    mul25519(output, a, a);
}

void inv25519(gf& output, const gf& input) {
    gf c = input;
    for (int i = 253; i >= 0; --i) {
        square25519(c, c);
        if (i != 2 && i != 4) {
            mul25519(c, c, input);
        }
    }
    output = c;
}

std::vector<uint8_t> x25519(const std::vector<uint8_t>& scalar, const std::vector<uint8_t>& point) {
    std::vector<uint8_t> clamped = scalar;
    clamped.resize(32);
    clamped[0] &= 248;
    clamped[31] &= 127;
    clamped[31] |= 64;

    gf x{};
    unpack25519(x, point.data());

    gf a{1};
    gf b = x;
    gf c{};
    gf d{1};
    gf e{};
    gf f{};

    for (int i = 254; i >= 0; --i) {
        const int r = static_cast<int>((clamped[static_cast<size_t>(i >> 3)] >> (i & 7)) & 1);
        sel25519(a, b, r);
        sel25519(c, d, r);

        add25519(e, a, c);
        sub25519(a, a, c);
        add25519(c, b, d);
        sub25519(b, b, d);
        square25519(d, e);
        square25519(f, a);
        mul25519(a, c, a);
        mul25519(c, b, e);
        add25519(e, a, c);
        sub25519(a, a, c);
        square25519(b, a);
        sub25519(c, d, f);
        mul25519(a, c, GF_121665);
        add25519(a, a, d);
        mul25519(c, c, a);
        mul25519(a, d, f);
        mul25519(d, b, x);
        square25519(b, e);

        sel25519(a, b, r);
        sel25519(c, d, r);
    }

    inv25519(c, c);
    mul25519(a, a, c);

    std::vector<uint8_t> output(32);
    pack25519(output.data(), a);
    return output;
}

std::vector<uint8_t> x25519_base(const std::vector<uint8_t>& private_key) {
    std::vector<uint8_t> basepoint(32);
    basepoint[0] = 9;
    return x25519(private_key, basepoint);
}

std::vector<uint8_t> random_bytes(size_t size) {
    std::vector<uint8_t> output(size);
#if defined(_WIN32)
    if (BCryptGenRandom(nullptr, output.data(), static_cast<ULONG>(output.size()), BCRYPT_USE_SYSTEM_PREFERRED_RNG) == 0) {
        return output;
    }
#endif
    std::fill(output.begin(), output.end(), 0);
    return output;
}

std::vector<uint8_t> derive_aes_key(const std::vector<uint8_t>& shared_secret) {
    return blake3_derive_key(shared_secret, DYNAMIC_CONTEXT, 16);
}

bool aes_gcm_encrypt(const std::vector<uint8_t>& key,
                     const std::vector<uint8_t>& nonce,
                     const std::string& plaintext,
                     const std::string& aad,
                     std::vector<uint8_t>* output,
                     std::string* error) {
#if !defined(_WIN32)
    if (error != nullptr) *error = "dynamic AES-GCM is only implemented on Windows";
    return false;
#else
    BCRYPT_ALG_HANDLE alg = nullptr;
    BCRYPT_KEY_HANDLE key_handle = nullptr;
    NTSTATUS status = BCryptOpenAlgorithmProvider(&alg, BCRYPT_AES_ALGORITHM, nullptr, 0);
    if (status < 0) {
        if (error != nullptr) *error = "failed to open AES provider";
        return false;
    }
    status = BCryptSetProperty(alg,
                               BCRYPT_CHAINING_MODE,
                               reinterpret_cast<PUCHAR>(const_cast<wchar_t*>(BCRYPT_CHAIN_MODE_GCM)),
                               static_cast<ULONG>(sizeof(BCRYPT_CHAIN_MODE_GCM)),
                               0);
    if (status < 0) {
        BCryptCloseAlgorithmProvider(alg, 0);
        if (error != nullptr) *error = "failed to set AES-GCM mode";
        return false;
    }
    status = BCryptGenerateSymmetricKey(alg,
                                        &key_handle,
                                        nullptr,
                                        0,
                                        const_cast<PUCHAR>(key.data()),
                                        static_cast<ULONG>(key.size()),
                                        0);
    if (status < 0) {
        BCryptCloseAlgorithmProvider(alg, 0);
        if (error != nullptr) *error = "failed to import AES key";
        return false;
    }

    std::vector<uint8_t> ciphertext(plaintext.size());
    std::vector<uint8_t> tag(AES_GCM_TAG_SIZE);
    BCRYPT_AUTHENTICATED_CIPHER_MODE_INFO auth_info;
    BCRYPT_INIT_AUTH_MODE_INFO(auth_info);
    auth_info.pbNonce = const_cast<PUCHAR>(nonce.data());
    auth_info.cbNonce = static_cast<ULONG>(nonce.size());
    auth_info.pbAuthData = reinterpret_cast<PUCHAR>(const_cast<char*>(aad.data()));
    auth_info.cbAuthData = static_cast<ULONG>(aad.size());
    auth_info.pbTag = tag.data();
    auth_info.cbTag = static_cast<ULONG>(tag.size());

    ULONG bytes_done = 0;
    status = BCryptEncrypt(key_handle,
                           reinterpret_cast<PUCHAR>(const_cast<char*>(plaintext.data())),
                           static_cast<ULONG>(plaintext.size()),
                           &auth_info,
                           nullptr,
                           0,
                           ciphertext.data(),
                           static_cast<ULONG>(ciphertext.size()),
                           &bytes_done,
                           0);
    BCryptDestroyKey(key_handle);
    BCryptCloseAlgorithmProvider(alg, 0);
    if (status < 0) {
        if (error != nullptr) *error = "AES-GCM encryption failed";
        return false;
    }
    ciphertext.resize(bytes_done);
    ciphertext.insert(ciphertext.end(), tag.begin(), tag.end());
    if (output != nullptr) {
        *output = std::move(ciphertext);
    }
    if (error != nullptr) {
        error->clear();
    }
    return true;
#endif
}

bool aes_gcm_decrypt(const std::vector<uint8_t>& key,
                     const std::vector<uint8_t>& nonce,
                     const std::vector<uint8_t>& ciphertext_and_tag,
                     const std::string& aad,
                     std::string* output,
                     std::string* error) {
#if !defined(_WIN32)
    if (error != nullptr) *error = "dynamic AES-GCM is only implemented on Windows";
    return false;
#else
    if (ciphertext_and_tag.size() < AES_GCM_TAG_SIZE) {
        if (error != nullptr) *error = "dynamic ciphertext is shorter than AES-GCM tag";
        return false;
    }
    const size_t ciphertext_size = ciphertext_and_tag.size() - AES_GCM_TAG_SIZE;

    BCRYPT_ALG_HANDLE alg = nullptr;
    BCRYPT_KEY_HANDLE key_handle = nullptr;
    NTSTATUS status = BCryptOpenAlgorithmProvider(&alg, BCRYPT_AES_ALGORITHM, nullptr, 0);
    if (status < 0) {
        if (error != nullptr) *error = "failed to open AES provider";
        return false;
    }
    status = BCryptSetProperty(alg,
                               BCRYPT_CHAINING_MODE,
                               reinterpret_cast<PUCHAR>(const_cast<wchar_t*>(BCRYPT_CHAIN_MODE_GCM)),
                               static_cast<ULONG>(sizeof(BCRYPT_CHAIN_MODE_GCM)),
                               0);
    if (status < 0) {
        BCryptCloseAlgorithmProvider(alg, 0);
        if (error != nullptr) *error = "failed to set AES-GCM mode";
        return false;
    }
    status = BCryptGenerateSymmetricKey(alg,
                                        &key_handle,
                                        nullptr,
                                        0,
                                        const_cast<PUCHAR>(key.data()),
                                        static_cast<ULONG>(key.size()),
                                        0);
    if (status < 0) {
        BCryptCloseAlgorithmProvider(alg, 0);
        if (error != nullptr) *error = "failed to import AES key";
        return false;
    }

    std::string plaintext(ciphertext_size, '\0');
    BCRYPT_AUTHENTICATED_CIPHER_MODE_INFO auth_info;
    BCRYPT_INIT_AUTH_MODE_INFO(auth_info);
    auth_info.pbNonce = const_cast<PUCHAR>(nonce.data());
    auth_info.cbNonce = static_cast<ULONG>(nonce.size());
    auth_info.pbAuthData = reinterpret_cast<PUCHAR>(const_cast<char*>(aad.data()));
    auth_info.cbAuthData = static_cast<ULONG>(aad.size());
    auth_info.pbTag = const_cast<PUCHAR>(ciphertext_and_tag.data() + ciphertext_size);
    auth_info.cbTag = AES_GCM_TAG_SIZE;

    ULONG bytes_done = 0;
    status = BCryptDecrypt(key_handle,
                           const_cast<PUCHAR>(ciphertext_and_tag.data()),
                           static_cast<ULONG>(ciphertext_size),
                           &auth_info,
                           nullptr,
                           0,
                           reinterpret_cast<PUCHAR>(&plaintext[0]),
                           static_cast<ULONG>(plaintext.size()),
                           &bytes_done,
                           0);
    BCryptDestroyKey(key_handle);
    BCryptCloseAlgorithmProvider(alg, 0);
    if (status < 0) {
        if (error != nullptr) *error = "AES-GCM decryption failed";
        return false;
    }
    plaintext.resize(bytes_done);
    if (output != nullptr) {
        *output = std::move(plaintext);
    }
    if (error != nullptr) {
        error->clear();
    }
    return true;
#endif
}

bool validate_private_key(const std::vector<uint8_t>& private_key, std::string* error) {
    if (private_key.size() != X25519_SIZE) {
        if (error != nullptr) *error = "dynamic private key must be 32 bytes";
        return false;
    }
    return true;
}

} // namespace

bool is_dynamic_mode(const std::string& encryption_mode) {
    return encryption_mode == "dynamic";
}

bool validate_dynamic_consult_key(const std::string& consult_key, std::string* error) {
    if (consult_key.empty()) {
        if (error != nullptr) *error = "dynamic consult key is required";
        return false;
    }

    std::vector<uint8_t> decoded;
    if (!base64_decode(consult_key, &decoded)) {
        if (error != nullptr) *error = "dynamic consult key is not valid base64";
        return false;
    }
    if (decoded.size() != X25519_SIZE) {
        if (error != nullptr) *error = "dynamic consult key must decode to 32 bytes";
        return false;
    }

    if (error != nullptr) {
        error->clear();
    }
    return true;
}

bool dynamic_encrypt_base64_with_private_key_and_nonce(const std::string& plaintext,
                                                       const std::string& peer_public_key_base64,
                                                       const std::vector<uint8_t>& private_key,
                                                       const std::vector<uint8_t>& nonce,
                                                       const std::string& app_id,
                                                       const std::string& timestamp,
                                                       std::string* output,
                                                       std::string* error) {
    if (!validate_private_key(private_key, error)) {
        return false;
    }
    if (nonce.size() != AES_GCM_NONCE_SIZE) {
        if (error != nullptr) *error = "dynamic nonce must be 12 bytes";
        return false;
    }

    std::vector<uint8_t> peer_public_key;
    if (!base64_decode(peer_public_key_base64, &peer_public_key) || peer_public_key.size() != X25519_SIZE) {
        if (error != nullptr) *error = "dynamic peer public key must be base64 encoded 32 bytes";
        return false;
    }

    const std::vector<uint8_t> public_key = x25519_base(private_key);
    const std::vector<uint8_t> shared_secret = x25519(private_key, peer_public_key);
    const std::vector<uint8_t> aes_key = derive_aes_key(shared_secret);

    std::vector<uint8_t> ciphertext_and_tag;
    if (!aes_gcm_encrypt(aes_key, nonce, plaintext, app_id + timestamp, &ciphertext_and_tag, error)) {
        return false;
    }

    std::vector<uint8_t> payload;
    payload.reserve(X25519_SIZE + AES_GCM_NONCE_SIZE + ciphertext_and_tag.size());
    payload.insert(payload.end(), public_key.begin(), public_key.end());
    payload.insert(payload.end(), nonce.begin(), nonce.end());
    payload.insert(payload.end(), ciphertext_and_tag.begin(), ciphertext_and_tag.end());

    if (output != nullptr) {
        *output = base64_encode(payload);
    }
    if (error != nullptr) {
        error->clear();
    }
    return true;
}

bool dynamic_encrypt_base64(const std::string& plaintext,
                            const std::string& peer_public_key_base64,
                            const std::string& app_id,
                            const std::string& timestamp,
                            std::string* output,
                            std::vector<uint8_t>* private_key,
                            std::string* error) {
    const std::vector<uint8_t> generated_private_key = random_bytes(X25519_SIZE);
    const std::vector<uint8_t> nonce = random_bytes(AES_GCM_NONCE_SIZE);
    if (!dynamic_encrypt_base64_with_private_key_and_nonce(plaintext, peer_public_key_base64, generated_private_key, nonce, app_id, timestamp, output, error)) {
        return false;
    }
    if (private_key != nullptr) {
        *private_key = generated_private_key;
    }
    return true;
}

bool dynamic_shared_secret_from_private_key_and_peer_key(const std::vector<uint8_t>& private_key,
                                                         const std::string& peer_public_key_base64,
                                                         std::vector<uint8_t>* shared_secret,
                                                         std::string* error) {
    if (!validate_private_key(private_key, error)) {
        return false;
    }

    std::vector<uint8_t> peer_public_key;
    if (!base64_decode(peer_public_key_base64, &peer_public_key) || peer_public_key.size() != X25519_SIZE) {
        if (error != nullptr) *error = "dynamic peer public key must be base64 encoded 32 bytes";
        return false;
    }

    if (shared_secret != nullptr) {
        *shared_secret = x25519(private_key, peer_public_key);
    }
    if (error != nullptr) {
        error->clear();
    }
    return true;
}

bool dynamic_encrypt_reuse_base64(const std::string& plaintext,
                                  const std::vector<uint8_t>& shared_secret,
                                  const std::string& app_id,
                                  const std::string& timestamp,
                                  std::string* output,
                                  std::string* error) {
    if (shared_secret.size() != X25519_SIZE) {
        if (error != nullptr) *error = "dynamic shared secret must be 32 bytes";
        return false;
    }

    const std::vector<uint8_t> aes_key = derive_aes_key(shared_secret);
    const std::vector<uint8_t> nonce = random_bytes(AES_GCM_NONCE_SIZE);

    std::vector<uint8_t> ciphertext_and_tag;
    if (!aes_gcm_encrypt(aes_key, nonce, plaintext, app_id + timestamp, &ciphertext_and_tag, error)) {
        return false;
    }

    std::vector<uint8_t> payload;
    payload.reserve(AES_GCM_NONCE_SIZE + ciphertext_and_tag.size());
    payload.insert(payload.end(), nonce.begin(), nonce.end());
    payload.insert(payload.end(), ciphertext_and_tag.begin(), ciphertext_and_tag.end());

    if (output != nullptr) {
        *output = base64_encode(payload);
    }
    if (error != nullptr) {
        error->clear();
    }
    return true;
}

bool dynamic_decrypt_base64_with_private_key(const std::string& encrypted_base64,
                                             const std::vector<uint8_t>& private_key,
                                             const std::string& app_id,
                                             const std::string& timestamp,
                                             std::string* output,
                                             std::string* error) {
    if (!validate_private_key(private_key, error)) {
        return false;
    }

    std::vector<uint8_t> payload;
    if (!base64_decode(encrypted_base64, &payload)) {
        if (error != nullptr) *error = "dynamic ciphertext is not valid base64";
        return false;
    }
    if (payload.size() < X25519_SIZE + AES_GCM_NONCE_SIZE + AES_GCM_TAG_SIZE) {
        if (error != nullptr) *error = "dynamic ciphertext is shorter than public key, nonce, and tag";
        return false;
    }

    const std::vector<uint8_t> peer_public_key(payload.begin(), payload.begin() + X25519_SIZE);
    const std::vector<uint8_t> nonce(payload.begin() + X25519_SIZE, payload.begin() + X25519_SIZE + AES_GCM_NONCE_SIZE);
    const std::vector<uint8_t> ciphertext_and_tag(payload.begin() + X25519_SIZE + AES_GCM_NONCE_SIZE, payload.end());
    const std::vector<uint8_t> shared_secret = x25519(private_key, peer_public_key);
    const std::vector<uint8_t> aes_key = derive_aes_key(shared_secret);

    return aes_gcm_decrypt(aes_key, nonce, ciphertext_and_tag, app_id + timestamp, output, error);
}

bool dynamic_decrypt_reuse_base64_with_shared_secret(const std::string& encrypted_base64,
                                                     const std::vector<uint8_t>& shared_secret,
                                                     const std::string& app_id,
                                                     const std::string& timestamp,
                                                     std::string* output,
                                                     std::string* error) {
    if (shared_secret.size() != X25519_SIZE) {
        if (error != nullptr) *error = "dynamic shared secret must be 32 bytes";
        return false;
    }

    std::vector<uint8_t> payload;
    if (!base64_decode(encrypted_base64, &payload)) {
        if (error != nullptr) *error = "dynamic ciphertext is not valid base64";
        return false;
    }
    if (payload.size() < AES_GCM_NONCE_SIZE + AES_GCM_TAG_SIZE) {
        if (error != nullptr) *error = "dynamic ciphertext is shorter than nonce and tag";
        return false;
    }

    const std::vector<uint8_t> nonce(payload.begin(), payload.begin() + AES_GCM_NONCE_SIZE);
    const std::vector<uint8_t> ciphertext_and_tag(payload.begin() + AES_GCM_NONCE_SIZE, payload.end());
    const std::vector<uint8_t> aes_key = derive_aes_key(shared_secret);

    return aes_gcm_decrypt(aes_key, nonce, ciphertext_and_tag, app_id + timestamp, output, error);
}

} // namespace hexmlm

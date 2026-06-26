#pragma once

#include <cstdint>
#include <cstring>
#include <string>
#include <vector>

#if defined(_WIN32)
#include <windows.h>
#include <bcrypt.h>
#endif

namespace xlm {

class KeyStore {
public:
    KeyStore() = default;

    ~KeyStore() { secure_clear(); }

    KeyStore(const KeyStore&) = delete;
    KeyStore& operator=(const KeyStore&) = delete;

    KeyStore(KeyStore&& other) noexcept
        : data_(std::move(other.data_)), mask_(std::move(other.mask_)) {}
    KeyStore& operator=(KeyStore&& other) noexcept {
        if (this != &other) {
            secure_clear();
            data_ = std::move(other.data_);
            mask_ = std::move(other.mask_);
        }
        return *this;
    }

    void set(const std::string& value) {
        secure_clear();
        size_t len = value.size();
        if (len == 0) return;
        mask_.resize(len);
        data_.resize(len);
#if defined(_WIN32)
        BCryptGenRandom(nullptr, mask_.data(), (ULONG)mask_.size(), BCRYPT_USE_SYSTEM_PREFERRED_RNG);
#endif
        for (size_t i = 0; i < len; i++) {
            data_[i] = (uint8_t)value[i] ^ mask_[i];
        }
    }

    std::string get() const {
        if (data_.empty()) return {};
        std::string result(data_.size(), '\0');
        for (size_t i = 0; i < data_.size(); i++) {
            result[i] = (char)(data_[i] ^ mask_[i]);
        }
        return result;
    }

    bool empty() const { return data_.empty(); }

    void clear() {
        secure_clear();
        data_.clear();
        mask_.clear();
    }

private:
    void secure_clear() {
        if (!data_.empty()) {
            volatile char* p = reinterpret_cast<volatile char*>(data_.data());
            for (size_t i = 0; i < data_.size(); i++) p[i] = 0;
        }
        if (!mask_.empty()) {
            volatile char* p = reinterpret_cast<volatile char*>(mask_.data());
            for (size_t i = 0; i < mask_.size(); i++) p[i] = 0;
        }
    }

    std::vector<uint8_t> data_;
    std::vector<uint8_t> mask_;
};

} // namespace xlm

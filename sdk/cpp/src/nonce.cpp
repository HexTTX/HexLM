#include "nonce.hpp"

#include <chrono>
#include <iomanip>
#include <random>
#include <sstream>

namespace hexmlm {

std::string generate_nonce() {
    static thread_local std::mt19937_64 rng{
        static_cast<unsigned long long>(
            std::chrono::high_resolution_clock::now().time_since_epoch().count())};

    std::ostringstream out;
    out << std::hex << std::setw(16) << std::setfill('0') << rng();
    out << std::hex << std::setw(16) << std::setfill('0') << rng();
    return out.str();
}

} // namespace hexmlm

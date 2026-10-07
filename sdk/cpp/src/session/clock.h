#pragma once

/// @file clock.h
/// @brief The local wall clock in Unix milliseconds, as the runtime reads it everywhere.

#include <chrono>
#include <cstdint>

namespace hexlm {

inline int64_t LocalMs() {
  return std::chrono::duration_cast<std::chrono::milliseconds>(
             std::chrono::system_clock::now().time_since_epoch())
      .count();
}

}

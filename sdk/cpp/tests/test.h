#pragma once

/// @file test.h
/// @brief A minimal test runner: HEXLM_TEST registers a test, HEXLM_CHECK records a failure and
/// continues, HEXLM_REQUIRE records one and leaves the test.

#include <string>
#include <string_view>

namespace hexlm::test {

using TestFn = void (*)();

struct Registrar {
  Registrar(const char* name, TestFn fn);
};

void Fail(const char* file, int line, const std::string& what);

/// The shared vectors directory given on the command line.
const std::string& VectorsDir();
/// Reads a whole file; a missing file fails the running test and yields an empty string.
std::string ReadFile(const std::string& path);

std::string Hex(std::string_view bytes);
/// Decodes lowercase or uppercase hex; a malformed string fails the running test.
std::string Unhex(std::string_view hex);

}

#define HEXLM_TEST(name)                                                   \
  static void name();                                                      \
  static ::hexlm::test::Registrar name##_registrar(#name, &name);          \
  static void name()

#define HEXLM_CHECK(cond)                                                  \
  do {                                                                     \
    if (!(cond)) ::hexlm::test::Fail(__FILE__, __LINE__, #cond);           \
  } while (0)

#define HEXLM_REQUIRE(cond)                                                \
  do {                                                                     \
    if (!(cond)) {                                                         \
      ::hexlm::test::Fail(__FILE__, __LINE__, #cond);                      \
      return;                                                              \
    }                                                                      \
  } while (0)

/// Compares bytes with expected hex and reports both on mismatch.
#define HEXLM_CHECK_HEX(got, want_hex)                                     \
  do {                                                                     \
    const std::string hexlm_got_ = ::hexlm::test::Hex(got);                \
    const std::string hexlm_want_ = (want_hex);                            \
    if (hexlm_got_ != hexlm_want_) {                                       \
      ::hexlm::test::Fail(__FILE__, __LINE__,                              \
                          std::string(#got) + "\n    got  " + hexlm_got_ + \
                              "\n    want " + hexlm_want_);                \
    }                                                                      \
  } while (0)

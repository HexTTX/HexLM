#include <cstdio>
#include <fstream>
#include <sstream>
#include <string>
#include <utility>
#include <vector>

#include "test.h"

namespace hexlm::test {

namespace {

struct Entry {
  const char* name;
  TestFn fn;
};

std::vector<Entry>& Registry() {
  static std::vector<Entry> tests;
  return tests;
}

int g_failures = 0;
std::string g_vectors_dir;

}

Registrar::Registrar(const char* name, TestFn fn) { Registry().push_back({name, fn}); }

void Fail(const char* file, int line, const std::string& what) {
  g_failures++;
  std::fprintf(stderr, "    %s:%d: %s\n", file, line, what.c_str());
}

const std::string& VectorsDir() { return g_vectors_dir; }

std::string ReadFile(const std::string& path) {
  std::ifstream in(path, std::ios::binary);
  if (!in) {
    Fail(__FILE__, __LINE__, "cannot read " + path);
    return {};
  }
  std::ostringstream content;
  content << in.rdbuf();
  return content.str();
}

std::string Hex(std::string_view bytes) {
  static const char kDigits[] = "0123456789abcdef";
  std::string out;
  out.reserve(bytes.size() * 2);
  for (unsigned char c : bytes) {
    out.push_back(kDigits[c >> 4]);
    out.push_back(kDigits[c & 15]);
  }
  return out;
}

std::string Unhex(std::string_view hex) {
  auto nibble = [](char c) -> int {
    if (c >= '0' && c <= '9') return c - '0';
    if (c >= 'a' && c <= 'f') return c - 'a' + 10;
    if (c >= 'A' && c <= 'F') return c - 'A' + 10;
    return -1;
  };
  std::string out;
  if (hex.size() % 2 != 0) {
    Fail(__FILE__, __LINE__, "odd-length hex");
    return out;
  }
  for (size_t i = 0; i < hex.size(); i += 2) {
    int hi = nibble(hex[i]), lo = nibble(hex[i + 1]);
    if (hi < 0 || lo < 0) {
      Fail(__FILE__, __LINE__, "bad hex digit in " + std::string(hex));
      return {};
    }
    out.push_back(static_cast<char>((hi << 4) | lo));
  }
  return out;
}

}

// Usage: hexlm_tests <vectors dir> [name substring]
int main(int argc, char** argv) {
  using hexlm::test::Registry;
  if (argc < 2) {
    std::fprintf(stderr, "usage: %s <vectors dir> [filter]\n", argv[0]);
    return 2;
  }
  hexlm::test::g_vectors_dir = argv[1];
  const std::string filter = argc > 2 ? argv[2] : "";
  int ran = 0, failed = 0;
  for (const auto& test : Registry()) {
    if (!filter.empty() && std::string(test.name).find(filter) == std::string::npos) continue;
    const int before = hexlm::test::g_failures;
    test.fn();
    ran++;
    const bool ok = hexlm::test::g_failures == before;
    if (!ok) failed++;
    std::printf("%s %s\n", ok ? "PASS" : "FAIL", test.name);
  }
  std::printf("%d run, %d failed\n", ran, failed);
  return failed == 0 && ran > 0 ? 0 : 1;
}

#pragma once

/// @file text.h
/// @brief UTF-8 and UTF-16 conversions for Windows APIs. Invalid input converts with U+FFFD
/// replacements rather than failing; none of the SDK's strings come from untrusted bytes.

#include <string>
#include <string_view>

namespace hexlm::util {

std::wstring Widen(std::string_view utf8);
std::string Narrow(std::wstring_view utf16);

/// Removes ASCII whitespace at both ends, as Go's strings.TrimSpace does for the values the SDK
/// reads.
std::string TrimSpace(std::string_view s);

}

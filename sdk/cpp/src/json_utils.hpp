#pragma once

#include <string>

namespace hexmlm {

std::string json_escape(const std::string& value);
std::string json_get_string(const std::string& json, const std::string& path);
int json_get_int(const std::string& json, const std::string& path, int fallback = 0);
long long json_get_int64(const std::string& json, const std::string& path, long long fallback = 0);
bool json_get_bool(const std::string& json, const std::string& path, bool fallback = false);

} // namespace hexmlm

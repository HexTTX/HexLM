#pragma once

#include <string>

namespace hexmlm {

bool is_static_mode(const std::string& encryption_mode);
bool validate_static_consult_key(const std::string& consult_key, std::string* error);

} // namespace hexmlm

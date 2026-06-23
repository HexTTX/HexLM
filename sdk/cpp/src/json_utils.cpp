#include "json_utils.hpp"

#include <cctype>
#include <cstdlib>
#include <sstream>
#include <string>
#include <vector>

namespace hexmlm {

namespace {

std::vector<std::string> split_path(const std::string& path) {
    std::vector<std::string> parts;
    std::string current;
    for (char ch : path) {
        if (ch == '.') {
            parts.push_back(current);
            current.clear();
        } else {
            current.push_back(ch);
        }
    }
    parts.push_back(current);
    return parts;
}

size_t skip_ws(const std::string& text, size_t pos) {
    while (pos < text.size() && std::isspace(static_cast<unsigned char>(text[pos]))) {
        ++pos;
    }
    return pos;
}

size_t find_key_in_object(const std::string& json, size_t object_start, const std::string& key) {
    const std::string needle = "\"" + key + "\"";
    size_t pos = object_start;
    int depth = 0;
    bool in_string = false;
    bool escape = false;

    while (pos < json.size()) {
        const char ch = json[pos];
        if (in_string) {
            if (escape) {
                escape = false;
            } else if (ch == '\\') {
                escape = true;
            } else if (ch == '"') {
                in_string = false;
            }
            ++pos;
            continue;
        }

        if (ch == '"') {
            if (depth == 1 && json.compare(pos, needle.size(), needle) == 0) {
                size_t colon = skip_ws(json, pos + needle.size());
                if (colon < json.size() && json[colon] == ':') {
                    return skip_ws(json, colon + 1);
                }
            }
            in_string = true;
        } else if (ch == '{') {
            ++depth;
        } else if (ch == '}') {
            --depth;
            if (depth <= 0) {
                return std::string::npos;
            }
        }
        ++pos;
    }
    return std::string::npos;
}

size_t find_value(const std::string& json, const std::string& path) {
    size_t pos = skip_ws(json, 0);
    for (const auto& part : split_path(path)) {
        if (pos >= json.size() || json[pos] != '{') {
            return std::string::npos;
        }
        pos = find_key_in_object(json, pos, part);
        if (pos == std::string::npos) {
            return std::string::npos;
        }
    }
    return pos;
}

std::string parse_string_at(const std::string& json, size_t pos) {
    if (pos >= json.size() || json[pos] != '"') {
        return {};
    }
    std::string out;
    bool escape = false;
    for (size_t i = pos + 1; i < json.size(); ++i) {
        const char ch = json[i];
        if (escape) {
            switch (ch) {
            case '"': out.push_back('"'); break;
            case '\\': out.push_back('\\'); break;
            case '/': out.push_back('/'); break;
            case 'b': out.push_back('\b'); break;
            case 'f': out.push_back('\f'); break;
            case 'n': out.push_back('\n'); break;
            case 'r': out.push_back('\r'); break;
            case 't': out.push_back('\t'); break;
            default: out.push_back(ch); break;
            }
            escape = false;
            continue;
        }
        if (ch == '\\') {
            escape = true;
            continue;
        }
        if (ch == '"') {
            return out;
        }
        out.push_back(ch);
    }
    return {};
}

} // namespace

std::string json_escape(const std::string& value) {
    std::ostringstream out;
    for (char ch : value) {
        switch (ch) {
        case '"': out << "\\\""; break;
        case '\\': out << "\\\\"; break;
        case '\n': out << "\\n"; break;
        case '\r': out << "\\r"; break;
        case '\t': out << "\\t"; break;
        default: out << ch; break;
        }
    }
    return out.str();
}

std::string json_get_string(const std::string& json, const std::string& path) {
    const size_t pos = find_value(json, path);
    if (pos == std::string::npos) {
        return {};
    }
    return parse_string_at(json, pos);
}

int json_get_int(const std::string& json, const std::string& path, int fallback) {
    const size_t pos = find_value(json, path);
    if (pos == std::string::npos) {
        return fallback;
    }
    char* end = nullptr;
    const long value = std::strtol(json.c_str() + pos, &end, 10);
    return end == json.c_str() + pos ? fallback : static_cast<int>(value);
}

long long json_get_int64(const std::string& json, const std::string& path, long long fallback) {
    const size_t pos = find_value(json, path);
    if (pos == std::string::npos) {
        return fallback;
    }
    char* end = nullptr;
    const long long value = std::strtoll(json.c_str() + pos, &end, 10);
    return end == json.c_str() + pos ? fallback : value;
}

bool json_get_bool(const std::string& json, const std::string& path, bool fallback) {
    const size_t pos = find_value(json, path);
    if (pos == std::string::npos) {
        return fallback;
    }
    if (json.compare(pos, 4, "true") == 0) {
        return true;
    }
    if (json.compare(pos, 5, "false") == 0) {
        return false;
    }
    return fallback;
}

} // namespace hexmlm

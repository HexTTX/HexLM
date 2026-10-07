#include "util/json.h"

#include <cstdio>
#include <string>

namespace hexlm::json {

Value Value::FromInt(int64_t n) {
  Value v;
  v.type_ = Type::kNumber;
  v.text_ = std::to_string(n);
  return v;
}

Value Value::FromUint(uint64_t n) {
  Value v;
  v.type_ = Type::kNumber;
  v.text_ = std::to_string(n);
  return v;
}

Value Value::Array() {
  Value v;
  v.type_ = Type::kArray;
  return v;
}

Value Value::Object() {
  Value v;
  v.type_ = Type::kObject;
  return v;
}

namespace {

// Reads a run of decimal digits from start to the end of s that fits 64 bits.
bool ParseUnsigned(const std::string& s, size_t start, uint64_t& out) {
  if (start >= s.size()) return false;
  uint64_t n = 0;
  for (size_t i = start; i < s.size(); i++) {
    char c = s[i];
    if (c < '0' || c > '9') return false;
    uint64_t digit = static_cast<uint64_t>(c - '0');
    if (n > (UINT64_MAX - digit) / 10) return false;
    n = n * 10 + digit;
  }
  out = n;
  return true;
}

void DumpString(const std::string& s, std::string& out) {
  out.push_back('"');
  for (unsigned char c : s) {
    switch (c) {
      case '"': out += "\\\""; break;
      case '\\': out += "\\\\"; break;
      case '\n': out += "\\n"; break;
      case '\r': out += "\\r"; break;
      case '\t': out += "\\t"; break;
      case '\b': out += "\\b"; break;
      case '\f': out += "\\f"; break;
      default:
        if (c < 0x20) {
          char escaped[8];
          std::snprintf(escaped, sizeof escaped, "\\u%04x", c);
          out += escaped;
        } else {
          out.push_back(static_cast<char>(c));
        }
    }
  }
  out.push_back('"');
}

}

bool Value::ToInt(int64_t& out) const {
  if (type_ != Type::kNumber && type_ != Type::kString) return false;
  bool negative = !text_.empty() && text_[0] == '-';
  uint64_t magnitude = 0;
  if (!ParseUnsigned(text_, negative ? 1 : 0, magnitude)) return false;
  constexpr uint64_t kMinMagnitude = static_cast<uint64_t>(INT64_MAX) + 1;
  if (negative) {
    if (magnitude > kMinMagnitude) return false;
    out = magnitude == kMinMagnitude ? INT64_MIN : -static_cast<int64_t>(magnitude);
  } else {
    if (magnitude > static_cast<uint64_t>(INT64_MAX)) return false;
    out = static_cast<int64_t>(magnitude);
  }
  return true;
}

bool Value::ToUint(uint64_t& out) const {
  if (type_ != Type::kNumber && type_ != Type::kString) return false;
  return ParseUnsigned(text_, 0, out);
}

void Value::Set(const std::string& key, Value v) {
  for (auto& member : members_) {
    if (member.first == key) {
      member.second = std::move(v);
      return;
    }
  }
  members_.emplace_back(key, std::move(v));
}

const Value* Value::Get(const std::string& key) const {
  for (const auto& member : members_) {
    if (member.first == key) return &member.second;
  }
  return nullptr;
}

void Value::DumpTo(std::string& out) const {
  switch (type_) {
    case Type::kNull: out += "null"; break;
    case Type::kBool: out += bool_ ? "true" : "false"; break;
    case Type::kNumber: out += text_; break;
    case Type::kString: DumpString(text_, out); break;
    case Type::kArray:
      out.push_back('[');
      for (size_t i = 0; i < items_.size(); i++) {
        if (i) out.push_back(',');
        items_[i].DumpTo(out);
      }
      out.push_back(']');
      break;
    case Type::kObject:
      out.push_back('{');
      for (size_t i = 0; i < members_.size(); i++) {
        if (i) out.push_back(',');
        DumpString(members_[i].first, out);
        out.push_back(':');
        members_[i].second.DumpTo(out);
      }
      out.push_back('}');
      break;
  }
}

std::string Value::Dump() const {
  std::string out;
  DumpTo(out);
  return out;
}

class Parser {
 public:
  explicit Parser(const std::string& text) : s_(text) {}

  bool Document(Value& out) {
    Space();
    if (!ParseValue(out, 0)) return false;
    Space();
    return i_ == s_.size();
  }

 private:
  static bool IsDigit(char c) { return c >= '0' && c <= '9'; }

  void Space() {
    while (i_ < s_.size() &&
           (s_[i_] == ' ' || s_[i_] == '\t' || s_[i_] == '\n' || s_[i_] == '\r')) {
      i_++;
    }
  }

  bool Literal(const char* word) {
    size_t n = std::char_traits<char>::length(word);
    if (s_.compare(i_, n, word) != 0) return false;
    i_ += n;
    return true;
  }

  bool ParseValue(Value& out, int depth) {
    // Depth counts from 0 at the document, so 64 levels of nesting are 0 through 63.
    if (depth >= 64 || i_ >= s_.size()) return false;
    char c = s_[i_];
    if (c == '{') return ParseObject(out, depth);
    if (c == '[') return ParseArray(out, depth);
    if (c == '"') {
      out = Value();
      out.type_ = Value::Type::kString;
      return ParseString(out.text_);
    }
    if (c == 't' && Literal("true")) {
      out = Value(true);
      return true;
    }
    if (c == 'f' && Literal("false")) {
      out = Value(false);
      return true;
    }
    if (c == 'n' && Literal("null")) {
      out = Value();
      return true;
    }
    return ParseNumber(out);
  }

  bool Digits() {
    if (i_ >= s_.size() || !IsDigit(s_[i_])) return false;
    while (i_ < s_.size() && IsDigit(s_[i_])) i_++;
    return true;
  }

  bool ParseNumber(Value& out) {
    size_t start = i_;
    if (i_ < s_.size() && s_[i_] == '-') i_++;
    if (i_ >= s_.size()) return false;
    if (s_[i_] == '0') {
      i_++;
    } else if (!Digits()) {
      return false;
    }
    if (i_ < s_.size() && s_[i_] == '.') {
      i_++;
      if (!Digits()) return false;
    }
    if (i_ < s_.size() && (s_[i_] == 'e' || s_[i_] == 'E')) {
      i_++;
      if (i_ < s_.size() && (s_[i_] == '+' || s_[i_] == '-')) i_++;
      if (!Digits()) return false;
    }
    out = Value();
    out.type_ = Value::Type::kNumber;
    out.text_ = s_.substr(start, i_ - start);
    return true;
  }

  static void PutUtf8(std::string& out, uint32_t cp) {
    if (cp < 0x80) {
      out.push_back(static_cast<char>(cp));
    } else if (cp < 0x800) {
      out.push_back(static_cast<char>(0xC0 | (cp >> 6)));
      out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
    } else if (cp < 0x10000) {
      out.push_back(static_cast<char>(0xE0 | (cp >> 12)));
      out.push_back(static_cast<char>(0x80 | ((cp >> 6) & 0x3F)));
      out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
    } else {
      out.push_back(static_cast<char>(0xF0 | (cp >> 18)));
      out.push_back(static_cast<char>(0x80 | ((cp >> 12) & 0x3F)));
      out.push_back(static_cast<char>(0x80 | ((cp >> 6) & 0x3F)));
      out.push_back(static_cast<char>(0x80 | (cp & 0x3F)));
    }
  }

  bool Hex4(uint32_t& out) {
    if (s_.size() - i_ < 4) return false;
    out = 0;
    for (int k = 0; k < 4; k++) {
      char c = s_[i_++];
      out <<= 4;
      if (c >= '0' && c <= '9') {
        out |= static_cast<uint32_t>(c - '0');
      } else if (c >= 'a' && c <= 'f') {
        out |= static_cast<uint32_t>(c - 'a' + 10);
      } else if (c >= 'A' && c <= 'F') {
        out |= static_cast<uint32_t>(c - 'A' + 10);
      } else {
        return false;
      }
    }
    return true;
  }

  bool ParseString(std::string& out) {
    i_++;  // Opening quote.
    out.clear();
    while (i_ < s_.size()) {
      unsigned char c = static_cast<unsigned char>(s_[i_++]);
      if (c == '"') return true;
      if (c < 0x20) return false;
      if (c != '\\') {
        out.push_back(static_cast<char>(c));
        continue;
      }
      if (i_ >= s_.size()) return false;
      char e = s_[i_++];
      switch (e) {
        case '"': out.push_back('"'); break;
        case '\\': out.push_back('\\'); break;
        case '/': out.push_back('/'); break;
        case 'b': out.push_back('\b'); break;
        case 'f': out.push_back('\f'); break;
        case 'n': out.push_back('\n'); break;
        case 'r': out.push_back('\r'); break;
        case 't': out.push_back('\t'); break;
        case 'u': {
          uint32_t cp = 0;
          if (!Hex4(cp)) return false;
          if (cp >= 0xD800 && cp <= 0xDBFF) {
            uint32_t low = 0;
            if (s_.compare(i_, 2, "\\u") != 0) return false;
            i_ += 2;
            if (!Hex4(low) || low < 0xDC00 || low > 0xDFFF) return false;
            cp = 0x10000 + ((cp - 0xD800) << 10) + (low - 0xDC00);
          } else if (cp >= 0xDC00 && cp <= 0xDFFF) {
            return false;
          }
          PutUtf8(out, cp);
          break;
        }
        default:
          return false;
      }
    }
    return false;
  }

  bool ParseArray(Value& out, int depth) {
    i_++;
    out = Value::Array();
    Space();
    if (i_ < s_.size() && s_[i_] == ']') {
      i_++;
      return true;
    }
    for (;;) {
      Value item;
      Space();
      if (!ParseValue(item, depth + 1)) return false;
      out.items_.push_back(std::move(item));
      Space();
      if (i_ >= s_.size()) return false;
      if (s_[i_] == ',') {
        i_++;
        continue;
      }
      if (s_[i_] == ']') {
        i_++;
        return true;
      }
      return false;
    }
  }

  bool ParseObject(Value& out, int depth) {
    i_++;
    out = Value::Object();
    Space();
    if (i_ < s_.size() && s_[i_] == '}') {
      i_++;
      return true;
    }
    for (;;) {
      Space();
      if (i_ >= s_.size() || s_[i_] != '"') return false;
      std::string key;
      if (!ParseString(key)) return false;
      Space();
      if (i_ >= s_.size() || s_[i_] != ':') return false;
      i_++;
      Space();
      Value member;
      if (!ParseValue(member, depth + 1)) return false;
      out.Set(key, std::move(member));
      Space();
      if (i_ >= s_.size()) return false;
      if (s_[i_] == ',') {
        i_++;
        continue;
      }
      if (s_[i_] == '}') {
        i_++;
        return true;
      }
      return false;
    }
  }

  const std::string& s_;
  size_t i_ = 0;
};

bool Value::Parse(const std::string& text, Value& out) {
  Parser p(text);
  Value v;
  if (!p.Document(v)) return false;
  out = std::move(v);
  return true;
}

}

#pragma once

/// @file json.h
/// @brief A small JSON value for the C interface: parse, build, and write compact UTF-8.
///
/// Numbers keep the text they were written with, so 64-bit integers survive exactly. Object
/// members keep their order; setting an existing key replaces its value in place.

#include <cstdint>
#include <string>
#include <utility>
#include <vector>

namespace hexlm::json {

/// One JSON value. Copyable; not thread-safe.
class Value {
 public:
  enum class Type { kNull, kBool, kNumber, kString, kArray, kObject };

  Value() = default;
  explicit Value(bool b) : type_(Type::kBool), bool_(b) {}
  explicit Value(const char* s) : type_(Type::kString), text_(s) {}
  explicit Value(std::string s) : type_(Type::kString), text_(std::move(s)) {}
  static Value FromInt(int64_t n);
  static Value FromUint(uint64_t n);
  static Value Array();
  static Value Object();

  Type type() const { return type_; }
  bool IsNull() const { return type_ == Type::kNull; }
  bool IsBool() const { return type_ == Type::kBool; }
  bool IsNumber() const { return type_ == Type::kNumber; }
  bool IsString() const { return type_ == Type::kString; }
  bool IsArray() const { return type_ == Type::kArray; }
  bool IsObject() const { return type_ == Type::kObject; }

  bool AsBool() const { return bool_; }
  const std::string& AsString() const { return text_; }
  /// Reads an integer number, or a string holding one as the Protobuf JSON form writes 64-bit
  /// values. Fails on fractions, exponents, and values out of range.
  bool ToInt(int64_t& out) const;
  bool ToUint(uint64_t& out) const;

  const std::vector<Value>& Items() const { return items_; }
  void Push(Value v) { items_.push_back(std::move(v)); }
  const std::vector<std::pair<std::string, Value>>& Members() const { return members_; }
  void Set(const std::string& key, Value v);
  /// Returns the member named key, or nullptr. The pointer is invalidated by Set on this value.
  const Value* Get(const std::string& key) const;

  std::string Dump() const;
  /// Reads one JSON document into out. Trailing content, bad escapes, lone surrogates and
  /// nesting past 64 levels fail and leave out unchanged.
  static bool Parse(const std::string& text, Value& out);

 private:
  friend class Parser;
  void DumpTo(std::string& out) const;

  Type type_ = Type::kNull;
  bool bool_ = false;
  std::string text_;  // A string's value, or a number's text.
  std::vector<Value> items_;
  std::vector<std::pair<std::string, Value>> members_;
};

}

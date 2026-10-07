#pragma once

/// @file wire.h
/// @brief Protobuf wire format for the generated payload code.
///
/// Only what the terminal protocol needs: varints, length-delimited fields, and skipping the
/// fixed-width fields a decoder does not know. Groups are malformed input.

#include <cstddef>
#include <cstdint>
#include <string>
#include <vector>

namespace hexlm::pb {

/// Appends encoded fields to an owned buffer. Not thread-safe.
class Writer {
 public:
  void Varint(uint32_t field, uint64_t value) {
    Tag(field, 0);
    RawVarint(value);
  }
  void Bytes(uint32_t field, const std::string& value) {
    Tag(field, 2);
    RawVarint(value.size());
    buf_.append(value);
  }
  /// Appends a bare varint, as packed repeated fields carry them.
  void RawVarint(uint64_t value);
  const std::string& Data() const { return buf_; }

 private:
  void Tag(uint32_t field, uint32_t wire) {
    RawVarint((static_cast<uint64_t>(field) << 3) | wire);
  }
  std::string buf_;
};

/// One field as read. For a length-delimited field `bytes` points into the reader's input and
/// stays valid as long as that input does.
struct Field {
  uint32_t number = 0;
  uint32_t wire = 0;
  uint64_t varint = 0;            ///< Value of a varint field (wire 0).
  const uint8_t* bytes = nullptr;  ///< Payload of a length-delimited field (wire 2).
  size_t length = 0;
};

/// Walks the fields of one message without copying. The input must outlive the reader and
/// every Field it returns.
class Reader {
 public:
  Reader(const uint8_t* data, size_t size) : p_(data), end_(data + size) {}

  /// Reads the next field. Returns false at the end of input or on malformed input; Ok() tells
  /// the two apart. After a failure every later call returns false.
  bool Next(Field& f);
  bool Ok() const { return !bad_; }
  /// Where the next field starts; with the position before Next it bounds the raw field bytes.
  const uint8_t* Position() const { return p_; }

  /// Reads one varint at p and advances p past it. Fails on truncated input, on more than ten
  /// bytes, and on a tenth byte that overflows 64 bits.
  static bool ReadVarint(const uint8_t*& p, const uint8_t* end, uint64_t& out);

 private:
  const uint8_t* p_;
  const uint8_t* end_;
  bool bad_ = false;
};

/// Reads a map<string, string> entry. Returns false when the field is not length-delimited or
/// the entry is malformed; a missing key or value reads as empty.
bool DecodeMapEntry(const Field& f, std::string& key, std::string& value);

/// Appends a repeated numeric field written packed or one value at a time.
template <class T>
bool DecodeRepeatedVarint(const Field& f, std::vector<T>& out) {
  if (f.wire == 0) {
    out.push_back(static_cast<T>(f.varint));
    return true;
  }
  if (f.wire != 2) return false;
  const uint8_t* p = f.bytes;
  const uint8_t* end = f.bytes + f.length;
  while (p < end) {
    uint64_t value = 0;
    if (!Reader::ReadVarint(p, end, value)) return false;
    out.push_back(static_cast<T>(value));
  }
  return true;
}

template <class T>
std::string Serialize(const T& message) {
  Writer w;
  message.Encode(w);
  return w.Data();
}

/// Replaces message with what bytes decode to; on failure message holds a partial decode.
template <class T>
bool Parse(T& message, const std::string& bytes) {
  message = T{};
  return message.Decode(reinterpret_cast<const uint8_t*>(bytes.data()), bytes.size());
}

}

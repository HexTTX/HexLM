#include "pb/wire.h"

#include <utility>

namespace hexlm::pb {

void Writer::RawVarint(uint64_t value) {
  while (value >= 0x80) {
    buf_.push_back(static_cast<char>((value & 0x7F) | 0x80));
    value >>= 7;
  }
  buf_.push_back(static_cast<char>(value));
}

bool Reader::ReadVarint(const uint8_t*& p, const uint8_t* end, uint64_t& out) {
  out = 0;
  for (int i = 0; i < 10; i++) {
    if (p >= end) return false;
    uint8_t b = *p++;
    // The tenth byte holds only bit 63; anything more is an overflow protowire rejects too.
    if (i == 9 && b > 1) return false;
    out |= static_cast<uint64_t>(b & 0x7F) << (7 * i);
    if ((b & 0x80) == 0) return true;
  }
  return false;
}

bool Reader::Next(Field& f) {
  if (bad_ || p_ >= end_) return false;
  uint64_t tag = 0;
  if (!ReadVarint(p_, end_, tag) || (tag >> 3) == 0 || (tag >> 3) > 0x1FFFFFFF) {
    bad_ = true;
    return false;
  }
  f = Field{};
  f.number = static_cast<uint32_t>(tag >> 3);
  f.wire = static_cast<uint32_t>(tag & 7);
  switch (f.wire) {
    case 0:
      if (!ReadVarint(p_, end_, f.varint)) bad_ = true;
      break;
    case 1:
      if (end_ - p_ < 8) {
        bad_ = true;
      } else {
        p_ += 8;
      }
      break;
    case 2: {
      uint64_t length = 0;
      if (!ReadVarint(p_, end_, length) || length > static_cast<uint64_t>(end_ - p_)) {
        bad_ = true;
        break;
      }
      f.bytes = p_;
      f.length = static_cast<size_t>(length);
      p_ += length;
      break;
    }
    case 5:
      if (end_ - p_ < 4) {
        bad_ = true;
      } else {
        p_ += 4;
      }
      break;
    default:
      // Groups (3, 4) never appear in this protocol; 6 and 7 are not wire types.
      bad_ = true;
  }
  return !bad_;
}

bool DecodeMapEntry(const Field& f, std::string& key, std::string& value) {
  if (f.wire != 2) return false;
  Reader r(f.bytes, f.length);
  Field entry;
  while (r.Next(entry)) {
    if (entry.wire != 2) continue;
    std::string text(reinterpret_cast<const char*>(entry.bytes), entry.length);
    if (entry.number == 1) key = std::move(text);
    if (entry.number == 2) value = std::move(text);
  }
  return r.Ok();
}

}

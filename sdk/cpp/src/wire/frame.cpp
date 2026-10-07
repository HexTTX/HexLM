#include "wire/frame.h"

#include <utility>

namespace hexlm::wire {

namespace {

void AppendU64(std::string& out, uint64_t v) {
  for (int shift = 56; shift >= 0; shift -= 8) {
    out.push_back(static_cast<char>((v >> shift) & 0xFF));
  }
}

void AppendU16(std::string& out, uint16_t v) {
  out.push_back(static_cast<char>(v >> 8));
  out.push_back(static_cast<char>(v & 0xFF));
}

template <size_t N>
void AppendBytes(std::string& out, const std::array<uint8_t, N>& bytes) {
  out.append(reinterpret_cast<const char*>(bytes.data()), N);
}

uint64_t ReadU64(std::string_view s, size_t at) {
  uint64_t v = 0;
  for (size_t i = 0; i < 8; i++) v = (v << 8) | static_cast<uint8_t>(s[at + i]);
  return v;
}

template <size_t N>
void ReadBytes(std::string_view s, size_t at, std::array<uint8_t, N>& out) {
  for (size_t i = 0; i < N; i++) out[i] = static_cast<uint8_t>(s[at + i]);
}

}

std::string RequestHeader::SignedBytes() const {
  std::string b;
  b.reserve(kHeaderSize);
  b.append(kMagic);
  b.push_back(static_cast<char>(kVersion));
  b.push_back(static_cast<char>(flag));
  AppendU64(b, timestamp);
  AppendBytes(b, nonce);
  AppendU64(b, seq);
  return b;
}

std::string EncodeRequest(const RequestHeader& header, std::string_view payload) {
  std::string frame = header.SignedBytes();
  frame.reserve(kHeaderSize + payload.size());
  AppendBytes(frame, header.signature);
  frame.append(payload);
  return frame;
}

std::string ResponseHeader::SignedBytes() const {
  std::string b;
  b.reserve(kHeaderSize);
  b.append(kMagic);
  b.push_back(static_cast<char>(kVersion));
  b.push_back(static_cast<char>(status));
  AppendBytes(b, nonce_echo);
  AppendU64(b, srv_time);
  AppendU64(b, seq);
  return b;
}

ParseResult ParseResponse(std::string_view frame, ResponseHeader& header,
                          std::string_view& payload) {
  if (frame.size() < kHeaderSize || frame.substr(0, kMagic.size()) != kMagic) {
    return ParseResult::kNotFrame;
  }
  if (static_cast<uint8_t>(frame[4]) != kVersion) return ParseResult::kVersion;
  header.status = static_cast<uint8_t>(frame[5]);
  ReadBytes(frame, 6, header.nonce_echo);
  header.srv_time = ReadU64(frame, 22);
  header.seq = ReadU64(frame, 30);
  ReadBytes(frame, 38, header.signature);
  payload = frame.substr(kHeaderSize);
  return ParseResult::kOk;
}

bool BootAad(std::string_view signed_header, std::string_view software_id,
             std::string_view version_id, std::string& out) {
  if (software_id.size() > 0xFFFF || version_id.size() > 0xFFFF) return false;
  std::string b;
  b.reserve(signed_header.size() + 4 + software_id.size() + version_id.size());
  b.append(signed_header);
  AppendU16(b, static_cast<uint16_t>(software_id.size()));
  b.append(software_id);
  AppendU16(b, static_cast<uint16_t>(version_id.size()));
  b.append(version_id);
  out = std::move(b);
  return true;
}

Category CategoryOf(pb::Status status) {
  const auto s = static_cast<int32_t>(status);
  if (s == 0) return Category::kSuccess;
  if (s >= 1 && s <= 19) return Category::kFrameProtocol;
  if (s >= 20 && s <= 39) return Category::kAuthSession;
  if (s >= 40 && s <= 59) return Category::kBizLogic;
  if (s >= 60 && s <= 79) return Category::kRateRisk;
  return Category::kInternalError;
}

}

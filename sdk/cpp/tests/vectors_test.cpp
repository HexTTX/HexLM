// Checks everything the client computes against sdk/vectors, which the server and the Go SDK
// write and check too: a byte that differs here differs on the wire. Every associated data is
// rebuilt with the wire builders from the header fields and IDs next to it, so a wrong layout
// fails here rather than passing on bytes fed back from the file.
#include <array>
#include <string>

#include "crypto/hpke.h"
#include "crypto/keys.h"
#include "crypto/primitives.h"
#include "pb/term_pb.h"
#include "test.h"
#include "util/json.h"
#include "wire/frame.h"

namespace {

using hexlm::json::Value;
using hexlm::test::Unhex;

Value Load(const char* name) {
  Value v;
  const std::string text = hexlm::test::ReadFile(hexlm::test::VectorsDir() + "/" + name);
  if (!Value::Parse(text, v)) hexlm::test::Fail(__FILE__, __LINE__, std::string("parse ") + name);
  return v;
}

const Value* Find(const Value& root, const std::string& path) {
  const Value* v = &root;
  for (size_t start = 0; v;) {
    size_t dot = path.find('.', start);
    v = v->Get(path.substr(start, dot == std::string::npos ? std::string::npos : dot - start));
    if (dot == std::string::npos) break;
    start = dot + 1;
  }
  return v;
}

std::string Str(const Value& root, const std::string& path) {
  const Value* v = Find(root, path);
  if (!v || !v->IsString()) {
    hexlm::test::Fail(__FILE__, __LINE__, "vector field " + path);
    return {};
  }
  return v->AsString();
}

std::string Bytes(const Value& root, const std::string& path) { return Unhex(Str(root, path)); }

uint64_t U64(const Value& root, const std::string& path) {
  const Value* v = Find(root, path);
  uint64_t n = 0;
  if (!v || !v->IsNumber() || !v->ToUint(n)) {
    hexlm::test::Fail(__FILE__, __LINE__, "vector field " + path);
  }
  return n;
}

std::string Derived(std::string_view secret, std::string_view label, size_t n) {
  std::string out;
  HEXLM_CHECK(hexlm::crypto::Derive(secret, label, n, out));
  return out;
}

template <size_t N>
void CopyTo(const std::string& bytes, std::array<uint8_t, N>& out) {
  HEXLM_CHECK(bytes.size() == N);
  for (size_t i = 0; i < N && i < bytes.size(); i++) out[i] = static_cast<uint8_t>(bytes[i]);
}

// The daily request header a seal entry describes; its seq is the entry's seq.
hexlm::wire::RequestHeader RequestOf(const Value& v, const std::string& base) {
  hexlm::wire::RequestHeader h;
  h.flag = static_cast<uint8_t>(U64(v, base + ".flag"));
  h.timestamp = U64(v, base + ".timestamp");
  h.seq = U64(v, base + ".seq");
  CopyTo(Bytes(v, base + ".nonce"), h.nonce);
  return h;
}

// The daily response header a seal entry describes; its seq is the entry's seq.
hexlm::wire::ResponseHeader ResponseOf(const Value& v, const std::string& base) {
  hexlm::wire::ResponseHeader h;
  h.status = static_cast<uint8_t>(U64(v, base + ".status"));
  h.srv_time = U64(v, base + ".srv_time");
  h.seq = U64(v, base + ".seq");
  CopyTo(Bytes(v, base + ".nonce_echo"), h.nonce_echo);
  return h;
}

}

HEXLM_TEST(SessionKeysMatchVectors) {
  namespace c = hexlm::crypto;
  const Value v = Load("crypto_vectors.json");
  const std::string key = Bytes(v, "session.session_key");
  HEXLM_CHECK_HEX(Derived(key, c::kLabelKeyC2S, c::kAeadKeySize), Str(v, "session.key_c2s"));
  HEXLM_CHECK_HEX(Derived(key, c::kLabelKeyS2C, c::kAeadKeySize), Str(v, "session.key_s2c"));
  HEXLM_CHECK_HEX(Derived(key, c::kLabelIvC2S, c::kIvSize), Str(v, "session.iv_c2s"));
  HEXLM_CHECK_HEX(Derived(key, c::kLabelIvS2C, c::kIvSize), Str(v, "session.iv_s2c"));
  HEXLM_CHECK_HEX(Derived(key, c::kLabelRespMac, c::kMacSize), Str(v, "session.resp_mac_key"));

  c::Session session;
  HEXLM_REQUIRE(c::Session::Create(key, session));
  // Each daily seal's AAD is the 38 signed bytes of its own header.
  const std::string request_aad = RequestOf(v, "session.request").SignedBytes();
  HEXLM_CHECK_HEX(request_aad, Str(v, "session.request.aad"));
  std::string sealed;
  HEXLM_CHECK(session.SealRequest(U64(v, "session.request.seq"), request_aad,
                                  Bytes(v, "session.request.plaintext"), sealed));
  HEXLM_CHECK_HEX(sealed, Str(v, "session.request.ciphertext"));

  const std::string response_aad = ResponseOf(v, "session.response").SignedBytes();
  HEXLM_CHECK_HEX(response_aad, Str(v, "session.response.aad"));
  std::string opened;
  HEXLM_CHECK(session.OpenResponse(U64(v, "session.response.seq"), response_aad,
                                   Bytes(v, "session.response.ciphertext"), opened));
  HEXLM_CHECK_HEX(opened, Str(v, "session.response.plaintext"));
  // The response must not open at any other sequence number: the nonce binds the order.
  HEXLM_CHECK(!session.OpenResponse(U64(v, "session.response.seq") + 1, response_aad,
                                    Bytes(v, "session.response.ciphertext"), opened));

  const std::string input = Bytes(v, "session.mac_input");
  std::string request_mac, response_mac;
  HEXLM_CHECK(c::RequestMac(Bytes(v, "session.sign_key"), {input}, request_mac));
  HEXLM_CHECK_HEX(request_mac, Str(v, "session.request_mac"));
  // The MAC runs over the parts as if concatenated, however the caller splits them.
  HEXLM_CHECK(session.ResponseMac({input.substr(0, 3), input.substr(3)}, response_mac));
  HEXLM_CHECK_HEX(response_mac, Str(v, "session.response_mac"));
}

HEXLM_TEST(ReissueSealsMatchVectors) {
  namespace c = hexlm::crypto;
  namespace w = hexlm::wire;
  const Value v = Load("crypto_vectors.json");
  const std::string key = Bytes(v, "reissue.reissue_key");
  HEXLM_CHECK_HEX(Derived(key, c::kLabelReissueReq, c::kAeadKeySize), Str(v, "reissue.key_req"));
  HEXLM_CHECK_HEX(Derived(key, c::kLabelReissueResp, c::kAeadKeySize),
                  Str(v, "reissue.key_resp"));

  // The request seals its own header nonce under the boot AAD of that header.
  w::RequestHeader request;
  request.flag = static_cast<uint8_t>(U64(v, "reissue.flag"));
  request.timestamp = U64(v, "reissue.timestamp");
  CopyTo(Bytes(v, "reissue.nonce"), request.nonce);
  std::string nonce_aad;
  HEXLM_REQUIRE(w::BootAad(request.SignedBytes(), Str(v, "reissue.software_id"),
                           Str(v, "reissue.version_id"), nonce_aad));
  HEXLM_CHECK_HEX(nonce_aad, Str(v, "reissue.nonce_aad"));
  std::string nonce_cipher, envelope;
  HEXLM_CHECK(c::SealReissueNonce(key, nonce_aad,
                                  std::string(request.nonce.begin(), request.nonce.end()),
                                  nonce_cipher));
  HEXLM_CHECK_HEX(nonce_cipher, Str(v, "reissue.nonce_cipher"));

  // The envelope is bound to the signed bytes of the response header echoing that nonce.
  w::ResponseHeader response;
  response.status = static_cast<uint8_t>(U64(v, "reissue.status"));
  response.nonce_echo = request.nonce;
  response.srv_time = U64(v, "reissue.srv_time");
  const std::string envelope_aad = response.SignedBytes();
  HEXLM_CHECK_HEX(envelope_aad, Str(v, "reissue.envelope_aad"));
  HEXLM_CHECK(c::OpenReissueEnvelope(key, envelope_aad, Bytes(v, "reissue.envelope"), envelope));
  HEXLM_CHECK_HEX(envelope, Str(v, "reissue.envelope_plain"));
}

HEXLM_TEST(VersionKeyAndBootSignatureMatchVectors) {
  namespace c = hexlm::crypto;
  const Value v = Load("crypto_vectors.json");
  c::VersionKey key;
  HEXLM_REQUIRE(c::ParsePublicKey(Str(v, "version.public_key"), key));
  HEXLM_CHECK_HEX(key.sign_public, Str(v, "version.ed25519_public"));
  HEXLM_CHECK_HEX(key.exchange_public, Str(v, "version.x25519_public"));

  std::string exchange_public;
  HEXLM_CHECK(c::X25519PublicKey(Bytes(v, "version.x25519_private"), exchange_public));
  HEXLM_CHECK_HEX(exchange_public, Str(v, "version.x25519_public"));

  const std::string header = Bytes(v, "version.signed_header");
  const std::string signed_payload = Bytes(v, "version.signed_payload");
  HEXLM_CHECK(c::VerifyBootResp(key.sign_public, header, signed_payload));
  std::string rest, sig;
  HEXLM_REQUIRE(c::CutSig(signed_payload, rest, sig));
  HEXLM_CHECK_HEX(rest, Str(v, "version.unsigned_payload"));

  // A signature over a different header, or a flipped payload byte, must not verify.
  std::string other_header = header;
  other_header[5] = static_cast<char>(other_header[5] ^ 1);
  HEXLM_CHECK(!c::VerifyBootResp(key.sign_public, other_header, signed_payload));
  std::string flipped = signed_payload;
  flipped.back() = static_cast<char>(flipped.back() ^ 1);
  HEXLM_CHECK(!c::VerifyBootResp(key.sign_public, header, flipped));

  // The generated encoder writes what Go's proto.Marshal wrote for the same message.
  hexlm::pb::FirstAuthResp resp;
  resp.key_envelope = "key envelope";
  resp.latest_version_id = "vr3Nd8FgTq1WbKs6Jc";
  HEXLM_CHECK_HEX(hexlm::pb::Serialize(resp), Str(v, "version.unsigned_payload"));
  hexlm::pb::FirstAuthResp decoded;
  HEXLM_REQUIRE(hexlm::pb::Parse(decoded, signed_payload));
  HEXLM_CHECK(decoded.sig.size() == c::kEd25519SignatureSize);
  HEXLM_CHECK(decoded.key_envelope == resp.key_envelope);
  HEXLM_CHECK(decoded.latest_version_id == resp.latest_version_id);
}

HEXLM_TEST(HpkeOpensVectors) {
  namespace c = hexlm::crypto;
  const Value v = Load("crypto_vectors.json");
  for (const char* entry : {"identity", "envelope"}) {
    const std::string base = entry;
    std::string plain;
    HEXLM_CHECK(c::HpkeOpen(Bytes(v, base + ".private_key"), Str(v, base + ".info"),
                                   Bytes(v, base + ".aad"), Bytes(v, base + ".ciphertext"),
                                   plain));
    HEXLM_CHECK_HEX(plain, Str(v, base + ".plaintext"));
  }
}

HEXLM_TEST(FrameHeadersMatchVectors) {
  namespace w = hexlm::wire;
  const Value v = Load("frame_vectors.json");

  w::RequestHeader req;
  req.flag = static_cast<uint8_t>(U64(v, "request.flag"));
  req.timestamp = U64(v, "request.timestamp");
  req.seq = U64(v, "request.seq");
  CopyTo(Bytes(v, "request.nonce"), req.nonce);
  CopyTo(Bytes(v, "request.signature"), req.signature);
  HEXLM_CHECK_HEX(w::EncodeRequest(req, Bytes(v, "request.payload")), Str(v, "request.frame"));

  const std::string frame = Bytes(v, "response.frame");
  w::ResponseHeader resp;
  std::string_view payload;
  HEXLM_REQUIRE(w::ParseResponse(frame, resp, payload) == w::ParseResult::kOk);
  HEXLM_CHECK(resp.status == U64(v, "response.status"));
  HEXLM_CHECK_HEX(std::string(resp.nonce_echo.begin(), resp.nonce_echo.end()),
                  Str(v, "response.nonce_echo"));
  HEXLM_CHECK(resp.srv_time == U64(v, "response.srv_time"));
  HEXLM_CHECK(resp.seq == U64(v, "response.seq"));
  HEXLM_CHECK_HEX(std::string(resp.signature.begin(), resp.signature.end()),
                  Str(v, "response.signature"));
  HEXLM_CHECK_HEX(payload, Str(v, "response.payload"));
  HEXLM_CHECK_HEX(resp.SignedBytes(), hexlm::test::Hex(frame.substr(0, w::kSignedHeaderSize)));

  const std::string signed_header = req.SignedBytes();
  HEXLM_CHECK_HEX(signed_header, Str(v, "boot_aad.signed_header"));
  std::string aad;
  HEXLM_CHECK(w::BootAad(signed_header, Str(v, "boot_aad.software_id"),
                         Str(v, "boot_aad.version_id"), aad));
  HEXLM_CHECK_HEX(aad, Str(v, "boot_aad.aad"));
}

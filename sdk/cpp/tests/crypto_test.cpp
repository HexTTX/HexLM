// Behavior of the crypto layer the vectors do not pin: CNG's X25519 against an independent
// implementation, failure paths, and the limits the protocol relies on.
#include <string>
#include <utility>

#include "crypto/hpke.h"
#include "crypto/keys.h"
#include "crypto/primitives.h"
#include "monocypher.h"
#include "monocypher-ed25519.h"
#include "pb/wire.h"
#include "test.h"
#include "wire/frame.h"

namespace {

namespace c = hexlm::crypto;

std::string Random(size_t n) {
  std::string out(n, '\0');
  HEXLM_CHECK(c::RandomBytes(out.data(), out.size()));
  return out;
}

const uint8_t* U8(const std::string& s) { return reinterpret_cast<const uint8_t*>(s.data()); }

}

// CNG's Curve25519 needs byte reversal and clamping to match RFC 7748; Monocypher does not.
HEXLM_TEST(X25519MatchesMonocypher) {
  for (int i = 0; i < 64; i++) {
    const std::string a = Random(32), b = Random(32);
    std::string a_pub, b_pub, shared;
    HEXLM_REQUIRE(c::X25519PublicKey(a, a_pub));
    HEXLM_REQUIRE(c::X25519PublicKey(b, b_pub));
    HEXLM_REQUIRE(c::X25519(a, b_pub, shared));

    std::string want_pub(32, '\0'), want_shared(32, '\0');
    hexlm_monocypher::crypto_x25519_public_key(reinterpret_cast<uint8_t*>(want_pub.data()), U8(a));
    hexlm_monocypher::crypto_x25519(reinterpret_cast<uint8_t*>(want_shared.data()), U8(a),
                                    U8(b_pub));
    HEXLM_CHECK_HEX(a_pub, hexlm::test::Hex(want_pub));
    HEXLM_CHECK_HEX(shared, hexlm::test::Hex(want_shared));
  }
}

HEXLM_TEST(X25519RejectsBadKeys) {
  std::string shared;
  const std::string a = Random(32);
  HEXLM_CHECK(!c::X25519(a, std::string(32, '\0'), shared));
  HEXLM_CHECK(!c::X25519(a, std::string(31, '\x09'), shared));
  HEXLM_CHECK(!c::X25519(std::string(31, '\x01'), std::string(32, '\x09'), shared));
}

HEXLM_TEST(AesGcmRejectsTampering) {
  const std::string key = Random(16), nonce = Random(12);
  std::string sealed, opened = "untouched";
  HEXLM_REQUIRE(c::AesGcmSeal(key, nonce, "aad", "plaintext", sealed));
  HEXLM_CHECK(sealed.size() == 9 + c::kAesGcmTagSize);
  for (size_t i = 0; i < sealed.size(); i++) {
    std::string bad = sealed;
    bad[i] = static_cast<char>(bad[i] ^ 0x01);
    HEXLM_CHECK(!c::AesGcmOpen(key, nonce, "aad", bad, opened));
  }
  HEXLM_CHECK(!c::AesGcmOpen(key, nonce, "aaD", sealed, opened));
  HEXLM_CHECK(!c::AesGcmOpen(key, nonce, "aad", sealed.substr(0, 15), opened));
  HEXLM_CHECK(opened == "untouched");

  std::string empty_sealed, empty_opened = "x";
  HEXLM_REQUIRE(c::AesGcmSeal(key, nonce, "", "", empty_sealed));
  HEXLM_CHECK(empty_sealed.size() == c::kAesGcmTagSize);
  HEXLM_CHECK(c::AesGcmOpen(key, nonce, "", empty_sealed, empty_opened));
  HEXLM_CHECK(empty_opened.empty());
  HEXLM_CHECK(!c::AesGcmSeal(Random(15), nonce, "", "x", sealed));
  HEXLM_CHECK(!c::AesGcmSeal(key, Random(11), "", "x", sealed));
}

HEXLM_TEST(HpkeRoundTripsAndBindsContext) {
  const std::string recipient = Random(32);
  std::string recipient_pub;
  HEXLM_REQUIRE(c::X25519PublicKey(recipient, recipient_pub));
  std::string sealed, again, opened;
  HEXLM_REQUIRE(c::HpkeSeal(recipient_pub, c::kInfoBoot, "aad", "identity", sealed));
  HEXLM_REQUIRE(c::HpkeSeal(recipient_pub, c::kInfoBoot, "aad", "identity", again));
  // A fresh ephemeral key per seal: equal inputs never give equal ciphertexts.
  HEXLM_CHECK(sealed != again);
  HEXLM_CHECK(sealed.size() == c::kHpkeEncSize + 8 + c::kAesGcmTagSize);
  HEXLM_CHECK(c::HpkeOpen(recipient, c::kInfoBoot, "aad", sealed, opened));
  HEXLM_CHECK(opened == "identity");

  HEXLM_CHECK(!c::HpkeOpen(recipient, c::kInfoEnvelope, "aad", sealed, opened));
  HEXLM_CHECK(!c::HpkeOpen(recipient, c::kInfoBoot, "aae", sealed, opened));
  HEXLM_CHECK(!c::HpkeOpen(Random(32), c::kInfoBoot, "aad", sealed, opened));
  std::string bad_enc = sealed;
  bad_enc[0] = static_cast<char>(bad_enc[0] ^ 0x01);
  HEXLM_CHECK(!c::HpkeOpen(recipient, c::kInfoBoot, "aad", bad_enc, opened));
  HEXLM_CHECK(!c::HpkeOpen(recipient, c::kInfoBoot, "aad", sealed.substr(0, 31), opened));
}

// RFC 9180 appendix A.1.1: DHKEM(X25519, HKDF-SHA256), HKDF-SHA256, AES-128-GCM, base mode,
// the one suite the protocol uses. Seal shares the KEM and key schedule checked here.
HEXLM_TEST(HpkeMatchesRfc9180A11) {
  using hexlm::test::Unhex;
  const std::string sk_e = Unhex("52c4a758a802cd8b936eceea314432798d5baf2d7e9235dc084ab1b9cfa2f736");
  const std::string sk_r = Unhex("4612c550263fc8ad58375df3f557aac531d26850903e55a9f23f21d8534e8ac8");
  std::string pk;
  HEXLM_REQUIRE(c::X25519PublicKey(sk_e, pk));
  HEXLM_CHECK_HEX(pk, "37fda3567bdbd628e88668c3c8d7e97d1d1253b6d4ea6d44c150f741f1bf4431");
  HEXLM_REQUIRE(c::X25519PublicKey(sk_r, pk));
  HEXLM_CHECK_HEX(pk, "3948cfe0ad1ddb695d780e59077195da6c56506b027329794ab02bca80815c4d");

  const std::string info = Unhex("4f6465206f6e2061204772656369616e2055726e");
  const std::string enc = Unhex("37fda3567bdbd628e88668c3c8d7e97d1d1253b6d4ea6d44c150f741f1bf4431");
  const std::string ct = Unhex(
      "f938558b5d72f1a23810b4be2ab4f84331acc02fc97babc53a52ae8218a355a96d8770ac83d07bea87e13c512a");
  std::string pt;
  HEXLM_REQUIRE(c::HpkeOpen(sk_r, info, Unhex("436f756e742d30"), enc + ct, pt));
  HEXLM_CHECK_HEX(pt, "4265617574792069732074727574682c20747275746820626561757479");
}

HEXLM_TEST(SessionStopsAtSequenceLimit) {
  c::Session session;
  HEXLM_REQUIRE(c::Session::Create(Random(c::kSecretSize), session));
  std::string out;
  HEXLM_CHECK(session.SealRequest(c::kSeqLimit - 1, "", "x", out));
  HEXLM_CHECK(!session.SealRequest(c::kSeqLimit, "", "x", out));
  std::string opened;
  HEXLM_CHECK(!session.OpenResponse(c::kSeqLimit, "", out, opened));
  c::Session wrong;
  HEXLM_CHECK(!c::Session::Create(Random(31), wrong));
  // A moved-from session holds no keys and can no longer seal.
  c::Session moved = std::move(session);
  HEXLM_CHECK(moved.SealRequest(1, "", "x", out));
  HEXLM_CHECK(!session.SealRequest(1, "", "x", out));
}

HEXLM_TEST(CutSigKeepsOtherFieldsAndRejectsOddSigs) {
  hexlm::pb::Writer w;
  w.Bytes(2, "envelope");
  w.Bytes(1, std::string(64, 's'));
  w.Varint(9, 300);
  std::string rest, sig;
  HEXLM_REQUIRE(c::CutSig(w.Data(), rest, sig));
  hexlm::pb::Writer want;
  want.Bytes(2, "envelope");
  want.Varint(9, 300);
  HEXLM_CHECK_HEX(rest, hexlm::test::Hex(want.Data()));
  HEXLM_CHECK(sig == std::string(64, 's'));

  hexlm::pb::Writer twice;
  twice.Bytes(1, "a");
  twice.Bytes(1, "b");
  HEXLM_CHECK(!c::CutSig(twice.Data(), rest, sig));
  hexlm::pb::Writer as_varint;
  as_varint.Varint(1, 5);
  HEXLM_CHECK(!c::CutSig(as_varint.Data(), rest, sig));
  HEXLM_CHECK(!c::CutSig(want.Data(), rest, sig));
  HEXLM_CHECK(!c::CutSig(w.Data().substr(0, w.Data().size() - 1), rest, sig));
}

HEXLM_TEST(ParsePublicKeyIsStrict) {
  c::VersionKey key;
  const std::string body(86, 'A');  // 64 zero bytes; the last quantum carries padding.
  HEXLM_CHECK(c::ParsePublicKey("hlmv1:" + body + "==", key));
  HEXLM_CHECK(key.sign_public == std::string(32, '\0'));
  HEXLM_CHECK(!c::ParsePublicKey("hlmv2:" + body + "==", key));
  HEXLM_CHECK(!c::ParsePublicKey("hlmv1:" + body, key));
  // Non-zero bits under the padding decode loosely elsewhere but not here.
  HEXLM_CHECK(!c::ParsePublicKey("hlmv1:" + std::string(85, 'A') + "B==", key));
  HEXLM_CHECK(!c::ParsePublicKey("hlmv1:" + std::string(84, 'A') + "====", key));
}

HEXLM_TEST(DogMessageLayout) {
  const std::string m = c::DogSignedMessage(std::string(16, 'n'), std::string(32, 'r'),
                                            0x0102030405060708ULL);
  HEXLM_CHECK(m.size() == c::kDogMessageSize);
  HEXLM_CHECK_HEX(m.substr(48), "0102030405060708");
  HEXLM_CHECK(m.substr(0, 16) == std::string(16, 'n'));
}

HEXLM_TEST(FrameRejectsForeignBytesAndClassifiesStatus) {
  namespace w = hexlm::wire;
  w::ResponseHeader header;
  std::string_view payload;
  std::string frame(w::kHeaderSize, '\0');
  frame.replace(0, 4, "HLMX");
  frame[4] = 1;
  HEXLM_CHECK(w::ParseResponse(frame, header, payload) == w::ParseResult::kOk);
  HEXLM_CHECK(payload.empty());
  HEXLM_CHECK(w::ParseResponse(std::string_view(frame).substr(0, w::kHeaderSize - 1), header,
                               payload) == w::ParseResult::kNotFrame);
  std::string other = frame;
  other[0] = 'X';
  HEXLM_CHECK(w::ParseResponse(other, header, payload) == w::ParseResult::kNotFrame);
  other = frame;
  other[4] = 2;
  HEXLM_CHECK(w::ParseResponse(other, header, payload) == w::ParseResult::kVersion);

  std::string aad;
  HEXLM_CHECK(!w::BootAad("", std::string(0x10000, 'x'), "v", aad));
  HEXLM_CHECK(w::BootAad("", std::string(0xFFFF, 'x'), "v", aad));

  using hexlm::pb::Status;
  const auto at = [](int s) { return w::CategoryOf(static_cast<Status>(s)); };
  HEXLM_CHECK(at(0) == w::Category::kSuccess);
  HEXLM_CHECK(at(1) == w::Category::kFrameProtocol && at(19) == w::Category::kFrameProtocol);
  HEXLM_CHECK(at(20) == w::Category::kAuthSession && at(39) == w::Category::kAuthSession);
  HEXLM_CHECK(at(40) == w::Category::kBizLogic && at(59) == w::Category::kBizLogic);
  HEXLM_CHECK(at(60) == w::Category::kRateRisk && at(79) == w::Category::kRateRisk);
  HEXLM_CHECK(at(80) == w::Category::kInternalError && at(255) == w::Category::kInternalError);
}

HEXLM_TEST(SealReissueNonceDerivesDistinctIvsPerRequest) {
  const std::string key = Random(c::kSecretSize);
  const std::string nonce_a(16, '\x11');
  const std::string nonce_b(16, '\x22');
  std::string ct_a, ct_b, ct_aad;
  HEXLM_REQUIRE(c::SealReissueNonce(key, "boot aad 1", nonce_a, ct_a));
  HEXLM_REQUIRE(c::SealReissueNonce(key, "boot aad 1", nonce_b, ct_b));
  HEXLM_REQUIRE(c::SealReissueNonce(key, "boot aad 2", nonce_a, ct_aad));
  HEXLM_CHECK(ct_a.size() == c::kIvSize + nonce_a.size() + c::kAesGcmTagSize);
  HEXLM_CHECK(ct_a.substr(0, c::kIvSize) != ct_b.substr(0, c::kIvSize));
  HEXLM_CHECK(ct_a.substr(0, c::kIvSize) != ct_aad.substr(0, c::kIvSize));
}

HEXLM_TEST(CutFieldHandlesPresentAbsentAndMalformed) {
  hexlm::pb::Writer w;
  w.Varint(1, 12345);
  w.Bytes(17, std::string(64, 'q'));
  w.Bytes(15, "https://lm.example.com/cb");
  std::string rest, val;
  HEXLM_REQUIRE(c::CutField(w.Data(), c::kRejectSigField, rest, val));
  HEXLM_CHECK(val == std::string(64, 'q'));
  hexlm::pb::Writer want;
  want.Varint(1, 12345);
  want.Bytes(15, "https://lm.example.com/cb");
  HEXLM_CHECK_HEX(rest, hexlm::test::Hex(want.Data()));

  // Absent field returns true with empty value and leaves bytes intact.
  val = "stale";
  HEXLM_REQUIRE(c::CutField(want.Data(), c::kRejectSigField, rest, val));
  HEXLM_CHECK(val.empty());
  HEXLM_CHECK_HEX(rest, hexlm::test::Hex(want.Data()));

  // Duplicate field, non-bytes wire type, or truncated bytes fail.
  hexlm::pb::Writer dup;
  dup.Bytes(17, "a");
  dup.Bytes(17, "b");
  HEXLM_CHECK(!c::CutField(dup.Data(), 17, rest, val));
  hexlm::pb::Writer bad_wire;
  bad_wire.Varint(17, 9);
  HEXLM_CHECK(!c::CutField(bad_wire.Data(), 17, rest, val));
  HEXLM_CHECK(!c::CutField(w.Data().substr(0, w.Data().size() - 1), 17, rest, val));
}

HEXLM_TEST(SignedTokenVerifiersEnforceDomainSeparationAndRejectSig) {
  uint8_t seed[32] = {7, 8, 9};
  uint8_t secret[64] = {}, pub_raw[32] = {};
  hexlm_monocypher::crypto_ed25519_key_pair(secret, pub_raw, seed);
  const std::string pub(reinterpret_cast<char*>(pub_raw), sizeof pub_raw);

  auto sign_msg = [&](std::string_view msg) {
    uint8_t sig[64] = {};
    hexlm_monocypher::crypto_ed25519_sign(
        sig, secret, reinterpret_cast<const uint8_t*>(msg.data()), msg.size());
    return std::string(reinterpret_cast<char*>(sig), sizeof sig);
  };

  const std::string payload = "token-bytes-123";
  const std::string lease_sig = sign_msg(std::string(c::kLeasePrefix) + payload);
  const std::string grace_sig = sign_msg(std::string(c::kGracePrefix) + payload);
  const std::string func_sig = sign_msg(std::string(c::kFuncCallerPrefix) + payload);

  HEXLM_CHECK(c::VerifyLease(pub, payload, lease_sig));
  HEXLM_CHECK(!c::VerifyLease(pub, payload, grace_sig));
  HEXLM_CHECK(!c::VerifyLease(pub, payload + "x", lease_sig));

  HEXLM_CHECK(c::VerifyGraceGrant(pub, payload, grace_sig));
  HEXLM_CHECK(!c::VerifyGraceGrant(pub, payload, lease_sig));
  HEXLM_CHECK(!c::VerifyGraceGrant(pub, payload, func_sig));

  HEXLM_CHECK(c::VerifyFuncCallerToken(pub, payload, func_sig));
  HEXLM_CHECK(!c::VerifyFuncCallerToken(pub, payload, lease_sig));
  HEXLM_CHECK(!c::VerifyFuncCallerToken(pub, payload, grace_sig));

  // RejectPayload.sig verification: absent sig sets present=false and returns true.
  const std::string hdr(38, '\x42');
  hexlm::pb::Writer unsigned_rej;
  unsigned_rej.Varint(1, 999);
  unsigned_rej.Bytes(15, "https://lm.example.com/cb");
  bool present = true;
  HEXLM_CHECK(c::VerifyReject(pub, hdr, unsigned_rej.Data(), present));
  HEXLM_CHECK(!present);

  // Signed reject verifies over "hexlm/reject/v1\0" || signed_header || raw_without_field_17.
  const std::string rej_sig =
      sign_msg(std::string(c::kRejectPrefix) + hdr + unsigned_rej.Data());
  hexlm::pb::Writer signed_rej;
  signed_rej.Varint(1, 999);
  signed_rej.Bytes(15, "https://lm.example.com/cb");
  signed_rej.Bytes(c::kRejectSigField, rej_sig);
  present = false;
  HEXLM_CHECK(c::VerifyReject(pub, hdr, signed_rej.Data(), present));
  HEXLM_CHECK(present);

  // Tampered header or payload must fail with present=true.
  std::string bad_hdr = hdr;
  bad_hdr[5] ^= 0x01;
  HEXLM_CHECK(!c::VerifyReject(pub, bad_hdr, signed_rej.Data(), present));
  HEXLM_CHECK(present);

  hexlm::pb::Writer tampered_rej;
  tampered_rej.Varint(1, 1000);
  tampered_rej.Bytes(15, "https://lm.example.com/cb");
  tampered_rej.Bytes(c::kRejectSigField, rej_sig);
  HEXLM_CHECK(!c::VerifyReject(pub, hdr, tampered_rej.Data(), present));
  HEXLM_CHECK(present);
}

HEXLM_TEST(DogMessageV2LayoutBindsSoftwareAndVersionIds) {
  const std::string nonce(16, 'n');
  const std::string reply_pub(32, 'r');
  const std::string m =
      c::DogSignedMessageV2("Hex5d6e7f80", "vrATvKTH4U", nonce, reply_pub, 0x0102030405060708ULL);
  std::string want("hexlm/dog-auth/v2\0", 18);
  want += "Hex5d6e7f80";
  want.push_back('\0');
  want += "vrATvKTH4U";
  want.push_back('\0');
  want += nonce;
  want += reply_pub;
  want += std::string("\x01\x02\x03\x04\x05\x06\x07\x08", 8);
  HEXLM_CHECK_HEX(m, hexlm::test::Hex(want));
}

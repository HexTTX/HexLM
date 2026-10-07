// The generated payload code: wire edge cases protowire also rejects, and the JSON form the C
// interface hands to hosts.
#include <cstdint>
#include <string>

#include "pb/term_pb.h"
#include "pb/wire.h"
#include "test.h"
#include "util/json.h"

namespace pb = hexlm::pb;
using hexlm::json::Value;

HEXLM_TEST(VarintBoundsMatchProtowire) {
  auto read = [](const std::string& bytes, uint64_t& out) {
    const auto* p = reinterpret_cast<const uint8_t*>(bytes.data());
    return pb::Reader::ReadVarint(p, p + bytes.size(), out);
  };
  uint64_t v = 0;
  HEXLM_CHECK(read(std::string(9, '\xff') + "\x01", v) && v == UINT64_MAX);
  HEXLM_CHECK(!read(std::string(9, '\xff') + "\x02", v));
  HEXLM_CHECK(!read(std::string(10, '\xff') + "\x00", v));
  HEXLM_CHECK(!read("\x80", v));

  pb::Writer w;
  w.RawVarint(UINT64_MAX);
  HEXLM_CHECK(read(w.Data(), v) && v == UINT64_MAX);
}

HEXLM_TEST(DecodeSkipsUnknownFieldsAndRejectsGroups) {
  pb::Writer w;
  w.Bytes(2, "envelope");
  std::string known = w.Data();
  // Field 20 as fixed64 and field 21 as fixed32, which no message here declares.
  std::string with_unknown = known + "\xa1\x01" + std::string(8, 'x') + "\xad\x01" +
                             std::string(4, 'y');
  pb::FirstAuthResp resp;
  HEXLM_CHECK(pb::Parse(resp, with_unknown));
  HEXLM_CHECK(resp.key_envelope == "envelope");
  HEXLM_CHECK(!pb::Parse(resp, known + "\xa3\x01"));          // Start group.
  HEXLM_CHECK(!pb::Parse(resp, known + "\xa1\x01" "short"));  // Truncated fixed64.
  HEXLM_CHECK(!pb::Parse(resp, std::string("\x12\x05" "abc", 5)));  // Length past the end.
  HEXLM_CHECK(!pb::Parse(resp, std::string("\x10\x01", 2)));  // key_envelope as a varint.
}

HEXLM_TEST(OneofMemberClearsItsSiblings) {
  pb::IdentityPlain plain;
  plain.account = pb::AccountIdentity{};
  plain.account->user_name = "alice";
  plain.one_card = pb::OneCardIdentity{};
  plain.one_card->card_number = "card";
  // Encoding both is a caller bug; on the wire the later field wins, as in Go.
  pb::IdentityPlain decoded;
  HEXLM_REQUIRE(pb::Parse(decoded, pb::Serialize(plain)));
  HEXLM_CHECK(!decoded.account.has_value());
  HEXLM_CHECK(decoded.one_card && decoded.one_card->card_number == "card");
}

HEXLM_TEST(JsonFormRoundTripsEveryFieldShape) {
  pb::KeyEnvelopePlain env;
  env.session_key = std::string("\x00\x01\xfe\xff", 4);
  env.session_id = "se1";
  env.heartbeat_interval_ms = UINT64_MAX;
  env.rights_snapshot = pb::RightsSnapshot{};
  env.rights_snapshot->active_tier = pb::TimeTier::kCustom;
  env.rights_snapshot->coin_balance = -5;
  env.rights_snapshot->feat_codes = {"a", "b"};
  env.rights_snapshot->time_valid = false;

  const Value json = env.ToJson();
  const std::string text = json.Dump();
  // Bytes travel as base64 and 64-bit integers keep every digit.
  HEXLM_CHECK(text.find(R"("session_key":"AAH+/w==")") != std::string::npos);
  HEXLM_CHECK(text.find(R"("heartbeat_interval_ms":18446744073709551615)") != std::string::npos);
  // An unset optional is left out; a set one is written even at its zero value.
  HEXLM_CHECK(text.find("expires_at") == std::string::npos);
  HEXLM_CHECK(text.find(R"("time_valid":false)") != std::string::npos);

  Value parsed;
  HEXLM_REQUIRE(Value::Parse(text, parsed));
  pb::KeyEnvelopePlain back;
  HEXLM_REQUIRE(back.FromJson(parsed));
  HEXLM_CHECK(pb::Serialize(back) == pb::Serialize(env));

  pb::CredStoreReq cred;
  cred.key = "k";
  cred.fields = {{"user", "u"}, {"pass", "p"}};
  pb::CredStoreReq cred_back;
  HEXLM_REQUIRE(cred_back.FromJson(cred.ToJson()));
  HEXLM_CHECK(cred_back.fields == cred.fields);
  pb::CredStoreReq cred_wire;
  HEXLM_REQUIRE(pb::Parse(cred_wire, pb::Serialize(cred)));
  HEXLM_CHECK(cred_wire.fields == cred.fields);
}

HEXLM_TEST(FromJsonRejectsWrongTypes) {
  pb::KeyEnvelopePlain env;
  Value v;
  HEXLM_REQUIRE(Value::Parse(R"({"session_key":"not base64!"})", v));
  HEXLM_CHECK(!env.FromJson(v));
  HEXLM_REQUIRE(Value::Parse(R"({"session_ttl_ms":-1})", v));
  HEXLM_CHECK(!env.FromJson(v));
  HEXLM_REQUIRE(Value::Parse(R"({"promo_opt_out":"yes"})", v));
  HEXLM_CHECK(!env.FromJson(v));
  // Unknown keys and nulls leave the defaults alone.
  HEXLM_REQUIRE(Value::Parse(R"({"someday_field":1,"session_id":null})", v));
  pb::KeyEnvelopePlain fresh;
  HEXLM_CHECK(fresh.FromJson(v));
  HEXLM_CHECK(fresh.session_id.empty());
}

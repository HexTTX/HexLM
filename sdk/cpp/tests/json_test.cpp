// The JSON the C interface speaks: exact 64-bit integers, strict input, strict base64.
#include <cstdint>
#include <string>

#include "test.h"
#include "util/base64.h"
#include "util/json.h"

using hexlm::json::Value;

HEXLM_TEST(JsonKeepsSixtyFourBitIntegersExact) {
  Value v;
  HEXLM_REQUIRE(Value::Parse(R"({"u":18446744073709551615,"i":-9223372036854775808,"s":"42"})", v));
  uint64_t u = 0;
  int64_t i = 0;
  HEXLM_CHECK(v.Get("u")->ToUint(u) && u == UINT64_MAX);
  HEXLM_CHECK(v.Get("i")->ToInt(i) && i == INT64_MIN);
  // Protobuf JSON writes 64-bit values as strings; both forms read.
  HEXLM_CHECK(v.Get("s")->ToInt(i) && i == 42);
  HEXLM_CHECK(v.Dump() == R"({"u":18446744073709551615,"i":-9223372036854775808,"s":"42"})");

  Value n;
  HEXLM_REQUIRE(Value::Parse("[18446744073709551616, 9223372036854775808, 1.5, 1e3, -1]", n));
  HEXLM_CHECK(!n.Items()[0].ToUint(u));
  HEXLM_CHECK(!n.Items()[1].ToInt(i));
  HEXLM_CHECK(!n.Items()[2].ToInt(i));
  HEXLM_CHECK(!n.Items()[3].ToInt(i));
  HEXLM_CHECK(!n.Items()[4].ToUint(u));
}

HEXLM_TEST(JsonStringsAndStrictness) {
  Value v;
  HEXLM_REQUIRE(Value::Parse(R"(["\u4e2d\ud83d\ude00\n\"", "tab\there"])", v));
  HEXLM_CHECK(v.Items()[0].AsString() == "\xe4\xb8\xad\xf0\x9f\x98\x80\n\"");
  HEXLM_CHECK(v.Dump() == "[\"\xe4\xb8\xad\xf0\x9f\x98\x80\\n\\\"\",\"tab\\there\"]");

  for (const char* bad : {R"("\ud83d")", R"("\ude00")", "\"raw\x01\"", "[1,]", "{\"a\":1}x",
                          "01", "-", "1.", "tru", "{\"a\" 1}", ""}) {
    Value out = Value(true);
    HEXLM_CHECK(!Value::Parse(bad, out));
    HEXLM_CHECK(out.IsBool());
  }
  std::string deep(65, '[');
  deep += std::string(65, ']');
  HEXLM_CHECK(!Value::Parse(deep, v));
  std::string ok_depth(64, '[');
  ok_depth += std::string(64, ']');
  HEXLM_CHECK(Value::Parse(ok_depth, v));
}

HEXLM_TEST(JsonObjectsKeepOrderAndReplaceInPlace) {
  Value o = Value::Object();
  o.Set("b", Value::FromInt(1));
  o.Set("a", Value("x"));
  o.Set("b", Value(false));
  HEXLM_CHECK(o.Dump() == R"({"b":false,"a":"x"})");
  HEXLM_CHECK(o.Get("missing") == nullptr);
}

HEXLM_TEST(Base64IsStandardAndStrict) {
  using hexlm::util::Base64Decode;
  using hexlm::util::Base64Encode;
  const std::string raw("\x00\xff\x10hexlm", 8);
  for (size_t n = 0; n <= raw.size(); n++) {
    std::string back;
    HEXLM_CHECK(Base64Decode(Base64Encode(raw.substr(0, n)), back));
    HEXLM_CHECK(back == raw.substr(0, n));
  }
  HEXLM_CHECK(Base64Encode("\xfb\xff") == "+/8=");
  std::string out = "kept";
  for (const char* bad : {"QR==", "QUJ=", "QQ=", "Q===", "QQ=A", "-_8=", "QUJD\n", "=QUJ"}) {
    HEXLM_CHECK(!Base64Decode(bad, out));
  }
  HEXLM_CHECK(out == "kept");
}

"""The JSON form of the generated messages, as the C interface speaks it."""

from __future__ import annotations

import json
import unittest

from hexlm._wire import INT32, INT64, UINT64, read_bytes, read_int
from hexlm.messages import (
    Action,
    CoinSpendReq,
    CredStoreReq,
    DailyPlain,
    RightsSnapshot,
    Status,
    VarFetchReq,
)


class ReadIntTest(unittest.TestCase):
    def test_sixty_four_bit_values_survive_exactly(self) -> None:
        v = json.loads('{"u":18446744073709551615,"i":-9223372036854775808,"s":"9007199254740993"}')
        self.assertEqual(read_int(v["u"], UINT64), 2**64 - 1)
        self.assertEqual(read_int(v["i"], INT64), -(2**63))
        # The Protobuf JSON form writes 64-bit values as strings; 2^53+1 is where doubles break.
        self.assertEqual(read_int(v["s"], INT64), 9007199254740993)

    def test_fractions_exponents_bools_and_range_fail(self) -> None:
        for bad in (1.5, json.loads("1e3"), True, "1.0", "01", " 1", 2**64, -1):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                read_int(bad, UINT64)
        with self.assertRaises(ValueError):
            read_int(2**31, INT32)

    def test_bytes_are_standard_padded_base64(self) -> None:
        self.assertEqual(read_bytes("AQID"), b"\x01\x02\x03")
        for bad in ("AQI", "AQ-D", 5, "AQ I"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                read_bytes(bad)


class MessageJsonTest(unittest.TestCase):
    def test_optional_fields_keep_presence(self) -> None:
        self.assertNotIn("coin_balance", RightsSnapshot().to_json())
        zero = RightsSnapshot(coin_balance=0, time_valid=False).to_json()
        self.assertEqual(zero["coin_balance"], 0)
        back = RightsSnapshot.from_json(json.loads(json.dumps(zero)))
        self.assertEqual((back.coin_balance, back.time_valid, back.level), (0, False, None))

    def test_oneofs_maps_lists_and_enums_round_trip(self) -> None:
        plain = DailyPlain(action=Action.COIN_SPEND, op_id="op-1",
                           coin_spend=CoinSpendReq(amount=2**63 - 1))
        wire = json.loads(json.dumps(plain.to_json()))
        self.assertNotIn("redeem", wire, "an unset oneof member is not written")
        self.assertEqual(wire["action"], int(Action.COIN_SPEND))
        self.assertEqual(DailyPlain.from_json(wire), plain)

        creds = CredStoreReq(key="k", fields={"user": "\u00e9"})
        self.assertEqual(CredStoreReq.from_json(json.loads(json.dumps(creds.to_json()))), creds)
        keys = VarFetchReq(keys=["a", "b"])
        self.assertEqual(VarFetchReq.from_json(keys.to_json()).keys, ["a", "b"])

    def test_reading_is_lenient_on_unknowns_and_strict_on_types(self) -> None:
        # A newer server's field and enum value are kept or skipped, never fatal.
        plain = DailyPlain.from_json({"action": 999, "op_id": "x", "future": [1]})
        self.assertEqual(plain.action, 999)
        self.assertIsInstance(DailyPlain.from_json({"action": 1}).action, Action)
        self.assertEqual(DailyPlain.from_json({"op_id": None}).op_id, "")
        for bad in ({"op_id": 5}, {"action": "x"}, {"coin_spend": []}, []):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                DailyPlain.from_json(bad)

    def test_status_names_match_the_protocol(self) -> None:
        self.assertEqual(Status(50), Status.RESOURCE_NOT_FOUND)
        self.assertEqual(Status(30), Status.DEVICE_QUOTA_FULL)


if __name__ == "__main__":
    unittest.main()

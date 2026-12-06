using System;
using System.Linq;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using System.Threading;
using HexLM.Json;

namespace HexLM.Tests;

internal static class JsonTests
{
    [Test]
    public static void SixtyFourBitIntegersSurviveExactly()
    {
        Check.Require(JsonValue.TryParse("{\"u\":18446744073709551615,\"i\":-9223372036854775808,\"s\":\"9007199254740993\"}", out var v), "parse");
        Check.That(v.Get("u")!.TryUInt64(out var u) && u == ulong.MaxValue, "uint64 max");
        Check.That(v.Get("i")!.TryInt64(out var i) && i == long.MinValue, "int64 min");
        // The Protobuf JSON form writes 64-bit values as strings; 2^53+1 is where doubles go wrong.
        Check.That(v.Get("s")!.TryInt64(out var s) && s == 9007199254740993, "int64 in a string");
        Check.That(v.ToString() == "{\"u\":18446744073709551615,\"i\":-9223372036854775808,\"s\":\"9007199254740993\"}", "written back unchanged");
    }

    [Test]
    public static void IntegersRefuseFractionsExponentsAndRange()
    {
        foreach (var text in new[] { "1.5", "1e3", "18446744073709551616", "-1" })
        {
            Check.Require(JsonValue.TryParse(text, out var v), "parse " + text);
            Check.That(!v.TryUInt64(out _), "uint64 from " + text);
        }

        Check.Require(JsonValue.TryParse("9223372036854775808", out var big), "parse");
        Check.That(!big.TryInt64(out _), "int64 past max");
        Check.That(JsonValue.From("12").TryInt64(out var n) && n == 12, "string integer");
        Check.That(!JsonValue.From(true).TryInt64(out _), "bool is no integer");
    }

    [Test]
    public static void StringsKeepUnicodeAndEscapes()
    {
        Check.Require(JsonValue.TryParse("\"\\u00e9\\ud83d\\ude00\\n\\\"\\\\/\"", out var v), "parse");
        Check.That(v.AsString() == "\u00e9\U0001F600\n\"\\/", "decoded: " + v.AsString());
        Check.Require(JsonValue.TryParse(v.ToString(), out var back), "reparse " + v);
        Check.That(back.AsString() == v.AsString(), "round trip");
        Check.That(JsonValue.From("\u0001").ToString() == "\"\\u0001\"", "control characters escaped");
    }

    [Test]
    public static void MalformedDocumentsFail()
    {
        foreach (var text in new[] { "", "{} x", "{\"a\":1,}", "[1 2]", "\"\\q\"", "\"\\ud800\"", "\"\\udc00x\"", "{\"a\"}", "tru", "\"open" })
        {
            Check.That(!JsonValue.TryParse(text, out _), "accepted " + text);
        }
    }

    [Test]
    public static void NestingStopsAtSixtyFourLevels()
    {
        var ok = new string('[', 64) + new string(']', 64);
        var deep = new string('[', 65) + new string(']', 65);
        Check.That(JsonValue.TryParse(ok, out _), "64 levels");
        Check.That(!JsonValue.TryParse(deep, out _), "65 levels");
    }

    [Test]
    public static void SetReplacesInPlaceAndBytesAreStandardBase64()
    {
        var v = JsonValue.Object();
        v.Set("a", JsonValue.From(1L));
        v.Set("b", JsonValue.From(new byte[] { 1, 2, 3 }));
        v.Set("a", JsonValue.From(3L));
        Check.That(v.ToString() == "{\"a\":3,\"b\":\"AQID\"}", v.ToString());
        Check.That(v.Get("b")!.TryBytes(out var bytes) && bytes.SequenceEqual(new byte[] { 1, 2, 3 }), "bytes back");
        Check.That(!JsonValue.From("AQI").TryBytes(out _), "unpadded base64");
        Check.That(!JsonValue.From(5L).TryBytes(out _), "number as bytes");
    }
}

internal static class MessageTests
{
    [Test]
    public static void OptionalFieldsKeepPresence()
    {
        var unset = new RightsSnapshot().ToJson().ToString();
        Check.That(!unset.Contains("coin_balance"), "unset optional written: " + unset);
        var zero = new RightsSnapshot { CoinBalance = 0, TimeValid = false }.ToJson();
        Check.That(zero.ToString().Contains("\"coin_balance\":0"), "zero optional dropped: " + zero);
        Check.Require(RightsSnapshot.TryFromJson(zero, out var back), "read back");
        Check.That(back.CoinBalance == 0 && back.TimeValid == false && back.Level == null, "presence after round trip");
    }

    [Test]
    public static void OneofsMapsListsAndEnumsRoundTrip()
    {
        var plain = new DailyPlain { Action = DailyAction.CoinSpend, OpId = "op-1", CoinSpend = new CoinSpendReq { Amount = long.MaxValue } };
        var json = plain.ToJson();
        Check.That(json.Get("redeem") == null, "an unset oneof member is not written: " + json);
        Check.Require(DailyPlain.TryFromJson(json, out var back), "read back " + json);
        Check.That(back.Action == DailyAction.CoinSpend && back.OpId == "op-1" && back.CoinSpend?.Amount == long.MaxValue, "fields");

        var creds = new CredStoreReq { Key = "k" };
        creds.Fields["user"] = "\u00e9";
        Check.Require(CredStoreReq.TryFromJson(creds.ToJson(), out var credsBack), "creds");
        Check.That(credsBack.Fields.Count == 1 && credsBack.Fields["user"] == "\u00e9", "map");

        var fetch = new VarFetchReq();
        fetch.Keys.Add("a");
        fetch.Keys.Add("b");
        Check.Require(VarFetchReq.TryFromJson(fetch.ToJson(), out var fetchBack), "list");
        Check.That(fetchBack.Keys.SequenceEqual(new[] { "a", "b" }), "list order");
    }

    [Test]
    public static void ReadingIsLenientOnUnknownsAndStrictOnTypes()
    {
        // A newer server's field and enum value are kept or skipped, never fatal.
        Check.Require(JsonValue.TryParse("{\"action\":999,\"op_id\":\"x\",\"future\":[1]}", out var v), "parse");
        Check.That(DailyPlain.TryFromJson(v, out var plain) && (int)plain.Action == 999, "unknown enum value kept");
        Check.Require(JsonValue.TryParse("{\"op_id\":5}", out var wrong), "parse");
        Check.That(!DailyPlain.TryFromJson(wrong, out _), "a number where a string belongs");
        Check.Require(JsonValue.TryParse("{\"op_id\":null}", out var nulls), "parse");
        Check.That(DailyPlain.TryFromJson(nulls, out var empty) && empty.OpId.Length == 0, "null keeps the default");
    }

    [Test]
    public static void ErrorCodeMapsCertPinMismatchAndFallback()
    {
        var err = HexlmError.FromJson(-17, "{\"code\":\"cert_pin_mismatch\",\"detail\":\"no pin matched\"}");
        Check.That(err.ReturnCode == -17 && err.ErrorCode == HexlmErrorCode.CertPinMismatch, "return code -17");
        Check.That(err.Code == "cert_pin_mismatch" && err.Detail == "no pin matched", "pin mismatch fields: " + err);

        var fallback = HexlmError.FromJson(-17, null);
        Check.That(fallback.ErrorCode == HexlmErrorCode.CertPinMismatch && fallback.Code == "cert_pin_mismatch", "fallback code name: " + fallback);

        var refused = HexlmError.FromJson(35, "{\"code\":\"refused\",\"status\":35}");
        Check.That(refused.ErrorCode == null && refused.Status == Status.CertPinRefused, "server refusal leaves ErrorCode null");
    }
}

internal static class HandleLifecycleTests
{
    [Test]
    public static void ClientHandleFinalizesAndKeepsDelegatesRootedDuringDestroy()
    {
        var destroyed = 0;
        var destroyedHandle = IntPtr.Zero;
        var delegateAliveDuringDestroy = false;
        var callbackInvokedDuringDestroy = false;
        WeakReference? delegateRef = null;
        var fnPtr = IntPtr.Zero;

        CreateAbandonedHandle(
            out delegateRef,
            out fnPtr,
            () => callbackInvokedDuringDestroy = true,
            h =>
            {
                Interlocked.Increment(ref destroyed);
                destroyedHandle = h;
                delegateAliveDuringDestroy = delegateRef != null && delegateRef.IsAlive;
                // Invoking the unmanaged function pointer during native teardown must succeed
                // without tripping CallbackOnCollectedDelegate.
                var thunk = Marshal.GetDelegateForFunctionPointer<HexLM.Native.StoreDeleteFn>(fnPtr);
                _ = thunk(IntPtr.Zero);
            });

        for (var i = 0; i < 5 && Volatile.Read(ref destroyed) == 0; i++)
        {
            GC.Collect(GC.MaxGeneration, GCCollectionMode.Forced, blocking: true);
            GC.WaitForPendingFinalizers();
        }

        Check.That(Volatile.Read(ref destroyed) == 1, "finalizer destroyed native handle: " + destroyed);
        Check.That(destroyedHandle == new IntPtr(0x1234), "destroyed expected handle");
        Check.That(delegateAliveDuringDestroy, "callback delegates remained rooted during destroy");
        Check.That(callbackInvokedDuringDestroy, "native callback remained callable during destroy");
    }

    [Test]
    public static void ClientHandleDisposeIsIdempotent()
    {
        var destroyed = 0;
        var handle = new ClientHandle(
            new IntPtr(0x5678),
            new Delegate[] { new Action(() => { }) },
            _ => Interlocked.Increment(ref destroyed));
        handle.Dispose();
        handle.Dispose();
        Check.That(destroyed == 1, "idempotent dispose destroyed once: " + destroyed);
    }

    [MethodImpl(MethodImplOptions.NoInlining)]
    private static void CreateAbandonedHandle(
        out WeakReference delegateRef,
        out IntPtr fnPtr,
        Action onInvoke,
        Action<IntPtr> onDestroy)
    {
        HexLM.Native.StoreDeleteFn callback = _ =>
        {
            onInvoke();
            return 0;
        };
        fnPtr = Marshal.GetFunctionPointerForDelegate(callback);
        // Track resurrection because short WeakReferences clear before finalizers run even while
        // the delegate is promoted and kept alive by ClientHandle on the finalization queue.
        delegateRef = new WeakReference(callback, trackResurrection: true);
        _ = new ClientHandle(new IntPtr(0x1234), new Delegate[] { callback }, onDestroy);
    }
}

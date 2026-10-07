using System;

namespace HexLM.Json;

/// <summary>
/// Typed reads of one JSON value as the generated message types need them. Each returns false
/// when the value has the wrong type or does not fit, which fails the whole message.
/// </summary>
internal static class JsonRead
{
    public static bool Bool(JsonValue v, out bool value)
    {
        value = v.Kind == JsonKind.Bool && v.AsBool();
        return v.Kind == JsonKind.Bool;
    }

    public static bool String(JsonValue v, out string value)
    {
        value = v.Kind == JsonKind.String ? v.AsString() : string.Empty;
        return v.Kind == JsonKind.String;
    }

    public static bool Bytes(JsonValue v, out byte[] value) => v.TryBytes(out value);

    public static bool Int64(JsonValue v, out long value) => v.TryInt64(out value);

    public static bool UInt64(JsonValue v, out ulong value) => v.TryUInt64(out value);

    public static bool Int32(JsonValue v, out int value)
    {
        value = 0;
        if (!v.TryInt64(out var n) || n < int.MinValue || n > int.MaxValue)
        {
            return false;
        }

        value = (int)n;
        return true;
    }

    public static bool UInt32(JsonValue v, out uint value)
    {
        value = 0;
        if (!v.TryUInt64(out var n) || n > uint.MaxValue)
        {
            return false;
        }

        value = (uint)n;
        return true;
    }

    // Values this build does not name are kept, as the protocol requires of open enums.
    public static bool Enum<T>(JsonValue v, out T value)
        where T : struct, Enum
    {
        value = default;
        if (!Int32(v, out var n))
        {
            return false;
        }

        value = (T)(object)n;
        return true;
    }
}

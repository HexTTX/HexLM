using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text;

namespace HexLM.Json;

/// <summary>
/// A small JSON value for the C interface: parse, build and write compact UTF-8 text.
/// </summary>
/// <remarks>
/// Numbers keep the text they were written with, so 64-bit integers survive exactly. Object
/// members keep their order; setting an existing key replaces its value in place. Not thread-safe.
/// </remarks>
internal sealed class JsonValue
{
    private const int MaxDepth = 64;

    private readonly List<JsonValue> _items = new();
    private readonly List<KeyValuePair<string, JsonValue>> _members = new();
    private bool _bool;
    private string _text = string.Empty;

    private JsonValue(JsonKind kind)
    {
        Kind = kind;
    }

    public JsonKind Kind { get; }

    public static JsonValue Null => new(JsonKind.Null);

    public static JsonValue Object() => new(JsonKind.Object);

    public static JsonValue Array() => new(JsonKind.Array);

    public static JsonValue From(bool value) => new(JsonKind.Bool) { _bool = value };

    public static JsonValue From(string value) => new(JsonKind.String) { _text = value };

    public static JsonValue From(long value) => new(JsonKind.Number) { _text = value.ToString(CultureInfo.InvariantCulture) };

    public static JsonValue From(ulong value) => new(JsonKind.Number) { _text = value.ToString(CultureInfo.InvariantCulture) };

    public static JsonValue From(byte[] value) => From(Convert.ToBase64String(value));

    public bool IsNull => Kind == JsonKind.Null;

    public bool AsBool() => _bool;

    public string AsString() => _text;

    public IReadOnlyList<JsonValue> Items => _items;

    public IReadOnlyList<KeyValuePair<string, JsonValue>> Members => _members;

    public void Add(JsonValue item) => _items.Add(item);

    public void Set(string key, JsonValue value)
    {
        for (var i = 0; i < _members.Count; i++)
        {
            if (_members[i].Key == key)
            {
                _members[i] = new KeyValuePair<string, JsonValue>(key, value);
                return;
            }
        }

        _members.Add(new KeyValuePair<string, JsonValue>(key, value));
    }

    /// <summary>The member named <paramref name="key"/>, or null when absent.</summary>
    public JsonValue? Get(string key)
    {
        foreach (var member in _members)
        {
            if (member.Key == key)
            {
                return member.Value;
            }
        }

        return null;
    }

    /// <summary>
    /// Reads an integer number, or a string holding one as the Protobuf JSON form writes 64-bit
    /// values. Fails on fractions, exponents and values out of range.
    /// </summary>
    public bool TryInt64(out long value)
    {
        value = 0;
        return (Kind == JsonKind.Number || Kind == JsonKind.String) && IsInteger(_text) &&
               long.TryParse(_text, NumberStyles.AllowLeadingSign, CultureInfo.InvariantCulture, out value);
    }

    public bool TryUInt64(out ulong value)
    {
        value = 0;
        return (Kind == JsonKind.Number || Kind == JsonKind.String) && IsInteger(_text) && _text[0] != '-' &&
               ulong.TryParse(_text, NumberStyles.None, CultureInfo.InvariantCulture, out value);
    }

    /// <summary>Standard padded base64 of a string value; false for anything else.</summary>
    public bool TryBytes(out byte[] value)
    {
        value = System.Array.Empty<byte>();
        if (Kind != JsonKind.String || _text.Length % 4 != 0)
        {
            return false;
        }

        try
        {
            value = Convert.FromBase64String(_text);
            return true;
        }
        catch (FormatException)
        {
            return false;
        }
    }

    public override string ToString()
    {
        var sb = new StringBuilder();
        Write(sb);
        return sb.ToString();
    }

    /// <summary>
    /// Reads one JSON document. Trailing content, bad escapes, lone surrogates and nesting past 64
    /// levels fail.
    /// </summary>
    public static bool TryParse(string text, out JsonValue value)
    {
        var parser = new Parser(text);
        return parser.Document(out value);
    }

    private static bool IsInteger(string s)
    {
        var start = s.Length > 0 && s[0] == '-' ? 1 : 0;
        if (start >= s.Length)
        {
            return false;
        }

        for (var i = start; i < s.Length; i++)
        {
            if (s[i] < '0' || s[i] > '9')
            {
                return false;
            }
        }

        return true;
    }

    private void Write(StringBuilder sb)
    {
        switch (Kind)
        {
            case JsonKind.Null:
                sb.Append("null");
                break;
            case JsonKind.Bool:
                sb.Append(_bool ? "true" : "false");
                break;
            case JsonKind.Number:
                sb.Append(_text);
                break;
            case JsonKind.String:
                WriteString(sb, _text);
                break;
            case JsonKind.Array:
                sb.Append('[');
                for (var i = 0; i < _items.Count; i++)
                {
                    if (i > 0)
                    {
                        sb.Append(',');
                    }

                    _items[i].Write(sb);
                }

                sb.Append(']');
                break;
            case JsonKind.Object:
                sb.Append('{');
                for (var i = 0; i < _members.Count; i++)
                {
                    if (i > 0)
                    {
                        sb.Append(',');
                    }

                    WriteString(sb, _members[i].Key);
                    sb.Append(':');
                    _members[i].Value.Write(sb);
                }

                sb.Append('}');
                break;
        }
    }

    private static void WriteString(StringBuilder sb, string s)
    {
        sb.Append('"');
        foreach (var c in s)
        {
            switch (c)
            {
                case '"': sb.Append("\\\""); break;
                case '\\': sb.Append("\\\\"); break;
                case '\n': sb.Append("\\n"); break;
                case '\r': sb.Append("\\r"); break;
                case '\t': sb.Append("\\t"); break;
                case '\b': sb.Append("\\b"); break;
                case '\f': sb.Append("\\f"); break;
                default:
                    if (c < 0x20)
                    {
                        sb.Append("\\u").Append(((int)c).ToString("x4", CultureInfo.InvariantCulture));
                    }
                    else
                    {
                        sb.Append(c);
                    }

                    break;
            }
        }

        sb.Append('"');
    }

    private sealed class Parser
    {
        private readonly string _s;
        private int _i;

        public Parser(string s)
        {
            _s = s;
        }

        public bool Document(out JsonValue value)
        {
            Space();
            if (!Value(0, out value))
            {
                return false;
            }

            Space();
            return _i == _s.Length;
        }

        private void Space()
        {
            while (_i < _s.Length && (_s[_i] == ' ' || _s[_i] == '\t' || _s[_i] == '\n' || _s[_i] == '\r'))
            {
                _i++;
            }
        }

        private bool Literal(string word)
        {
            if (string.CompareOrdinal(_s, _i, word, 0, word.Length) != 0)
            {
                return false;
            }

            _i += word.Length;
            return true;
        }

        private bool Value(int depth, out JsonValue value)
        {
            value = Null;
            // Depth counts from 0 at the document, so 64 levels of nesting are 0 through 63.
            if (depth >= MaxDepth || _i >= _s.Length)
            {
                return false;
            }

            var c = _s[_i];
            switch (c)
            {
                case '{':
                    return ObjectValue(depth, out value);
                case '[':
                    return ArrayValue(depth, out value);
                case '"':
                    if (!StringValue(out var text))
                    {
                        return false;
                    }

                    value = From(text);
                    return true;
                case 't':
                    value = From(true);
                    return Literal("true");
                case 'f':
                    value = From(false);
                    return Literal("false");
                case 'n':
                    return Literal("null");
                default:
                    return Number(out value);
            }
        }

        private bool Digits()
        {
            var start = _i;
            while (_i < _s.Length && _s[_i] >= '0' && _s[_i] <= '9')
            {
                _i++;
            }

            return _i > start;
        }

        private bool Number(out JsonValue value)
        {
            value = Null;
            var start = _i;
            if (_i < _s.Length && _s[_i] == '-')
            {
                _i++;
            }

            if (_i >= _s.Length)
            {
                return false;
            }

            if (_s[_i] == '0')
            {
                _i++;
            }
            else if (!Digits())
            {
                return false;
            }

            if (_i < _s.Length && _s[_i] == '.')
            {
                _i++;
                if (!Digits())
                {
                    return false;
                }
            }

            if (_i < _s.Length && (_s[_i] == 'e' || _s[_i] == 'E'))
            {
                _i++;
                if (_i < _s.Length && (_s[_i] == '+' || _s[_i] == '-'))
                {
                    _i++;
                }

                if (!Digits())
                {
                    return false;
                }
            }

            value = new JsonValue(JsonKind.Number) { _text = _s.Substring(start, _i - start) };
            return true;
        }

        private bool Hex4(out int code)
        {
            code = 0;
            if (_s.Length - _i < 4)
            {
                return false;
            }

            for (var k = 0; k < 4; k++)
            {
                var c = _s[_i++];
                int digit;
                if (c >= '0' && c <= '9')
                {
                    digit = c - '0';
                }
                else if (c >= 'a' && c <= 'f')
                {
                    digit = c - 'a' + 10;
                }
                else if (c >= 'A' && c <= 'F')
                {
                    digit = c - 'A' + 10;
                }
                else
                {
                    return false;
                }

                code = (code << 4) | digit;
            }

            return true;
        }

        private bool StringValue(out string text)
        {
            text = string.Empty;
            _i++;
            var sb = new StringBuilder();
            while (_i < _s.Length)
            {
                var c = _s[_i++];
                if (c == '"')
                {
                    text = sb.ToString();
                    return true;
                }

                if (c < 0x20)
                {
                    return false;
                }

                if (c != '\\')
                {
                    sb.Append(c);
                    continue;
                }

                if (_i >= _s.Length)
                {
                    return false;
                }

                var e = _s[_i++];
                switch (e)
                {
                    case '"': sb.Append('"'); break;
                    case '\\': sb.Append('\\'); break;
                    case '/': sb.Append('/'); break;
                    case 'b': sb.Append('\b'); break;
                    case 'f': sb.Append('\f'); break;
                    case 'n': sb.Append('\n'); break;
                    case 'r': sb.Append('\r'); break;
                    case 't': sb.Append('\t'); break;
                    case 'u':
                        if (!Hex4(out var code))
                        {
                            return false;
                        }

                        if (code >= 0xD800 && code <= 0xDBFF)
                        {
                            if (string.CompareOrdinal(_s, _i, "\\u", 0, 2) != 0)
                            {
                                return false;
                            }

                            _i += 2;
                            if (!Hex4(out var low) || low < 0xDC00 || low > 0xDFFF)
                            {
                                return false;
                            }

                            sb.Append((char)code).Append((char)low);
                        }
                        else if (code >= 0xDC00 && code <= 0xDFFF)
                        {
                            return false;
                        }
                        else
                        {
                            sb.Append((char)code);
                        }

                        break;
                    default:
                        return false;
                }
            }

            return false;
        }

        private bool ArrayValue(int depth, out JsonValue value)
        {
            _i++;
            value = Array();
            Space();
            if (_i < _s.Length && _s[_i] == ']')
            {
                _i++;
                return true;
            }

            while (true)
            {
                Space();
                if (!Value(depth + 1, out var item))
                {
                    return false;
                }

                value.Add(item);
                Space();
                if (_i >= _s.Length)
                {
                    return false;
                }

                if (_s[_i] == ',')
                {
                    _i++;
                    continue;
                }

                if (_s[_i] == ']')
                {
                    _i++;
                    return true;
                }

                return false;
            }
        }

        private bool ObjectValue(int depth, out JsonValue value)
        {
            _i++;
            value = Object();
            Space();
            if (_i < _s.Length && _s[_i] == '}')
            {
                _i++;
                return true;
            }

            while (true)
            {
                Space();
                if (_i >= _s.Length || _s[_i] != '"' || !StringValue(out var key))
                {
                    return false;
                }

                Space();
                if (_i >= _s.Length || _s[_i] != ':')
                {
                    return false;
                }

                _i++;
                Space();
                if (!Value(depth + 1, out var member))
                {
                    return false;
                }

                value.Set(key, member);
                Space();
                if (_i >= _s.Length)
                {
                    return false;
                }

                if (_s[_i] == ',')
                {
                    _i++;
                    continue;
                }

                if (_s[_i] == '}')
                {
                    _i++;
                    return true;
                }

                return false;
            }
        }
    }
}

internal enum JsonKind
{
    Null,
    Bool,
    Number,
    String,
    Array,
    Object,
}

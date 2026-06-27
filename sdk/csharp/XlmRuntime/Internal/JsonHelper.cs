using System.Text.Json;

namespace XlmRuntime.Internal;

internal static class JsonHelper
{
    public static string GetString(string json, string path)
    {
        try
        {
            var doc = JsonDocument.Parse(json);
            var node = Navigate(doc.RootElement, path);
            return node.ValueKind == JsonValueKind.String ? node.GetString() ?? "" : "";
        }
        catch { return ""; }
    }

    public static int GetInt(string json, string path, int fallback = 0)
    {
        try
        {
            var doc = JsonDocument.Parse(json);
            var node = Navigate(doc.RootElement, path);
            return node.TryGetInt32(out var v) ? v : fallback;
        }
        catch { return fallback; }
    }

    public static long GetInt64(string json, string path, long fallback = 0)
    {
        try
        {
            var doc = JsonDocument.Parse(json);
            var node = Navigate(doc.RootElement, path);
            return node.TryGetInt64(out var v) ? v : fallback;
        }
        catch { return fallback; }
    }

    public static bool GetBool(string json, string path, bool fallback = false)
    {
        try
        {
            var doc = JsonDocument.Parse(json);
            var node = Navigate(doc.RootElement, path);
            if (node.ValueKind == JsonValueKind.True) return true;
            if (node.ValueKind == JsonValueKind.False) return false;
            return node.TryGetInt32(out var v) ? v != 0 : fallback;
        }
        catch { return fallback; }
    }

    public static string Escape(string value)
    {
        return JsonEncodedText.Encode(value).ToString();
    }

    private static JsonElement Navigate(JsonElement root, string path)
    {
        var parts = path.Split('.');
        var current = root;
        foreach (var part in parts)
        {
            // Handle array indexing: items[0].key
            var bracket = part.IndexOf('[');
            if (bracket >= 0)
            {
                var name = part[..bracket];
                var indexStr = part[(bracket + 1)..^1];
                var index = int.Parse(indexStr);
                if (!current.TryGetProperty(name, out var arr)) return default;
                current = arr[index];
            }
            else
            {
                if (!current.TryGetProperty(part, out var next)) return default;
                current = next;
            }
        }
        return current;
    }
}

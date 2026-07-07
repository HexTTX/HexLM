using System.Security.Cryptography;
using System.Text;
using Blake3NS = global::Blake3;

namespace XlmRuntime.Internal;

public static class SignHelper
{
    public static string HmacSha256Hex(string key, string message)
    {
        using var hmac = new HMACSHA256(Encoding.UTF8.GetBytes(key));
        var hash = hmac.ComputeHash(Encoding.UTF8.GetBytes(message));
        return Convert.ToHexString(hash).ToLower();
    }

    public static string Blake3Hex(string message)
    {
        using var hasher = Blake3NS.Hasher.New();
        hasher.Update(Encoding.UTF8.GetBytes(message));
        return Convert.ToHexString(hasher.Finalize().AsSpan()).ToLowerInvariant();
    }

    public static string CalculateRequestSign(string path, string body,
        string timestamp, string nonce, string signKey)
    {
        return Blake3Hex(path + body + timestamp + nonce + signKey);
    }

    public static bool ModeRequiresSign(string encryptionMode)
    {
        return encryptionMode != "plain" && encryptionMode != "stone" && encryptionMode != "";
    }
}

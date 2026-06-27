using System.Security.Cryptography;
using System.Text;

namespace XlmRuntime.Internal;

public static class SignHelper
{
    public static string HmacSha256Hex(string key, string message)
    {
        using var hmac = new HMACSHA256(Encoding.UTF8.GetBytes(key));
        var hash = hmac.ComputeHash(Encoding.UTF8.GetBytes(message));
        return Convert.ToHexString(hash).ToLower();
    }

    public static string CalculateRequestSign(string path, string body,
        string timestamp, string nonce, string signKey)
    {
        return HmacSha256Hex(signKey, path + body + timestamp + nonce);
    }

    public static bool ModeRequiresSign(string encryptionMode)
    {
        return encryptionMode != "plain" && encryptionMode != "stone" && encryptionMode != "";
    }
}

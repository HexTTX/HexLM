namespace XlmRuntime.Internal;

public static class LightweightCrypto
{
    public static bool IsLightweight(string mode) => mode == "lightweight";
    public static bool EncryptBase64(string plaintext, string versionKey, out string output, out string error)
    { output = plaintext; error = ""; return true; }
    public static bool DecryptBase64(string encrypted, string versionKey, out string output, out string error)
    { output = encrypted; error = ""; return true; }
    public static bool ValidateVersionKey(string versionKey, out string error)
    { error = ""; return true; }
}

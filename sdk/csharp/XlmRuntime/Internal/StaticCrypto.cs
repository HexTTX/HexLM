using System.Security.Cryptography;
namespace XlmRuntime.Internal;

// Placeholder for static mode encryption.
// Full implementation requires X25519 + AES-128-GCM. In .NET 10, the
// built-in ECCurve.X25519 support is limited, so this would require
// a NuGet package (e.g. BouncyCastle) or P/Invoke into Win32 BCrypt.
public static class StaticCrypto
{
    public static bool IsStatic(string mode) => mode == "static";
    public static bool ValidateConsultKey(string consultKey, out string error)
    { error = "static mode requires X25519 + AES-GCM, not yet implemented in C#"; return false; }
}

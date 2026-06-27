using System.Security.Cryptography;
using System.Text;

namespace XlmRuntime.Internal;

/// <summary>
/// DPAPI 保护的密钥存储，密钥在内存中始终处于加密状态
/// </summary>
internal class KeyStore : IDisposable
{
    private byte[]? _encrypted;
    private bool _disposed;

    public void Set(string value)
    {
        Dispose();
        if (string.IsNullOrEmpty(value))
        {
            _encrypted = null;
            return;
        }
        _encrypted = ProtectedData.Protect(
            Encoding.UTF8.GetBytes(value),
            null,
            DataProtectionScope.CurrentUser);
    }

    public string Get()
    {
        if (_encrypted == null || _encrypted.Length == 0)
            return "";
        return Encoding.UTF8.GetString(
            ProtectedData.Unprotect(_encrypted, null, DataProtectionScope.CurrentUser));
    }

    public bool Empty => _encrypted == null || _encrypted.Length == 0;

    public void Clear()
    {
        if (_encrypted != null)
            Array.Clear(_encrypted);
        _encrypted = null;
    }

    public void Dispose()
    {
        if (!_disposed)
        {
            Clear();
            _disposed = true;
        }
    }
}

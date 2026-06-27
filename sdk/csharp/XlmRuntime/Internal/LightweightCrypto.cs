using System.Security.Cryptography;
using System.Text;
using Blake3NS = global::Blake3;

namespace XlmRuntime.Internal;

public static class LightweightCrypto
{
    private const string Context = "HEXLM-LIGHTWEIGHT-XOR";
    private const int NonceSize = 16;
    private const int BlockSize = 64;

    public static bool IsLightweight(string mode) => mode == "lightweight";

    public static bool ValidateVersionKey(string versionKey, out string error)
    {
        error = "";
        if (string.IsNullOrEmpty(versionKey))
        {
            error = "version_key is required for lightweight mode";
            return false;
        }
        try
        {
            var key = Convert.FromBase64String(versionKey);
            if (key.Length < 16)
            {
                error = "version key must decode to at least 16 bytes";
                return false;
            }
            return true;
        }
        catch
        {
            error = "version key is not valid base64";
            return false;
        }
    }

    public static bool EncryptBase64(string plaintext, string versionKey,
        out string output, out string error)
    {
        output = ""; error = "";
        try
        {
            var key = Convert.FromBase64String(versionKey);
            var key16 = new byte[16];
            Array.Copy(key, key16, 16);

            var nonce = RandomNumberGenerator.GetBytes(NonceSize);
            var plain = Encoding.UTF8.GetBytes(plaintext);
            var stream = DeriveKeyStream(key16, nonce, plain.Length);

            var cipher = new byte[plain.Length];
            for (int i = 0; i < plain.Length; i++)
                cipher[i] = (byte)(plain[i] ^ stream[NonceSize + i]);

            var result = new byte[NonceSize + cipher.Length];
            Array.Copy(nonce, result, NonceSize);
            Array.Copy(cipher, 0, result, NonceSize, cipher.Length);
            output = Convert.ToBase64String(result);
            return true;
        }
        catch (Exception ex)
        {
            error = ex.Message;
            return false;
        }
    }

    public static bool DecryptBase64(string encrypted, string versionKey,
        out string output, out string error)
    {
        output = ""; error = "";
        try
        {
            var key = Convert.FromBase64String(versionKey);
            var data = Convert.FromBase64String(encrypted);
            if (data.Length < NonceSize + 1)
            {
                error = "ciphertext too short";
                return false;
            }

            var key16 = new byte[16];
            Array.Copy(key, key16, 16);
            var nonce = new byte[NonceSize];
            Array.Copy(data, nonce, NonceSize);
            var cipher = new byte[data.Length - NonceSize];
            Array.Copy(data, NonceSize, cipher, 0, cipher.Length);

            var stream = DeriveKeyStream(key16, nonce, cipher.Length);
            var plain = new byte[cipher.Length];
            for (int i = 0; i < cipher.Length; i++)
                plain[i] = (byte)(cipher[i] ^ stream[NonceSize + i]);

            output = Encoding.UTF8.GetString(plain);
            return true;
        }
        catch (Exception ex)
        {
            error = ex.Message;
            return false;
        }
    }

    private static byte[] DeriveKeyStream(byte[] key16, byte[] nonce, int needed)
    {
        // Derive a keystream using Blake3 in derive_key mode with counter
        var total = NonceSize + needed;
        var blocks = (total + BlockSize - 1) / BlockSize;
        var result = new byte[blocks * BlockSize];

        for (uint counter = 0; counter < blocks; counter++)
        {
            // Blake3 KDF: hash(key16 || nonce || counter) -- 64 bytes per block
            var input = new byte[key16.Length + NonceSize + 4];
            Array.Copy(key16, 0, input, 0, key16.Length);
            Array.Copy(nonce, 0, input, key16.Length, NonceSize);
            input[key16.Length + NonceSize + 0] = (byte)(counter & 0xFF);
            input[key16.Length + NonceSize + 1] = (byte)((counter >> 8) & 0xFF);
            input[key16.Length + NonceSize + 2] = (byte)((counter >> 16) & 0xFF);
            input[key16.Length + NonceSize + 3] = (byte)((counter >> 24) & 0xFF);

            using var hasher = Blake3NS.Hasher.NewDeriveKey(Context);
            hasher.Update(input);
            var block = hasher.Finalize().AsSpan().ToArray();
            Array.Copy(block, 0, result, (int)counter * BlockSize, BlockSize);
        }
        return result;
    }
}

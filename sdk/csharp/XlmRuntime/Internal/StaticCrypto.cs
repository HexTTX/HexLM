using System.Security.Cryptography;
using System.Text;
using Blake3NS = global::Blake3;
using Org.BouncyCastle.Crypto.Agreement;
using Org.BouncyCastle.Crypto.Generators;
using Org.BouncyCastle.Crypto.Parameters;
using Org.BouncyCastle.Security;

namespace XlmRuntime.Internal;

public static class StaticCrypto
{
    private const string Context = "HEXLM-STATIC-AES-128-GCM";
    private const int PublicKeySize = 32;
    private const int NonceSize = 12;
    private const int TagSize = 16;

    public static bool IsStatic(string mode) => mode == "static";

    public static bool ValidateConsultKey(string consultKey, out string error)
    {
        error = "";
        if (string.IsNullOrEmpty(consultKey))
        { error = "consult key is required for static mode"; return false; }
        try
        {
            var key = Convert.FromBase64String(consultKey);
            if (key.Length != PublicKeySize)
            { error = "consult key must decode to 32 bytes"; return false; }
            return true;
        }
        catch
        { error = "consult key is not valid base64"; return false; }
    }

    public static bool EncryptBase64(string plaintext, string consultKey,
        string appId, string timestamp,
        out string output, out byte[]? privateKey, out string error)
    {
        output = ""; privateKey = null; error = "";
        try
        {
            // Generate ephemeral X25519 keypair using BouncyCastle
            var keyPairGen = new X25519KeyPairGenerator();
            var eph = keyPairGen.GenerateKeyPair();
            var ephPub = ((X25519PublicKeyParameters)eph.Public).GetEncoded();
            var ephPriv = ((X25519PrivateKeyParameters)eph.Private).GetEncoded();

            // Decode server's consult public key
            var serverPub = Convert.FromBase64String(consultKey);
            var serverPubParam = new X25519PublicKeyParameters(serverPub, 0);

            // Compute shared secret
            var agreement = new X25519Agreement();
            agreement.Init(eph.Private);
            var sharedSecret = new byte[32];
            agreement.CalculateAgreement(serverPubParam, sharedSecret, 0);

            // Derive AES-128 key
            using var hasher = Blake3NS.Hasher.NewDeriveKey(Context);
            hasher.Update(sharedSecret);
            var aesKey = hasher.Finalize().AsSpan().Slice(0, 16).ToArray();

            // Encrypt with AES-128-GCM
            var nonce = RandomNumberGenerator.GetBytes(NonceSize);
            var plain = Encoding.UTF8.GetBytes(plaintext);
            var cipher = new byte[plain.Length];
            var tag = new byte[TagSize];
            var aad = Encoding.UTF8.GetBytes(appId + timestamp);

            using var aes = new AesGcm(aesKey, TagSize);
            aes.Encrypt(nonce, plain, cipher, tag, aad);

            // Build output: ephemeral_public || nonce || ciphertext || tag
            var result = new byte[PublicKeySize + NonceSize + cipher.Length + TagSize];
            Buffer.BlockCopy(ephPub, 0, result, 0, PublicKeySize);
            Buffer.BlockCopy(nonce, 0, result, PublicKeySize, NonceSize);
            Buffer.BlockCopy(cipher, 0, result, PublicKeySize + NonceSize, cipher.Length);
            Buffer.BlockCopy(tag, 0, result, PublicKeySize + NonceSize + cipher.Length, TagSize);

            output = Convert.ToBase64String(result);
            privateKey = ephPriv;
            return true;
        }
        catch (Exception ex)
        { error = ex.Message; return false; }
    }

    public static bool DecryptBase64WithPrivateKey(string encrypted, byte[] privateKey,
        string appId, string timestamp, out string output, out string error)
    {
        output = ""; error = "";
        try
        {
            var data = Convert.FromBase64String(encrypted);
            if (data.Length < PublicKeySize + NonceSize + TagSize)
            { error = "ciphertext too short"; return false; }

            var cipherLen = data.Length - PublicKeySize - NonceSize - TagSize;
            var serverPub = new byte[PublicKeySize];
            var nonce = new byte[NonceSize];
            var cipher = new byte[cipherLen];
            var tag = new byte[TagSize];
            Buffer.BlockCopy(data, 0, serverPub, 0, PublicKeySize);
            Buffer.BlockCopy(data, PublicKeySize, nonce, 0, NonceSize);
            Buffer.BlockCopy(data, PublicKeySize + NonceSize, cipher, 0, cipherLen);
            Buffer.BlockCopy(data, PublicKeySize + NonceSize + cipherLen, tag, 0, TagSize);

            var serverPubParam = new X25519PublicKeyParameters(serverPub, 0);
            var privParam = new X25519PrivateKeyParameters(privateKey, 0);
            var agreement = new X25519Agreement();
            agreement.Init(privParam);
            var sharedSecret = new byte[32];
            agreement.CalculateAgreement(serverPubParam, sharedSecret, 0);

            using var hasher = Blake3NS.Hasher.NewDeriveKey(Context);
            hasher.Update(sharedSecret);
            var aesKey = hasher.Finalize().AsSpan().Slice(0, 16).ToArray();

            var plain = new byte[cipherLen];
            var aad = Encoding.UTF8.GetBytes(appId + timestamp);

            using var aes = new AesGcm(aesKey, TagSize);
            aes.Decrypt(nonce, cipher, tag, plain, aad);

            output = Encoding.UTF8.GetString(plain);
            return true;
        }
        catch (Exception ex)
        { error = ex.Message; return false; }
    }

    public static string PublicKeyBase64FromPrivateKeyForTest(byte[] privateKey)
    {
        var privParam = new X25519PrivateKeyParameters(privateKey, 0);
        var pubParam = new X25519PublicKeyParameters(privParam.GeneratePublicKey().GetEncoded(), 0);
        return Convert.ToBase64String(pubParam.GetEncoded());
    }
}

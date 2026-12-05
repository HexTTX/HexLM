using System;
using System.Collections.Concurrent;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Runtime.CompilerServices;
using System.Security.Cryptography;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using HexLM.Json;

namespace HexLM.Tests;

/// <summary>The SDK as a host uses it, against the real terminal server.</summary>
internal static class ClientTests
{
    [Test]
    public static void LoadsTheNativeBuildOfThisProcessAndRefusesBadConfig()
    {
        // The test build runs net8.0 as x64 and net462 as x86; each must have found its own DLL.
#if NET8_0_OR_GREATER
        Check.That(Environment.Is64BitProcess, "net8.0 tests run as x64");
#else
        Check.That(!Environment.Is64BitProcess, "net462 tests run as x86");
#endif
        Check.That(HexlmClient.SdkVersion == "1.0.1", "version " + HexlmClient.SdkVersion);
        var bad = HexlmClient.Create(new HexlmConfig
        {
            ServerUrl = "http://127.0.0.1:1",
            SoftwareId = "Hex-0000-0000",
            VersionId = "v1",
            VersionKey = "hlmv1:AAAA",
        });
        Check.That(!bad.Ok && bad.Error!.Code == "invalid_argument" && bad.Error.ReturnCode == -1, "bad version key: " + bad);
    }

    [Test]
    public static void CertPinsReachTheNativeConfig()
    {
        using var server = new TestServer();
        using var dir = new TempDir();
        var config = server.Config(dir.Path);
        config.CertPins.Add("not base64");
        var bad = HexlmClient.Create(config);
        Check.That(!bad.Ok && bad.Error!.Code == "invalid_argument" && (bad.Error.Detail ?? string.Empty).Contains("cert_pins"), "malformed pin: " + bad);
        config.CertPins.Clear();
        config.CertPins.Add("sha256/" + Convert.ToBase64String(new byte[32]));
        using var client = Check.Ok(HexlmClient.Create(config), "create with a pin");
    }

    [Test]
    public static async Task SignsUpActsAndTransfersThroughAHostStore()
    {
        using var server = new TestServer();
        using var dir = new TempDir();
        var store = new MemoryStore();
        var config = server.Config(dir.Path);
        config.Store = store;
        const string user = "dave@example.com";
        using (var client = Check.Ok(HexlmClient.Create(config), "create"))
        {
            Check.That(client.DeviceId.Length > 0, "device id");

            // A refusal carries the server's status: 66 asks for the picture check.
            var first = await client.RequestSignUpCodeAsync(user);
            Check.Require(!first.Ok && first.Error!.Code == "human_check" && first.Error.ReturnCode == 66, "human check: " + first);
            Check.That(first.Error!.Reject?.HumanId == "q1" && first.Error.Reject.AgreementUrl == "https://example.com/terms", "picture in the reject");
            var sent = Check.Ok(await client.RequestSignUpCodeAsync(user, new HumanAnswer("q1", "right")), "code");
            Check.That(sent.RetryAfterMs > NowMs(), "retry after " + sent.RetryAfterMs);
            var code = string.Empty;
            for (var i = 0; i < 250 && code.Length == 0; i++)
            {
                code = server.Call("GET", "/_test/codes/last").Get("code")?.AsString() ?? string.Empty;
                if (code.Length == 0)
                {
                    await Task.Delay(20);
                }
            }

            Check.Require(code.Length > 0, "no code arrived");
            Check.Ok(await client.SignUpAsync(user, code, "Fresh-Horse-42"), "sign up");
            Check.That(store.Text.Contains("\"key_id\""), "the host store holds the chain");

            Check.Ok(await client.ChangePasswordAsync("Fresh-Horse-42", "Newer-Horse-43"), "change password");
            Check.That(Check.Ok(await client.SetPromoOptOutAsync(true), "opt out"), "opt out stands");
            Check.Ok(await client.StoreVarAsync("theme", "dark", "keep-1"), "store var");
            var vars = Check.Ok(await client.FetchVarsAsync(new[] { "theme" }), "fetch vars");
            Check.That(vars.TryGetValue("theme", out var theme) && theme == "dark", "var value");

            foreach (var kind in new[] { "open", "export", "export" })
            {
                var e = new TrackedEvent(kind);
                e.Extra["from"] = "test";
                Check.Ok(client.Track(e), "track");
            }

            var invalid = client.Track(new TrackedEvent(string.Empty));
            Check.That(!invalid.Ok && invalid.Error!.Code == "event_invalid", "empty event: " + invalid);
            Check.Ok(await client.FlushAsync(), "flush");
            Check.That(server.Count("/_test/telemetry") == 3, "telemetry count");

            var data = Encoding.UTF8.GetBytes("hosted bytes \u0001\u0002");
            Check.Ok(await client.UploadAsync("saves/slot1.dat", data), "upload");
            Check.That(Check.Ok(await client.DownloadAsync("saves/slot1.dat"), "download").SequenceEqual(data), "bytes back");
            var source = dir.File("source.bin");
            File.WriteAllBytes(source, Enumerable.Range(0, 70000).Select(i => (byte)i).ToArray());
            Check.Ok(await client.UploadFileAsync("saves/slot2.dat", source), "upload file");
            var target = dir.File("target.bin");
            Check.That(Check.Ok(await client.DownloadToFileAsync("saves/slot2.dat", target), "download file") == 70000, "file size");
            Check.That(File.ReadAllBytes(target).SequenceEqual(File.ReadAllBytes(source)), "file bytes");
            var listed = Check.Ok(await client.DataListAsync(), "data list");
            Check.That(listed.Objects.Select(o => o.Key).OrderBy(k => k).SequenceEqual(new[] { "saves/slot1.dat", "saves/slot2.dat" }), "listed keys");
            var missing = await client.DownloadAsync("missing.dat");
            Check.That(!missing.Ok && missing.Error!.Code == "refused" && missing.Error.Status == Status.ResourceNotFound, "missing file: " + missing);
        }

        // The host store carried the chain: a new client resumes from it alone.
        using (var again = Check.Ok(HexlmClient.Create(config), "create again"))
        {
            Check.Ok(await again.ResumeAsync(), "resume");
            Check.Ok(await again.CheckMessagesAsync(), "check messages");
            Check.Ok(await again.SignOutAsync(), "sign out");
            var old = await again.SignInAccountAsync(user, "Fresh-Horse-42");
            Check.That(!old.Ok && old.Error!.ReturnCode > 0 && (int?)old.Error.Status == old.Error.ReturnCode, "old password: " + old);
            Check.That(old.Error?.Category == "auth_session", "category " + old.Error?.Category);
            Check.Ok(await again.SignInAccountAsync(user, "Newer-Horse-43"), "new password");
        }

        Check.That(store.Saves >= 2, "saves " + store.Saves);
    }

    [Test]
    public static async Task DeliversHeldMessagesAsEvents()
    {
        using var server = new TestServer();
        var account = JsonValue.Object();
        account.Set("user_name", JsonValue.From("erin"));
        account.Set("password", JsonValue.From(TestServer.Password));
        server.Call("POST", "/_test/users", account);
        using var dir = new TempDir();
        using var client = Check.Ok(HexlmClient.Create(server.Config(dir.Path)), "create");
        Check.Ok(await client.SignInAccountAsync("erin", TestServer.Password), "sign in");

        var messages = new BlockingCollection<HexlmMessage>();
        client.MessageReceived += (_, m) => messages.Add(m);
        server.Queue("erin", "hello from the console");
        Check.Ok(await client.CheckMessagesAsync(), "check messages");
        Check.That(messages.TryTake(out var message, 5000) && message.Content == "hello from the console" && message.Id.Length > 0, "message event");
        // A message counts as shown once the handler returned: it is not delivered twice.
        Check.Ok(await client.CheckMessagesAsync(), "check again");
        Check.That(!messages.TryTake(out _, 500), "the message came once");
    }

    [Test]
    public static async Task SignsInByWechatScan()
    {
        using var server = new TestServer();
        server.Call("POST", "/_test/signup_policy", "{\"mode\":\"scan\"}");
        using var dir = new TempDir();
        using var client = Check.Ok(HexlmClient.Create(server.Config(dir.Path)), "create");

        // The user scans while the SDK polls: the provider's callback lands from another thread.
        var url = string.Empty;
        Task? scan = null;
        client.OAuthPromptShown += (_, prompt) =>
        {
            url = prompt.Url;
            scan = Task.Run(() =>
            {
                var at = url.IndexOf("state=", StringComparison.Ordinal) + 6;
                var end = url.IndexOfAny(new[] { '&', '#' }, at);
                var body = JsonValue.Object();
                body.Set("state", JsonValue.From(url.Substring(at, end - at)));
                body.Set("code", JsonValue.From("code-1"));
                body.Set("subject", JsonValue.From("openid-1"));
                var done = server.Call("POST", "/_test/oauth/complete", body);
                Check.That(done.Get("result")?.AsString() == "done", "oauth complete: " + done);
            });
        };
        Check.Ok(await client.SignInOAuthAsync("wechat"), "sign in by scan");
        if (scan != null)
        {
            await scan;
        }

        Check.That(url.StartsWith("https://open.weixin.qq.com/connect/qrconnect?", StringComparison.Ordinal) && url.EndsWith("#wechat_redirect", StringComparison.Ordinal), url);
        var redirect = Uri.EscapeDataString(server.PublicBaseUrl + "/api/oauth/callback/wechat");
        Check.That(url.Contains("appid=app-wechat&redirect_uri=" + redirect + "&response_type=code&scope=snsapi_login&state="), url);
        var bindings = Check.Ok(await client.OAuthBindingsAsync(), "bindings");
        Check.That(bindings.Count == 1 && bindings[0].ProviderId == "wechat", "one wechat binding");
    }

    [Test]
    public static async Task SignsInWithDogsAndVerifiesAnUpgrade()
    {
        using var server = new TestServer();
        using var dir = new TempDir();
        var config = server.Config(dir.Path);
        config.Platform = "windows";
        config.VersionCode = 1;
        config.CodeSignKey = server.CodeSignKey;
        config.SoftDog = new SoftDog("ed25519", Enumerable.Repeat((byte)0x42, 32).ToArray());
        using (var client = Check.Ok(HexlmClient.Create(config), "create"))
        {
            // RFC 8032's key for the seed, as Go's ed25519.NewKeyFromSeed makes it.
            var dog = client.Dog();
            Check.Require(dog != null && dog.KeyVer == "ed25519", "soft dog");
            Check.That(dog!.PublicKey == "2152f8d19b791d24453242e15f2eab6cb7cffa7b6a5ed30097960e069881db12", "public key " + dog.PublicKey);
            RegisterDog(server, dog.KeyVer, dog.PublicKey, "SN-ED");
            Check.Ok(await client.SignInDogAsync(), "sign in with the dog");
            var grace = Check.Ok(await client.OfflineAsync(), "offline");
            Check.That(grace.Allowed && grace.UntilMs > NowMs() + 3600000, "grace window");

            var published = server.Call("POST", "/_test/releases", "{\"version_code\":2,\"platform\":\"windows\"}");
            var sha = published.Get("sha256")?.AsString() ?? string.Empty;
            var offer = Check.Ok(await client.CheckReleaseAsync(), "release check");
            Check.Require(offer != null, "an offer");
            var verified = Check.Ok(client.VerifyRelease(offer!), "verify");
            Check.That(verified.Manifest.Format == "hexlm-manifest-1" && verified.Manifest.VersionCode == 2 && verified.Manifest.Sha256 == sha && verified.Manifest.Platform == "windows", "manifest");

            var package = dir.File("package.bin");
            Check.Ok(await client.DownloadReleaseAsync(offer!, package), "download release");
            Check.That(Hex(Sha256(File.ReadAllBytes(package))) == sha, "package digest");
            Check.That(!File.Exists(package + ".part"), "no partial file left");

            // A manifest altered after signing is refused.
            Check.Require(ReleaseOffer.TryFromJson(offer!.ToJson(), out var tampered), "copy offer");
            tampered.Manifest = tampered.Manifest.Concat(new[] { (byte)' ' }).ToArray();
            var refused = client.VerifyRelease(tampered);
            Check.That(!refused.Ok && refused.Error!.Code == "release_rejected", "tampered manifest: " + refused);
        }

        // A P-256 dog signs r||s over SHA-256, which the server checks the same way.
        using var p256Dir = new TempDir();
        var p256Config = server.Config(p256Dir.Path);
        p256Config.SoftDog = new SoftDog("p256");
        using var p256 = Check.Ok(HexlmClient.Create(p256Config), "create p256");
        var key = p256.Dog();
        Check.Require(key != null && key.PublicKey.Length == 66 && (key.PublicKey.StartsWith("02", StringComparison.Ordinal) || key.PublicKey.StartsWith("03", StringComparison.Ordinal)), "compressed p256 key");
        RegisterDog(server, "p256", key!.PublicKey, "SN-P256");
        Check.Ok(await p256.SignInDogAsync(), "sign in with p256");
        Check.Ok(await p256.CheckMessagesAsync(), "check messages");
    }

    [Test]
    public static async Task HostDogSignsThroughTheCallback()
    {
        using var server = new TestServer();
        using var dir = new TempDir();
        using var hostDog = new HostP256Dog();
        var config = server.Config(dir.Path);
        config.Dog = hostDog;
        using var client = Check.Ok(HexlmClient.Create(config), "create");
        var dog = client.Dog();
        Check.Require(dog != null && dog.KeyVer == "p256" && dog.PublicKey == hostDog.PublicKey, "the host's dog");
        RegisterDog(server, "p256", hostDog.PublicKey, "SN-HOST");
        Check.Ok(await client.SignInDogAsync(), "sign in through the host's dog");
        Check.That(hostDog.Signatures > 0, "the host signed");
        Check.Ok(await client.CheckMessagesAsync(), "session works");
    }

    [Test]
    public static async Task CancellingEndsTheWaitAndDisposeWaitsForTheCall()
    {
        using var server = new TestServer();
        server.Call("POST", "/_test/signup_policy", "{\"mode\":\"scan\"}");
        using var dir = new TempDir();
        var config = server.Config(dir.Path);
        config.OAuthTimeout = TimeSpan.FromSeconds(6);
        var client = Check.Ok(HexlmClient.Create(config), "create");

        using (var already = new CancellationTokenSource())
        {
            already.Cancel();
            var r = await client.ResumeAsync(already.Token);
            Check.That(!r.Ok && r.Error!.Code == "cancelled", "a cancelled token never reaches the SDK: " + r);
        }

        // Nobody scans: the SDK would poll for 6 s, the caller stops waiting after the prompt.
        using var cts = new CancellationTokenSource();
        client.OAuthPromptShown += (_, _) => cts.CancelAfter(200);
        var watch = Stopwatch.StartNew();
        var cancelled = await client.SignInOAuthAsync("wechat", null, cts.Token);
        Check.That(!cancelled.Ok && cancelled.Error!.Code == "cancelled", "cancelled sign-in: " + cancelled);
        Check.That(watch.ElapsedMilliseconds < 4000, "the wait ended at once: " + watch.ElapsedMilliseconds + " ms");

        // The abandoned call still runs in hexlm.dll; Dispose lets it finish before freeing it.
        client.Dispose();
        Check.That(watch.ElapsedMilliseconds >= 5000, "dispose waited for the call: " + watch.ElapsedMilliseconds + " ms");
        var after = await client.ResumeAsync();
        Check.That(!after.Ok && after.Error!.Code == "closed", "calls after dispose: " + after);
    }

    [Test]
    public static async Task AbandonedClientFinalizesAndEndsSessionWithoutDispose()
    {
        using var server = new TestServer();
        var account = JsonValue.Object();
        account.Set("user_name", JsonValue.From("gc-user"));
        account.Set("password", JsonValue.From(TestServer.Password));
        server.Call("POST", "/_test/users", account);
        using var dir = new TempDir();

        await SignInAndAbandonAsync(server, dir.Path);
        Check.Require(server.Count("/_test/sessions") == 1, "session active before GC");

        for (var i = 0; i < 10 && server.Count("/_test/sessions") != 0; i++)
        {
            GC.Collect(GC.MaxGeneration, GCCollectionMode.Forced, blocking: true);
            GC.WaitForPendingFinalizers();
            GC.Collect(GC.MaxGeneration, GCCollectionMode.Forced, blocking: true);
            if (server.Count("/_test/sessions") != 0)
            {
                await Task.Delay(50);
            }
        }

        Check.That(server.Count("/_test/sessions") == 0, "finalizer closed native client and ended session");
    }

    [MethodImpl(MethodImplOptions.NoInlining)]
    private static async Task SignInAndAbandonAsync(TestServer server, string dir)
    {
        var client = Check.Ok(HexlmClient.Create(server.Config(dir)), "create");
        Check.Ok(await client.SignInAccountAsync("gc-user", TestServer.Password), "sign in");
    }

    private static void RegisterDog(TestServer server, string keyVer, string publicKey, string serial)
    {
        var body = JsonValue.Object();
        body.Set("key_ver", JsonValue.From(keyVer));
        body.Set("public_key", JsonValue.From(publicKey));
        body.Set("serial", JsonValue.From(serial));
        server.Call("POST", "/_test/dogs", body);
    }

    private static long NowMs() => (long)(DateTime.UtcNow - new DateTime(1970, 1, 1, 0, 0, 0, DateTimeKind.Utc)).TotalMilliseconds;

    private static byte[] Sha256(byte[] data)
    {
        using var sha = SHA256.Create();
        return sha.ComputeHash(data);
    }

    private static string Hex(byte[] bytes) => string.Concat(bytes.Select(b => b.ToString("x2")));

    /// <summary>A chain store in memory, as a host with its own storage would keep it.</summary>
    private sealed class MemoryStore : IChainStore
    {
        private readonly object _lock = new();
        private byte[]? _data;

        public int Saves { get; private set; }

        public string Text
        {
            get
            {
                lock (_lock)
                {
                    return _data == null ? string.Empty : Encoding.UTF8.GetString(_data);
                }
            }
        }

        public byte[]? Load()
        {
            lock (_lock)
            {
                return _data;
            }
        }

        public void Save(byte[] data)
        {
            lock (_lock)
            {
                _data = data;
                Saves++;
            }
        }

        public void Delete()
        {
            lock (_lock)
            {
                _data = null;
            }
        }
    }

    /// <summary>A P-256 key held by the host, signing r||s over SHA-256 as a hardware key does.</summary>
    private sealed class HostP256Dog : IHexlmDog, IDisposable
    {
        private int _signatures;
#if NET8_0_OR_GREATER
        private readonly ECDsa _key = ECDsa.Create(ECCurve.NamedCurves.nistP256);

        public HostP256Dog()
        {
            var q = _key.ExportParameters(false).Q;
            PublicKey = Compressed(q.X!, q.Y!);
        }
#else
        private readonly ECDsaCng _key = new(256);

        public HostP256Dog()
        {
            // BCRYPT_ECCKEY_BLOB: magic, length, then X and Y.
            var blob = _key.Key.Export(CngKeyBlobFormat.EccPublicBlob);
            PublicKey = Compressed(blob.Skip(8).Take(32).ToArray(), blob.Skip(40).Take(32).ToArray());
        }
#endif

        public string KeyVer => "p256";

        public string PublicKey { get; }

        public int Signatures => Volatile.Read(ref _signatures);

        public byte[]? Sign(byte[] message)
        {
            Interlocked.Increment(ref _signatures);
#if NET8_0_OR_GREATER
            return _key.SignData(message, HashAlgorithmName.SHA256);
#else
            return _key.SignData(message);
#endif
        }

        public void Dispose() => _key.Dispose();

        private static string Compressed(byte[] x, byte[] y) => ((y[31] & 1) == 0 ? "02" : "03") + Hex(x);
    }
}

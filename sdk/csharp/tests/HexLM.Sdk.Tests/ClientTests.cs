using System;
using System.Collections.Concurrent;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Numerics;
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
    public static void NativeLibraryGuardVerifiesSha256AndDelegate()
    {
        using var dir = new TempDir();
        var probe = dir.File("probe.dll");
        var bytes = Encoding.UTF8.GetBytes("hexlm-native-guard-probe");
        File.WriteAllBytes(probe, bytes);
        var digest = Hex(Sha256(bytes));

        try
        {
            NativeLibraryGuard.ExpectedSha256 = digest.ToUpperInvariant();
            NativeLibraryGuard.VerifyLibrary = p => string.Equals(p, probe, StringComparison.OrdinalIgnoreCase);
            NativeLibraryGuard.VerifyOrThrow(probe);

            NativeLibraryGuard.ExpectedSha256 = new string('0', 64);
            var threwHash = false;
            try
            {
                NativeLibraryGuard.VerifyOrThrow(probe);
            }
            catch (BadImageFormatException)
            {
                threwHash = true;
            }

            Check.That(threwHash, "mismatched SHA-256 must throw BadImageFormatException");

            NativeLibraryGuard.ExpectedSha256 = digest;
            NativeLibraryGuard.VerifyLibrary = _ => false;
            var threwDelegate = false;
            try
            {
                NativeLibraryGuard.VerifyOrThrow(probe);
            }
            catch (BadImageFormatException)
            {
                threwDelegate = true;
            }

            Check.That(threwDelegate, "rejected VerifyLibrary delegate must throw BadImageFormatException");
        }
        finally
        {
            NativeLibraryGuard.ExpectedSha256 = null;
            NativeLibraryGuard.VerifyLibrary = null;
        }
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

        // Release builds gate out soft_dog so callers must supply a host hardware-key callback.
        var softCfg = server.Config(dir.Path);
        softCfg.SoftDog = new SoftDog("ed25519", Enumerable.Repeat((byte)0x42, 32).ToArray());
        var softRefused = HexlmClient.Create(softCfg);
        Check.That(!softRefused.Ok && softRefused.Error!.Code == "invalid_argument", "soft_dog disabled in release: " + softRefused);

        var config = server.Config(dir.Path);
        config.Platform = "windows";
        config.VersionCode = 1;
        config.CodeSignKey = server.CodeSignKey;
        config.Dog = new HostEd25519Dog(Enumerable.Repeat((byte)0x42, 32).ToArray());
        using (var client = Check.Ok(HexlmClient.Create(config), "create"))
        {
            // RFC 8032's key for the seed, as Go's ed25519.NewKeyFromSeed makes it.
            var dog = client.Dog();
            Check.Require(dog != null && dog.KeyVer == "ed25519", "host ed25519 dog");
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
            Check.That(!Directory.EnumerateFiles(dir.Path, "*.part*").Any(), "no partial file left");

            // A manifest altered after signing is refused.
            Check.Require(ReleaseOffer.TryFromJson(offer!.ToJson(), out var tampered), "copy offer");
            tampered.Manifest = tampered.Manifest.Concat(new[] { (byte)' ' }).ToArray();
            var refused = client.VerifyRelease(tampered);
            Check.That(!refused.Ok && refused.Error!.Code == "release_rejected", "tampered manifest: " + refused);

            // VersionCode == 0 must fail closed on VerifyRelease.
            using var zeroDir = new TempDir();
            var zeroCfg = server.Config(zeroDir.Path);
            zeroCfg.Platform = "windows";
            zeroCfg.VersionCode = 0;
            zeroCfg.CodeSignKey = server.CodeSignKey;
            using var zeroClient = Check.Ok(HexlmClient.Create(zeroCfg), "create zero version code");
            var zeroRes = zeroClient.VerifyRelease(offer!);
            Check.That(!zeroRes.Ok && zeroRes.Error!.Code == "invalid_argument", "zero version code refused: " + zeroRes);
        }

        // A P-256 dog signs r||s over SHA-256, which the server checks the same way.
        using var p256Dir = new TempDir();
        using var hostP256 = new HostP256Dog();
        var p256Config = server.Config(p256Dir.Path);
        p256Config.Dog = hostP256;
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

    [Test]
    public static async Task AttestsAndVerifiesEntitlementLeases()
    {
        using var server = new TestServer();
        var account = JsonValue.Object();
        account.Set("user_name", JsonValue.From("lease-user"));
        account.Set("password", JsonValue.From(TestServer.Password));
        server.Call("POST", "/_test/users", account);
        using var dir = new TempDir();
        var config = server.Config(dir.Path);
        config.IsolateSession = true;

        using var client = Check.Ok(HexlmClient.Create(config), "create");
        Check.That(client.LatestLease() == null, "no lease before sign-in");

        Check.Ok(await client.SignInAccountAsync("lease-user", TestServer.Password), "sign in");
        var initial = client.LatestLease();
        Check.Require(initial != null, "LatestLease populated immediately after sign-in");
        Check.That(initial!.Lease.Length > 0 && initial.LeaseSig.Length == 64, "initial lease bytes and Ed25519 signature");
        Check.That(initial.Claims.EndUserId.Length > 0 && initial.Claims.SessionId.Length > 0, "initial lease claims");
        Check.That(initial.Claims.ExpiresAtMs > initial.Claims.IssuedAtMs, "initial lease expiry window");

        var initialVerified = Check.Ok(client.VerifyLease(initial.Lease, initial.LeaseSig), "verify bootstrap lease without nonce");
        Check.That(initialVerified.SessionId == initial.Claims.SessionId, "verified bootstrap session id");
        Check.Ok(client.VerifyLease(initial.Lease, initial.LeaseSig, Array.Empty<byte>()), "verify bootstrap lease with empty nonce");

        var nonce = Encoding.UTF8.GetBytes("cs-host-nonce-01");
        var att = Check.Ok(await client.AttestAsync(nonce), "attest with nonce");
        Check.That(att.Lease.Length > 0 && att.LeaseSig.Length == 64, "attested lease bytes and signature");
        Check.That(att.Claims.HostNonce.SequenceEqual(nonce), "attested lease echoes host nonce");
        Check.That(att.Claims.EndUserId == initial.Claims.EndUserId && att.Claims.SessionId == initial.Claims.SessionId, "attested identity matches session");

        var cached = client.LatestLease();
        Check.Require(cached != null, "LatestLease updated after attest");
        Check.That(cached!.Lease.SequenceEqual(att.Lease) && cached.Claims.HostNonce.SequenceEqual(nonce), "LatestLease reflects latest attestation");

        var verified = Check.Ok(client.VerifyLease(att.Lease, att.LeaseSig, nonce), "verify attested lease with nonce");
        Check.That(verified.HostNonce.SequenceEqual(nonce) && verified.SessionId == att.Claims.SessionId, "verified claims match");
        Check.Ok(client.VerifyLease(att.Lease, att.LeaseSig), "verify attested lease ignoring nonce");

        var wrongNonce = client.VerifyLease(att.Lease, att.LeaseSig, Encoding.UTF8.GetBytes("wrong-nonce-9999"));
        Check.That(!wrongNonce.Ok && wrongNonce.Error!.Code == "bad_response" && wrongNonce.Error.ErrorCode == HexlmErrorCode.BadResponse, "wrong nonce rejected: " + wrongNonce);

        var tamperedLease = (byte[])att.Lease.Clone();
        tamperedLease[tamperedLease.Length - 1] ^= 0x01;
        var badLease = client.VerifyLease(tamperedLease, att.LeaseSig, nonce);
        Check.That(!badLease.Ok && badLease.Error!.Code == "bad_response" && badLease.Error.ErrorCode == HexlmErrorCode.BadResponse, "tampered lease rejected: " + badLease);

        var tamperedSig = (byte[])att.LeaseSig.Clone();
        tamperedSig[0] ^= 0x80;
        var badSig = client.VerifyLease(att.Lease, tamperedSig, nonce);
        Check.That(!badSig.Ok && badSig.Error!.Code == "bad_response" && badSig.Error.ErrorCode == HexlmErrorCode.BadResponse, "tampered signature rejected: " + badSig);
    }

    [Test]
    public static async Task IsolatesSessionAndEnforcesSecurityConfig()
    {
        using var server = new TestServer();
        using var dirA = new TempDir();
        using var dirB = new TempDir();

        // Non-loopback plain http:// is refused unless AllowInsecureHttp is explicitly enabled.
        var insecure = server.Config(dirA.Path);
        insecure.ServerUrl = "http://example.com:8080";
        insecure.IsolateSession = true;
        var refusedHttp = HexlmClient.Create(insecure);
        Check.That(!refusedHttp.Ok && refusedHttp.Error!.Code == "invalid_argument" && refusedHttp.Error.ErrorCode == HexlmErrorCode.InvalidArgument, "non-loopback http refused: " + refusedHttp);

        insecure.AllowInsecureHttp = true;
        insecure.AllowUnauthenticatedRejects = true;
        using (var allowedHttp = Check.Ok(HexlmClient.Create(insecure), "non-loopback http allowed when opted in"))
        {
            Check.That(allowedHttp.DeviceId.Length > 0, "opted-in client initialized");
        }

        // PinMode accepts strict/report and rejects unknown modes.
        var badPinMode = server.Config(dirA.Path);
        badPinMode.IsolateSession = true;
        badPinMode.PinMode = "bogus";
        var badPinResult = HexlmClient.Create(badPinMode);
        Check.That(!badPinResult.Ok && badPinResult.Error!.Code == "invalid_argument", "invalid pin_mode rejected: " + badPinResult);

        foreach (var mode in new[] { HexlmConfig.PinModeStrict, HexlmConfig.PinModeReport })
        {
            var pinCfg = server.Config(dirA.Path);
            pinCfg.IsolateSession = true;
            pinCfg.CertPins.Add("sha256/" + Convert.ToBase64String(new byte[32]));
            pinCfg.PinMode = mode;
            using var pinClient = Check.Ok(HexlmClient.Create(pinCfg), "create with pin_mode=" + mode);
        }

        // IsolateSession keeps each client process-local so a second client cannot adopt its session.
        var account = JsonValue.Object();
        account.Set("user_name", JsonValue.From("iso-user"));
        account.Set("password", JsonValue.From(TestServer.Password));
        server.Call("POST", "/_test/users", account);

        var cfgA = server.Config(dirA.Path);
        cfgA.IsolateSession = true;
        var cfgB = server.Config(dirB.Path);
        cfgB.IsolateSession = true;

        using var clientA = Check.Ok(HexlmClient.Create(cfgA), "create isolated A");
        using var clientB = Check.Ok(HexlmClient.Create(cfgB), "create isolated B");
        Check.Ok(await clientA.SignInAccountAsync("iso-user", TestServer.Password), "sign in A");
        Check.That(clientA.LatestLease() != null, "A has active session lease");

        var resumeB = await clientB.ResumeAsync();
        Check.That(!resumeB.Ok && resumeB.Error!.Code == "sign_in_required", "isolated B does not inherit A's session: " + resumeB);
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

    /// <summary>RFC 8032 Ed25519 host key for tests on both net462 and net8.0 without soft_dog.</summary>
    private sealed class HostEd25519Dog : IHexlmDog
    {
        private static readonly BigInteger P = (BigInteger.One << 255) - 19;
        private static readonly BigInteger L = (BigInteger.One << 252) + BigInteger.Parse("27742317777372353535851937790883648493");
        private static readonly BigInteger D = Mod(-121665 * BigInteger.ModPow(121666, P - 2, P), P);
        private static readonly BigInteger Bx = BigInteger.Parse("15112221349535400772501151409588531511454012693041857206046113283949847762202");
        private static readonly BigInteger By = BigInteger.Parse("46316835694926478169428394003475163141307993866256225615783033603165251855960");
        private readonly struct Point
        {
            public readonly BigInteger X;
            public readonly BigInteger Y;
            public readonly BigInteger Z;
            public readonly BigInteger T;

            public Point(BigInteger x, BigInteger y, BigInteger z, BigInteger t)
            {
                X = x;
                Y = y;
                Z = z;
                T = t;
            }
        }

        private static readonly Point BasePoint = new(Bx, By, BigInteger.One, Mod(Bx * By, P));

        private readonly BigInteger _scalar;
        private readonly byte[] _prefix;
        private readonly byte[] _publicBytes;

        public HostEd25519Dog(byte[] seed)
        {
            var h = Sha512(seed);
            h[0] &= 248;
            h[31] &= 127;
            h[31] |= 64;
            _scalar = FromLittleEndian(h, 0, 32);
            _prefix = new byte[32];
            Buffer.BlockCopy(h, 32, _prefix, 0, 32);
            _publicBytes = EncodePoint(Mul(_scalar, BasePoint));
            PublicKey = Hex(_publicBytes);
        }

        public string KeyVer => "ed25519";

        public string PublicKey { get; }

        public byte[]? Sign(byte[] message)
        {
            var r = Mod(FromLittleEndian(Sha512(_prefix, message), 0, 64), L);
            var rBytes = EncodePoint(Mul(r, BasePoint));
            var k = Mod(FromLittleEndian(Sha512(rBytes, _publicBytes, message), 0, 64), L);
            var s = Mod(r + (k * _scalar), L);
            var sig = new byte[64];
            Buffer.BlockCopy(rBytes, 0, sig, 0, 32);
            Buffer.BlockCopy(ToLittleEndian32(s), 0, sig, 32, 32);
            return sig;
        }

        private static BigInteger Mod(BigInteger x, BigInteger m)
        {
            var r = x % m;
            return r.Sign < 0 ? r + m : r;
        }

        private static byte[] Sha512(params byte[][] parts)
        {
            using var sha = SHA512.Create();
            var total = parts.Sum(p => p.Length);
            var buf = new byte[total];
            var off = 0;
            foreach (var part in parts)
            {
                Buffer.BlockCopy(part, 0, buf, off, part.Length);
                off += part.Length;
            }

            return sha.ComputeHash(buf);
        }

        private static BigInteger FromLittleEndian(byte[] src, int offset, int count)
        {
            var buf = new byte[count + 1];
            Buffer.BlockCopy(src, offset, buf, 0, count);
            return new BigInteger(buf);
        }

        private static byte[] ToLittleEndian32(BigInteger value)
        {
            var raw = value.ToByteArray();
            var outBuf = new byte[32];
            Buffer.BlockCopy(raw, 0, outBuf, 0, Math.Min(32, raw.Length));
            return outBuf;
        }

        private static Point Add(Point p1, Point p2)
        {
            var a = Mod((p1.Y - p1.X) * (p2.Y - p2.X), P);
            var b = Mod((p1.Y + p1.X) * (p2.Y + p2.X), P);
            var c = Mod(p1.T * 2 * D * p2.T, P);
            var d = Mod(p1.Z * 2 * p2.Z, P);
            var e = Mod(b - a, P);
            var f = Mod(d - c, P);
            var g = Mod(d + c, P);
            var h = Mod(b + a, P);
            return new Point(Mod(e * f, P), Mod(g * h, P), Mod(f * g, P), Mod(e * h, P));
        }

        private static Point Mul(BigInteger k, Point point)
        {
            var res = new Point(BigInteger.Zero, BigInteger.One, BigInteger.One, BigInteger.Zero);
            var addend = point;
            while (k > 0)
            {
                if (!k.IsEven)
                {
                    res = Add(res, addend);
                }

                addend = Add(addend, addend);
                k >>= 1;
            }

            return res;
        }

        private static byte[] EncodePoint(Point pt)
        {
            var zinv = BigInteger.ModPow(pt.Z, P - 2, P);
            var x = Mod(pt.X * zinv, P);
            var y = Mod(pt.Y * zinv, P);
            var enc = ToLittleEndian32(y);
            if (!x.IsEven)
            {
                enc[31] |= 0x80;
            }

            return enc;
        }
    }
}

using System;
using System.Collections.Generic;
using System.IO;
using System.Runtime.InteropServices;
using System.Threading;
using System.Threading.Tasks;
using HexLM.Json;
using HexLM.Native;

namespace HexLM;

/// <summary>
/// One instance of the host's software talking to the HexLM server: signs in or resumes the
/// stored device chain, sends requests, and keeps the session alive in the background.
/// </summary>
/// <remarks>
/// Thread Safety: all members are thread-safe; calls may run concurrently.
/// Results: no method throws; failures come back as <see cref="HexlmResult.Error"/>.
/// Cancellation: hexlm.dll cannot stop a call midway, so a cancelled token ends the wait at
/// once with "cancelled" while the call itself runs on to its own timeout and its outcome is
/// dropped.
/// Events: raised on SDK threads or the calling thread, never under an SDK lock; marshal to the
/// UI thread yourself. Do not dispose the client from inside an event handler.
/// Lifecycle: <see cref="Dispose"/> closes the client (as <see cref="CloseAsync"/>) after waiting
/// for calls still in flight, then frees it.
/// </remarks>
public sealed class HexlmClient : IDisposable
{
    private readonly HexlmConfig _config;
    private readonly object _gate = new();
    private readonly object _disposeGate = new();
    // The delegates handed to hexlm.dll; also rooted on ClientHandle until hexlm_destroy returns.
    private readonly EventFn _onEvent;
    private readonly ConfirmFn _onConfirm;
    private readonly DogSignFn? _dogSign;
    private readonly StoreLoadFn? _storeLoad;
    private readonly StoreSaveFn? _storeSave;
    private readonly StoreDeleteFn? _storeDelete;
    private ClientHandle? _handle;
    private int _inFlight;
    private bool _disposed;

    private HexlmClient(HexlmConfig config)
    {
        _config = config;
        _onEvent = OnEvent;
        _onConfirm = OnConfirm;
        if (config.Dog != null)
        {
            _dogSign = OnDogSign;
        }

        if (config.Store != null)
        {
            _storeLoad = OnStoreLoad;
            _storeSave = OnStoreSave;
            _storeDelete = OnStoreDelete;
        }
    }

    /// <summary>A message the server held for the identity; it counts as shown once the handler returns.</summary>
    public event EventHandler<HexlmMessage>? MessageReceived;

    /// <summary>The server ended the session or refused to rebuild it.</summary>
    public event EventHandler<SessionEnd>? SessionEnded;

    /// <summary>A third-party sign-in has its authorization page ready to show.</summary>
    public event EventHandler<OAuthPrompt>? OAuthPromptShown;

    /// <summary>
    /// Asks the user whether to take the oldest device's slot when the device quota turns out full
    /// after a third-party authorization; null declines.
    /// </summary>
    public Func<bool>? ConfirmRebind { get; set; }

    /// <summary>The identifier this client sends for the machine.</summary>
    public string DeviceId { get; private set; } = string.Empty;

    /// <summary>The version of hexlm.dll, shared by all HexLM SDKs of a release.</summary>
    public static string SdkVersion
    {
        get
        {
            try
            {
#if !NET8_0_OR_GREATER
                NativeMethods.Preload();
#endif
                return NativeMethods.FromUtf8(NativeMethods.hexlm_version()) ?? string.Empty;
            }
            catch (Exception e) when (e is DllNotFoundException || e is EntryPointNotFoundException || e is BadImageFormatException)
            {
                return string.Empty;
            }
        }
    }

    /// <summary>
    /// Builds the client for one software line: checks the config, opens the session area shared
    /// by every instance of the line on this Windows logon, and counts this instance in.
    /// </summary>
    public static HexlmResult<HexlmClient> Create(HexlmConfig config)
    {
        if (config == null)
        {
            return HexlmResult<HexlmClient>.Failure(HexlmError.Invalid("config is required"));
        }

        var client = new HexlmClient(config);
        var hooks = new Hooks
        {
            OnEvent = Marshal.GetFunctionPointerForDelegate(client._onEvent),
            OnConfirm = Marshal.GetFunctionPointerForDelegate(client._onConfirm),
            DogSign = client._dogSign == null ? IntPtr.Zero : Marshal.GetFunctionPointerForDelegate(client._dogSign),
            StoreLoad = client._storeLoad == null ? IntPtr.Zero : Marshal.GetFunctionPointerForDelegate(client._storeLoad),
            StoreSave = client._storeSave == null ? IntPtr.Zero : Marshal.GetFunctionPointerForDelegate(client._storeSave),
            StoreDelete = client._storeDelete == null ? IntPtr.Zero : Marshal.GetFunctionPointerForDelegate(client._storeDelete),
        };
        var callbacks = new List<Delegate>(6) { client._onEvent, client._onConfirm };
        if (client._dogSign != null)
        {
            callbacks.Add(client._dogSign);
        }

        if (client._storeLoad != null)
        {
            callbacks.Add(client._storeLoad);
            callbacks.Add(client._storeSave!);
            callbacks.Add(client._storeDelete!);
        }

        try
        {
#if !NET8_0_OR_GREATER
            NativeMethods.Preload();
#endif
            var code = NativeMethods.hexlm_create(NativeMethods.Utf8(ConfigJson(config).ToString()), ref hooks, out var handle, out var error);
            var errorText = NativeMethods.TakeString(error);
            if (code != 0)
            {
                return HexlmResult<HexlmClient>.Failure(HexlmError.FromJson(code, errorText));
            }

            client._handle = new ClientHandle(handle, callbacks.ToArray());
        }
        catch (Exception e) when (e is DllNotFoundException || e is EntryPointNotFoundException || e is BadImageFormatException)
        {
            return HexlmResult<HexlmClient>.Failure(new HexlmError { ReturnCode = -9, Code = "system", Detail = "hexlm.dll cannot be loaded: " + e.Message });
        }

        var device = client.CallNow("device_id", "{}");
        client.DeviceId = device.Ok ? device.Value.Get("device_id")?.AsString() ?? string.Empty : string.Empty;
        return HexlmResult<HexlmClient>.Success(client);
    }

    // ---- Session ----------------------------------------------------------------------------

    /// <summary>Joins the session another instance holds, or rebuilds one from the stored chain; "sign_in_required" means show the sign-in.</summary>
    public Task<HexlmResult> ResumeAsync(CancellationToken ct = default) => PlainAsync("resume", JsonValue.Object(), ct);

    /// <summary>Ends the session for every instance and forgets the chain on this machine.</summary>
    public Task<HexlmResult> SignOutAsync(CancellationToken ct = default) => PlainAsync("sign_out", JsonValue.Object(), ct);

    /// <summary>
    /// Stops this instance after sending its telemetry. The last instance to close ends the session
    /// on the server; the chain stays for the next resume.
    /// </summary>
    public Task<HexlmResult> CloseAsync(CancellationToken ct = default) => PlainAsync("close", JsonValue.Object(), ct);

    /// <summary>The three offline grace rules applied to the stored chain; only hardware key identities get a window.</summary>
    public async Task<HexlmResult<Grace>> OfflineAsync(CancellationToken ct = default)
    {
        var r = await CallAsync("offline", JsonValue.Object(), _config.CallTimeout, false, ct).ConfigureAwait(false);
        return Map(r, v => new Grace
        {
            Allowed = v.Get("allowed")?.AsBool() ?? false,
            UntilMs = v.Get("until_ms") is { } u && u.TryInt64(out var until) ? until : 0,
            RolledBack = v.Get("rolled_back")?.AsBool() ?? false,
        });
    }

    /// <summary>Takes the messages the server holds now, raising <see cref="MessageReceived"/> for each.</summary>
    public Task<HexlmResult> CheckMessagesAsync(CancellationToken ct = default) => PlainAsync("check_messages", JsonValue.Object(), ct);

    /// <summary>The last entitlement snapshot the server sent, for display only; null before any.</summary>
    public RightsSnapshot? Rights()
    {
        var r = CallNow("rights", "{}");
        return r.Ok && RightsSnapshot.TryFromJson(r.Value, out var rights) ? rights : null;
    }

    /// <summary>The newest build the server offered at the last bootstrap, or null.</summary>
    public ReleaseOffer? OfferedRelease()
    {
        var r = CallNow("release_offer", "{}");
        return r.Ok && HexLM.ReleaseOffer.TryFromJson(r.Value, out var offer) ? offer : null;
    }

    /// <summary>The hardware key this client signs with, or null.</summary>
    public DogInfo? Dog()
    {
        var r = CallNow("dog", "{}");
        if (!r.Ok || r.Value.Kind != JsonKind.Object)
        {
            return null;
        }

        return new DogInfo { KeyVer = r.Value.Get("key_ver")?.AsString() ?? string.Empty, PublicKey = r.Value.Get("public_key")?.AsString() ?? string.Empty };
    }

    /// <summary>
    /// The latest verified server-signed entitlement lease from sign-in, resume, or
    /// <see cref="AttestAsync"/>; null before any.
    /// </summary>
    public Attestation? LatestLease()
    {
        var r = CallNow("lease", "{}");
        return r.Ok && TryParseAttestation(r.Value, out var attestation) ? attestation : null;
    }

    /// <summary>
    /// Requests a fresh server-signed entitlement lease bound to <paramref name="hostNonce"/>,
    /// verifies its signature and claims against this build's version key, and caches it.
    /// </summary>
    public async Task<HexlmResult<Attestation>> AttestAsync(byte[]? hostNonce = null, CancellationToken ct = default)
    {
        var request = JsonValue.Object();
        if (hostNonce != null && hostNonce.Length > 0)
        {
            request.Set("nonce", JsonValue.From(hostNonce));
        }

        var r = await CallAsync("attest", request, _config.CallTimeout, false, ct).ConfigureAwait(false);
        if (!r.Ok)
        {
            return HexlmResult<Attestation>.Failure(r.Error!);
        }

        return TryParseAttestation(r.Value, out var attestation)
            ? HexlmResult<Attestation>.Success(attestation)
            : HexlmResult<Attestation>.Failure(HexlmError.BadResponse("attest returned an invalid lease payload"));
    }

    /// <summary>
    /// Verifies a raw server-signed <see cref="EntitlementLease"/> and its signature against this
    /// build's version key, software line, version, expiry, and optional <paramref name="expectedNonce"/>.
    /// Pass null for <paramref name="expectedNonce"/> to skip nonce comparison.
    /// </summary>
    public HexlmResult<EntitlementLease> VerifyLease(byte[] lease, byte[] leaseSig, byte[]? expectedNonce = null)
    {
        if (lease == null)
        {
            return HexlmResult<EntitlementLease>.Failure(HexlmError.Invalid("lease is required"));
        }

        if (leaseSig == null)
        {
            return HexlmResult<EntitlementLease>.Failure(HexlmError.Invalid("leaseSig is required"));
        }

        var request = JsonValue.Object();
        request.Set("lease", JsonValue.From(lease));
        request.Set("lease_sig", JsonValue.From(leaseSig));
        if (expectedNonce != null)
        {
            request.Set("nonce", JsonValue.From(expectedNonce));
        }

        var r = CallNow("verify_lease", request.ToString());
        if (!r.Ok)
        {
            return HexlmResult<EntitlementLease>.Failure(r.Error!);
        }

        return r.Value.Get("valid")?.AsBool() == true &&
               r.Value.Get("parsed") is { } parsed &&
               EntitlementLease.TryFromJson(parsed, out var claims)
            ? HexlmResult<EntitlementLease>.Success(claims)
            : HexlmResult<EntitlementLease>.Failure(HexlmError.BadResponse("verify_lease returned no valid parsed lease"));
    }

    // ---- Sign-in ----------------------------------------------------------------------------

    /// <summary>
    /// Opens a new device chain with a raw identity; the helpers below build it for each mode. A
    /// refusal carries what comes next in <see cref="HexlmError.Reject"/>.
    /// </summary>
    public Task<HexlmResult> SignInAsync(IdentityPlain identity, CancellationToken ct = default)
    {
        var request = JsonValue.Object();
        request.Set("identity", identity.ToJson());
        return PlainAsync("sign_in", request, ct);
    }

    /// <summary>Signs in with a user name, an email address or a phone number, and a password.</summary>
    public Task<HexlmResult> SignInAccountAsync(string userName, string password, SignInOptions? options = null, CancellationToken ct = default)
    {
        var request = Options(options);
        request.Set("user_name", JsonValue.From(userName));
        request.Set("password", JsonValue.From(password));
        return PlainAsync("sign_in_account", request, ct);
    }

    /// <summary>Signs in with a card; a valid card the server has never seen opens a new identity.</summary>
    public Task<HexlmResult> SignInCardAsync(string card, SignInOptions? options = null, CancellationToken ct = default)
    {
        var request = Options(options);
        request.Set("card", JsonValue.From(card));
        return PlainAsync("sign_in_card", request, ct);
    }

    /// <summary>Signs in with the hardware key of <see cref="HexlmConfig.Dog"/> or <see cref="HexlmConfig.SoftDog"/>.</summary>
    public Task<HexlmResult> SignInDogAsync(SignInOptions? options = null, CancellationToken ct = default) =>
        PlainAsync("sign_in_dog", Options(options), ct);

    /// <summary>
    /// Signs in through wechat, qq, douyin, or an enterprise single sign-on in <see cref="HexlmConfig.Sso"/>:
    /// raises <see cref="OAuthPromptShown"/> once, then polls until the user authorized (success),
    /// the ticket expired (28), the provider refused (33), the identity provider was unreachable
    /// (31), or <see cref="HexlmConfig.OAuthTimeout"/> passed.
    /// </summary>
    public async Task<HexlmResult> SignInOAuthAsync(string providerId, SignInOptions? options = null, CancellationToken ct = default)
    {
        var request = Options(options);
        request.Set("provider_id", JsonValue.From(providerId));
        return await CallAsync("sign_in_oauth", request, _config.OAuthTimeout, true, ct).ConfigureAwait(false);
    }

    /// <summary>Adds a third-party key to the signed-in identity, polling like <see cref="SignInOAuthAsync"/>.</summary>
    public async Task<HexlmResult> BindOAuthAsync(string providerId, CancellationToken ct = default)
    {
        var request = JsonValue.Object();
        request.Set("provider_id", JsonValue.From(providerId));
        return await CallAsync("bind_oauth", request, _config.OAuthTimeout, true, ct).ConfigureAwait(false);
    }

    /// <summary>
    /// Asks for a code to open an account under <paramref name="userName"/>. The first call usually
    /// fails with "human_check" and the picture in <see cref="HexlmError.Reject"/>; answer it and call again.
    /// </summary>
    public Task<HexlmResult<CodeSent>> RequestSignUpCodeAsync(string userName, HumanAnswer? answer = null, CancellationToken ct = default) =>
        RequestCodeAsync("request_sign_up_code", userName, answer, ct);

    /// <summary>Asks for a code to set a new password on the account under <paramref name="userName"/>.</summary>
    public Task<HexlmResult<CodeSent>> RequestRecoverCodeAsync(string userName, HumanAnswer? answer = null, CancellationToken ct = default) =>
        RequestCodeAsync("request_recover_code", userName, answer, ct);

    /// <summary>Opens the account with the code that was sent and signs it in.</summary>
    public Task<HexlmResult> SignUpAsync(string userName, string code, string password, SignInOptions? options = null, CancellationToken ct = default) =>
        CodeSignInAsync("sign_up", userName, code, password, options, ct);

    /// <summary>Sets a new password with the code that was sent and signs in; the identity's other sessions end.</summary>
    public Task<HexlmResult> RecoverAsync(string userName, string code, string password, SignInOptions? options = null, CancellationToken ct = default) =>
        CodeSignInAsync("recover", userName, code, password, options, ct);

    // ---- Actions ----------------------------------------------------------------------------
    // Write actions carry an op id across all their retries; pass one kept across restarts to get
    // the first outcome again instead of a second run, or leave it null for a fresh one.

    /// <summary>Puts a card's entitlement onto the identity and returns the snapshot after it.</summary>
    public async Task<HexlmResult<RightsSnapshot?>> RedeemAsync(string card, string? opId = null, CancellationToken ct = default) =>
        Map(await ActAsync("redeem", new RedeemReq { CardCode = card }.ToJson(), opId, ct).ConfigureAwait(false), d => d.RightsSnapshot);

    /// <summary>Takes <paramref name="amount"/> off the coin balance and returns the balance left.</summary>
    public async Task<HexlmResult<long>> SpendCoinsAsync(long amount, string? opId = null, CancellationToken ct = default) =>
        Map(await ActAsync("coin_spend", new CoinSpendReq { Amount = amount }.ToJson(), opId, ct).ConfigureAwait(false), d => d.CoinSpend?.CoinBalance ?? 0);

    /// <summary>Changes the password of an account identity.</summary>
    public async Task<HexlmResult> ChangePasswordAsync(string oldPassword, string newPassword, string? opId = null, CancellationToken ct = default) =>
        await ActAsync("change_pass", new ChangePassReq { OldPass = oldPassword, NewPass = newPassword }.ToJson(), opId, ct).ConfigureAwait(false);

    /// <summary>Turns marketing messages off, or back on, and returns the switch as it stands.</summary>
    public async Task<HexlmResult<bool>> SetPromoOptOutAsync(bool optOut, string? opId = null, CancellationToken ct = default) =>
        Map(await ActAsync("promo_opt_out", new PromoOptOutReq { OptOut = optOut }.ToJson(), opId, ct).ConfigureAwait(false), d => d.PromoOptOut?.PromoOptOut ?? false);

    /// <summary>Ends the running freeze early and returns how much of it went unused.</summary>
    public async Task<HexlmResult<TimeSpan>> UnfreezeAsync(string? opId = null, CancellationToken ct = default) =>
        Map(await ActAsync("unfreeze", new UnfreezeReq().ToJson(), opId, ct).ConfigureAwait(false), d => TimeSpan.FromMilliseconds(d.Unfreeze?.UnusedMs ?? 0));

    /// <summary>
    /// Removes a provider's key. <paramref name="nativeProof"/> is the identity's own password or
    /// card, showing it can still sign in without the key; empty for an identity with neither.
    /// </summary>
    public async Task<HexlmResult> UnbindOAuthAsync(string providerId, string nativeProof, string? opId = null, CancellationToken ct = default) =>
        await ActAsync("oauth_unbind", new OAuthUnbindReq { ProviderId = providerId, NativeProof = nativeProof }.ToJson(), opId, ct).ConfigureAwait(false);

    /// <summary>Lists the third-party keys of the identity.</summary>
    public async Task<HexlmResult<List<OAuthBindingInfo>>> OAuthBindingsAsync(CancellationToken ct = default) =>
        Map(await ReadAsync("oauth_list", new OAuthListReq().ToJson(), ct).ConfigureAwait(false), d => d.OauthList?.Bindings ?? new List<OAuthBindingInfo>());

    /// <summary>Reads cloud variables; a line key wins over a user key of the same name.</summary>
    public async Task<HexlmResult<Dictionary<string, string>>> FetchVarsAsync(IEnumerable<string> keys, CancellationToken ct = default) =>
        Map(await ReadAsync("var_fetch", new VarFetchReq { Keys = new List<string>(keys) }.ToJson(), ct).ConfigureAwait(false), d => d.VarFetch?.Values ?? new Dictionary<string, string>());

    /// <summary>Writes a cloud variable of the identity.</summary>
    public async Task<HexlmResult> StoreVarAsync(string key, string value, string? opId = null, CancellationToken ct = default) =>
        await ActAsync("var_store", new VarStoreReq { Key = key, Value = value }.ToJson(), opId, ct).ConfigureAwait(false);

    /// <summary>Removes a cloud variable of the identity.</summary>
    public async Task<HexlmResult> DeleteVarAsync(string key, string? opId = null, CancellationToken ct = default) =>
        await ActAsync("var_delete", new VarDeleteReq { Key = key }.ToJson(), opId, ct).ConfigureAwait(false);

    /// <summary>Reads a hosted link.</summary>
    public async Task<HexlmResult<string>> FetchLinkAsync(string key, CancellationToken ct = default) =>
        Map(await ReadAsync("link_fetch", new LinkFetchReq { Key = key }.ToJson(), ct).ConfigureAwait(false), d => d.LinkFetch?.Url ?? string.Empty);

    /// <summary>Keeps a set of credential fields under <paramref name="key"/>; empty fields delete it.</summary>
    public async Task<HexlmResult> StoreCredAsync(string key, IDictionary<string, string> fields, string? opId = null, CancellationToken ct = default) =>
        await ActAsync("cred_store", new CredStoreReq { Key = key, Fields = new Dictionary<string, string>(fields) }.ToJson(), opId, ct).ConfigureAwait(false);

    /// <summary>Reads the credential fields kept under <paramref name="key"/>.</summary>
    public async Task<HexlmResult<Dictionary<string, string>>> FetchCredAsync(string key, CancellationToken ct = default) =>
        Map(await ReadAsync("cred_fetch", new CredFetchReq { Key = key }.ToJson(), ct).ConfigureAwait(false), d => d.CredFetch?.Fields ?? new Dictionary<string, string>());

    /// <summary>Asks for the newest build this terminal can install; null when there is none. Check it with <see cref="VerifyRelease"/>.</summary>
    public async Task<HexlmResult<ReleaseOffer?>> CheckReleaseAsync(CancellationToken ct = default) =>
        Map(await ReadAsync("release_check", new ReleaseCheckReq().ToJson(), ct).ConfigureAwait(false),
            d => d.ReleaseCheck != null && d.ReleaseCheck.LatestVersionId.Length > 0 ? d.ReleaseCheck : null);

    /// <summary>Reads what the line sells in the app and the wallets it takes.</summary>
    public async Task<HexlmResult<PriceListResp>> PriceListAsync(CancellationToken ct = default) =>
        Map(await ReadAsync("price_list", new PriceListReq().ToJson(), ct).ConfigureAwait(false), d => d.PriceList ?? new PriceListResp());

    /// <summary>Opens an order; the pay parameter is what the host shows as a QR code.</summary>
    public async Task<HexlmResult<BuyInAppResp>> BuyInAppAsync(BuyInAppReq request, string? opId = null, CancellationToken ct = default) =>
        Map(await ActAsync("buy_in_app", request.ToJson(), opId, ct).ConfigureAwait(false), d => d.BuyInApp ?? new BuyInAppResp());

    /// <summary>Reads an order; the host asks at its own pace while the user pays.</summary>
    public async Task<HexlmResult<OrderStateResp>> OrderStateAsync(string purchaseId, CancellationToken ct = default) =>
        Map(await ReadAsync("order_state", new OrderStateReq { PurchaseId = purchaseId }.ToJson(), ct).ConfigureAwait(false), d => d.OrderState ?? new OrderStateResp());

    /// <summary>Reads the identity's invite code and what it brought in.</summary>
    public async Task<HexlmResult<InviteInfoResp>> InviteInfoAsync(CancellationToken ct = default) =>
        Map(await ReadAsync("invite_info", new InviteInfoReq().ToJson(), ct).ConfigureAwait(false), d => d.InviteInfo ?? new InviteInfoResp());

    /// <summary>Appeals the enforcement record a notice named; sending it again returns the appeal already filed.</summary>
    public async Task<HexlmResult<AppealSubmitResp>> SubmitAppealAsync(string recordId, string reason, CancellationToken ct = default) =>
        Map(await ReadAsync("appeal_submit", new AppealSubmitReq { RecordId = recordId, Reason = reason }.ToJson(), ct).ConfigureAwait(false), d => d.AppealSubmit ?? new AppealSubmitResp());

    /// <summary>Gets a short-lived credential to call one of the line's cloud functions directly.</summary>
    public async Task<HexlmResult<FuncTicketResp>> FuncTicketAsync(string functionId, CancellationToken ct = default) =>
        Map(await ReadAsync("func_ticket", new FuncTicketReq { FunctionId = functionId }.ToJson(), ct).ConfigureAwait(false), d => d.FuncTicket ?? new FuncTicketResp());

    /// <summary>Lists the identity's hosted files with its usage and quota.</summary>
    public async Task<HexlmResult<DataListResp>> DataListAsync(CancellationToken ct = default) =>
        Map(await ReadAsync("data_list", new DataListReq().ToJson(), ct).ConfigureAwait(false), d => d.DataList ?? new DataListResp());

    /// <summary>Removes the hosted file kept under <paramref name="key"/>.</summary>
    public async Task<HexlmResult> DataDeleteAsync(string key, string? opId = null, CancellationToken ct = default) =>
        await ActAsync("data_delete", new DataDeleteReq { Key = key }.ToJson(), opId, ct).ConfigureAwait(false);

    // ---- Telemetry --------------------------------------------------------------------------

    /// <summary>
    /// Queues an event without waiting on the network. Once 100 events are queued and a session is
    /// up, a batch of 100 goes out in the background; the rest go out on each heartbeat and at close.
    /// Keeps the 1000 newest in memory. Fails with "event_invalid" for an event the server would refuse.
    /// </summary>
    public HexlmResult Track(TrackedEvent e)
    {
        var request = JsonValue.Object();
        request.Set("type", JsonValue.From(e.Type));
        request.Set("feat_code", JsonValue.From(e.FeatCode ?? string.Empty));
        request.Set("at_ms", JsonValue.From(e.AtMs));
        var extra = JsonValue.Object();
        foreach (var pair in e.Extra)
        {
            extra.Set(pair.Key, JsonValue.From(pair.Value));
        }

        request.Set("extra", extra);
        return CallNow("track", request.ToString());
    }

    /// <summary>Sends every queued event now; a batch that fails goes back to the front of the queue.</summary>
    public Task<HexlmResult> FlushAsync(CancellationToken ct = default) => PlainAsync("flush", JsonValue.Object(), ct);

    // ---- Hosted files and upgrades ----------------------------------------------------------

    /// <summary>Hosts <paramref name="data"/> under <paramref name="key"/>, replacing what the key held.</summary>
    public async Task<HexlmResult> UploadAsync(string key, byte[] data, CancellationToken ct = default)
    {
        var request = JsonValue.Object();
        request.Set("key", JsonValue.From(key));
        request.Set("data", JsonValue.From(data));
        return await CallAsync("upload", request, _config.TransferTimeout, true, ct).ConfigureAwait(false);
    }

    /// <summary>Hosts the file at <paramref name="path"/> under <paramref name="key"/>.</summary>
    public async Task<HexlmResult> UploadFileAsync(string key, string path, CancellationToken ct = default)
    {
        var request = JsonValue.Object();
        request.Set("key", JsonValue.From(key));
        request.Set("path", JsonValue.From(Path.GetFullPath(path)));
        return await CallAsync("upload", request, _config.TransferTimeout, true, ct).ConfigureAwait(false);
    }

    /// <summary>Reads the hosted file under <paramref name="key"/>.</summary>
    public async Task<HexlmResult<byte[]>> DownloadAsync(string key, CancellationToken ct = default)
    {
        var request = JsonValue.Object();
        request.Set("key", JsonValue.From(key));
        var r = await CallAsync("download", request, _config.TransferTimeout, true, ct).ConfigureAwait(false);
        if (!r.Ok)
        {
            return HexlmResult<byte[]>.Failure(r.Error!);
        }

        return r.Value.Get("data") is { } data && data.TryBytes(out var bytes)
            ? HexlmResult<byte[]>.Success(bytes)
            : HexlmResult<byte[]>.Failure(HexlmError.BadResponse("download returned no data"));
    }

    /// <summary>Writes the hosted file under <paramref name="key"/> to <paramref name="path"/> and returns its size.</summary>
    public async Task<HexlmResult<long>> DownloadToFileAsync(string key, string path, CancellationToken ct = default)
    {
        var request = JsonValue.Object();
        request.Set("key", JsonValue.From(key));
        request.Set("path", JsonValue.From(Path.GetFullPath(path)));
        var r = await CallAsync("download", request, _config.TransferTimeout, true, ct).ConfigureAwait(false);
        return Map(r, v => v.Get("size") is { } s && s.TryInt64(out var size) ? size : 0);
    }

    /// <summary>
    /// Checks an offer before the host shows it: the manifest signature against
    /// <see cref="HexlmConfig.CodeSignKey"/>, then this line, this platform, a newer version code,
    /// and one this build may install over. "release_rejected" names the failed check.
    /// </summary>
    public HexlmResult<VerifiedRelease> VerifyRelease(ReleaseOffer offer)
    {
        var request = JsonValue.Object();
        request.Set("offer", offer.ToJson());
        var r = CallNow("verify_release", request.ToString());
        return Map(r, v =>
        {
            var m = v.Get("manifest") ?? JsonValue.Object();
            long Long(string name) => m.Get(name) is { } x && x.TryInt64(out var n) ? n : 0;
            string Text(string name) => m.Get(name)?.AsString() ?? string.Empty;
            return new VerifiedRelease
            {
                Manifest = new ReleaseManifest
                {
                    Format = Text("format"),
                    SoftwareId = Text("software_id"),
                    VersionId = Text("version_id"),
                    VersionNumber = Text("version_number"),
                    VersionCode = Long("version_code"),
                    Platform = Text("platform"),
                    DownloadUrl = Text("download_url"),
                    SizeBytes = Long("size_bytes"),
                    Sha256 = Text("sha256"),
                    MinVersionCode = Long("min_version_code"),
                },
                Title = v.Get("title")?.AsString() ?? string.Empty,
                Notes = v.Get("notes")?.AsString() ?? string.Empty,
            };
        });
    }

    /// <summary>
    /// Checks the offer again, then fetches its package to <paramref name="path"/>, writing beside
    /// it while hashing and moving it into place only when size and digest match.
    /// </summary>
    public async Task<HexlmResult> DownloadReleaseAsync(ReleaseOffer offer, string path, CancellationToken ct = default)
    {
        var request = JsonValue.Object();
        request.Set("offer", offer.ToJson());
        request.Set("path", JsonValue.From(Path.GetFullPath(path)));
        return await CallAsync("download_release", request, _config.TransferTimeout, true, ct).ConfigureAwait(false);
    }

    /// <summary>Closes the client if it is open and frees it, after calls still in flight finish.</summary>
    public void Dispose()
    {
        lock (_disposeGate)
        {
            ClientHandle? handle;
            lock (_gate)
            {
                if (_disposed)
                {
                    return;
                }

                _disposed = true;
                while (_inFlight > 0)
                {
                    Monitor.Wait(_gate);
                }

                handle = _handle;
                _handle = null;
            }

            handle?.Dispose();
        }
    }

    // ---- Plumbing ---------------------------------------------------------------------------

    private static JsonValue ConfigJson(HexlmConfig c)
    {
        var v = JsonValue.Object();
        v.Set("server_url", JsonValue.From(c.ServerUrl));
        v.Set("software_id", JsonValue.From(c.SoftwareId));
        v.Set("version_id", JsonValue.From(c.VersionId));
        v.Set("version_key", JsonValue.From(c.VersionKey));
        v.Set("app_version", JsonValue.From(c.AppVersion ?? string.Empty));
        v.Set("platform", JsonValue.From(c.Platform ?? string.Empty));
        v.Set("version_code", JsonValue.From(c.VersionCode));
        v.Set("code_sign_key", JsonValue.From(c.CodeSignKey ?? string.Empty));
        v.Set("device_id", JsonValue.From(c.DeviceId ?? string.Empty));
        v.Set("store_dir", JsonValue.From(c.StoreDir ?? string.Empty));
        if (c.StartJitter.HasValue)
        {
            // The SDK reads 0 as its default of 3 s and a negative value as none.
            var ms = (long)c.StartJitter.Value.TotalMilliseconds;
            v.Set("start_jitter_ms", JsonValue.From(ms > 0 ? ms : -1));
        }

        var sso = JsonValue.Object();
        foreach (var pair in c.Sso)
        {
            sso.Set(pair.Key, JsonValue.From(pair.Value));
        }

        v.Set("sso", sso);
        var pins = JsonValue.Array();
        foreach (var pin in c.CertPins)
        {
            pins.Add(JsonValue.From(pin));
        }

        v.Set("cert_pins", pins);
        if (!string.IsNullOrEmpty(c.PinMode))
        {
            v.Set("pin_mode", JsonValue.From(c.PinMode!));
        }

        if (c.AllowInsecureHttp)
        {
            v.Set("allow_insecure_http", JsonValue.From(true));
        }

        if (c.AllowUnauthenticatedRejects)
        {
            v.Set("allow_unauthenticated_rejects", JsonValue.From(true));
        }

        if (c.IsolateSession)
        {
            v.Set("isolate_session", JsonValue.From(true));
        }

        if (c.Dog != null)
        {
            var dog = JsonValue.Object();
            dog.Set("key_ver", JsonValue.From(c.Dog.KeyVer));
            dog.Set("public_key", JsonValue.From(c.Dog.PublicKey));
            v.Set("dog", dog);
        }
        else if (c.SoftDog != null)
        {
            var soft = JsonValue.Object();
            soft.Set("key_ver", JsonValue.From(c.SoftDog.KeyVer));
            if (c.SoftDog.Seed != null)
            {
                soft.Set("seed", JsonValue.From(c.SoftDog.Seed));
            }

            v.Set("soft_dog", soft);
        }

        return v;
    }

    private static JsonValue Options(SignInOptions? o)
    {
        var v = JsonValue.Object();
        if (o == null)
        {
            return v;
        }

        v.Set("rebind_confirm", JsonValue.From(o.RebindConfirm));
        v.Set("rebind_code", JsonValue.From(o.RebindCode ?? string.Empty));
        v.Set("device_label", JsonValue.From(o.DeviceLabel ?? string.Empty));
        v.Set("invite_code", JsonValue.From(o.InviteCode ?? string.Empty));
        return v;
    }

    private async Task<HexlmResult<CodeSent>> RequestCodeAsync(string method, string userName, HumanAnswer? answer, CancellationToken ct)
    {
        var request = JsonValue.Object();
        request.Set("user_name", JsonValue.From(userName));
        if (answer != null)
        {
            request.Set("human_id", JsonValue.From(answer.Id));
            request.Set("human_text", JsonValue.From(answer.Text));
        }

        var r = await CallAsync(method, request, _config.CallTimeout, false, ct).ConfigureAwait(false);
        return Map(r, v => new CodeSent
        {
            RetryAfterMs = v.Get("retry_after_ms") is { } x && x.TryInt64(out var ms) ? ms : 0,
            AgreementUrl = v.Get("agreement_url")?.AsString() ?? string.Empty,
        });
    }

    private Task<HexlmResult> CodeSignInAsync(string method, string userName, string code, string password, SignInOptions? options, CancellationToken ct)
    {
        var request = Options(options);
        request.Set("user_name", JsonValue.From(userName));
        request.Set("code", JsonValue.From(code));
        request.Set("password", JsonValue.From(password));
        return PlainAsync(method, request, ct);
    }

    private Task<HexlmResult<DailyResult>> ActAsync(string method, JsonValue request, string? opId, CancellationToken ct)
    {
        if (opId != null)
        {
            request.Set("op_id", JsonValue.From(opId));
        }

        return ReadAsync(method, request, ct);
    }

    private async Task<HexlmResult<DailyResult>> ReadAsync(string method, JsonValue request, CancellationToken ct)
    {
        var r = await CallAsync(method, request, _config.CallTimeout, false, ct).ConfigureAwait(false);
        if (!r.Ok)
        {
            return HexlmResult<DailyResult>.Failure(r.Error!);
        }

        return DailyResult.TryFromJson(r.Value, out var result)
            ? HexlmResult<DailyResult>.Success(result)
            : HexlmResult<DailyResult>.Failure(HexlmError.BadResponse("the result is not a DailyResult"));
    }

    private async Task<HexlmResult> PlainAsync(string method, JsonValue request, CancellationToken ct) =>
        await CallAsync(method, request, _config.CallTimeout, false, ct).ConfigureAwait(false);

    private static HexlmResult<T> Map<TIn, T>(HexlmResult<TIn> r, Func<TIn, T> pick) =>
        r.Ok ? HexlmResult<T>.Success(pick(r.Value)) : HexlmResult<T>.Failure(r.Error!);

    private static bool TryParseAttestation(JsonValue v, out Attestation attestation)
    {
        attestation = new Attestation();
        if (v.Kind != JsonKind.Object)
        {
            return false;
        }

        if (v.Get("lease") is not { } leaseVal || !leaseVal.TryBytes(out var lease))
        {
            return false;
        }

        if (v.Get("lease_sig") is not { } sigVal || !sigVal.TryBytes(out var leaseSig))
        {
            return false;
        }

        if (v.Get("parsed") is not { } parsedVal || !EntitlementLease.TryFromJson(parsedVal, out var claims))
        {
            return false;
        }

        attestation = new Attestation
        {
            Lease = lease,
            LeaseSig = leaseSig,
            Claims = claims,
        };
        return true;
    }

    // Runs one native call off the caller's thread. A cancelled token ends the wait; the native
    // call cannot be stopped and runs on to its own timeout, its result dropped.
    private Task<HexlmResult<JsonValue>> CallAsync(string method, JsonValue request, TimeSpan timeout, bool longWait, CancellationToken ct)
    {
        if (ct.IsCancellationRequested)
        {
            return Task.FromResult(HexlmResult<JsonValue>.Failure(HexlmError.Cancelled()));
        }

        request.Set("timeout_ms", JsonValue.From((long)timeout.TotalMilliseconds));
        var text = request.ToString();
        // Third-party sign-ins and transfers block for minutes; they get a thread of their own
        // rather than holding one of the pool's.
        var options = longWait ? TaskCreationOptions.LongRunning : TaskCreationOptions.DenyChildAttach;
        var work = Task.Factory.StartNew(() => CallNow(method, text), CancellationToken.None, options, TaskScheduler.Default);
        return ct.CanBeCanceled ? WaitOrCancel(work, ct) : work;
    }

    private static async Task<HexlmResult<JsonValue>> WaitOrCancel(Task<HexlmResult<JsonValue>> work, CancellationToken ct)
    {
        var cancelled = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
        using (ct.Register(() => cancelled.TrySetResult(true)))
        {
            if (await Task.WhenAny(work, cancelled.Task).ConfigureAwait(false) != work)
            {
                return HexlmResult<JsonValue>.Failure(HexlmError.Cancelled());
            }
        }

        return await work.ConfigureAwait(false);
    }

    private HexlmResult<JsonValue> CallNow(string method, string request)
    {
        ClientHandle? handle;
        lock (_gate)
        {
            if (_disposed || _handle == null || _handle.IsInvalid || _handle.IsClosed)
            {
                return HexlmResult<JsonValue>.Failure(new HexlmError { ReturnCode = -4, Code = "closed", Detail = "the client was disposed" });
            }

            handle = _handle;
            _inFlight++;
        }

        var addedRef = false;
        try
        {
            handle.DangerousAddRef(ref addedRef);
            var code = NativeMethods.hexlm_call(handle.DangerousGetHandle(), NativeMethods.Utf8(method), NativeMethods.Utf8(request), out var response);
            var text = NativeMethods.TakeString(response);
            if (code != 0)
            {
                return HexlmResult<JsonValue>.Failure(HexlmError.FromJson(code, text));
            }

            return text != null && JsonValue.TryParse(text, out var value)
                ? HexlmResult<JsonValue>.Success(value)
                : HexlmResult<JsonValue>.Failure(HexlmError.BadResponse("the SDK returned no result"));
        }
        catch (ObjectDisposedException)
        {
            return HexlmResult<JsonValue>.Failure(new HexlmError { ReturnCode = -4, Code = "closed", Detail = "the client was disposed" });
        }
        finally
        {
            if (addedRef)
            {
                handle.DangerousRelease();
            }

            lock (_gate)
            {
                _inFlight--;
                Monitor.PulseAll(_gate);
            }
        }
    }

    // ---- Callbacks from hexlm.dll; exceptions must never cross back into native code. -------

    private void OnEvent(IntPtr user, IntPtr eventJson)
    {
        try
        {
            var text = NativeMethods.FromUtf8(eventJson);
            if (text == null || !JsonValue.TryParse(text, out var e))
            {
                return;
            }

            switch (e.Get("type")?.AsString())
            {
                case "message":
                    var m = e.Get("message") ?? JsonValue.Object();
                    MessageReceived?.Invoke(this, new HexlmMessage
                    {
                        Id = m.Get("id")?.AsString() ?? string.Empty,
                        StyleId = m.Get("style_id") is { } s && s.TryUInt64(out var style) ? (uint)style : 0,
                        Content = m.Get("content")?.AsString() ?? string.Empty,
                        Priority = m.Get("priority") is { } p && p.TryInt64(out var priority) ? (MsgPriority)(int)priority : default,
                        RecordId = m.Get("record_id")?.AsString() ?? string.Empty,
                    });
                    break;
                case "session_end":
                    var end = new SessionEnd
                    {
                        Status = e.Get("status") is { } st && st.TryInt64(out var status) ? (Status)(int)status : default,
                        SignInRequired = e.Get("sign_in_required")?.AsBool() ?? false,
                    };
                    if (e.Get("reject") is { } r && RejectPayload.TryFromJson(r, out var reject))
                    {
                        end.Reject = reject;
                    }

                    SessionEnded?.Invoke(this, end);
                    break;
                case "oauth_prompt":
                    OAuthPromptShown?.Invoke(this, new OAuthPrompt
                    {
                        ProviderId = e.Get("provider_id")?.AsString() ?? string.Empty,
                        Url = e.Get("url")?.AsString() ?? string.Empty,
                        Browser = e.Get("browser")?.AsBool() ?? false,
                        AgreementUrl = e.Get("agreement_url")?.AsString() ?? string.Empty,
                    });
                    break;
            }
        }
        catch
        {
            // A host handler that throws must not take the SDK's thread down with it.
        }
    }

    private int OnConfirm(IntPtr user, IntPtr questionJson)
    {
        try
        {
            return ConfirmRebind != null && ConfirmRebind() ? 1 : 0;
        }
        catch
        {
            return 0;
        }
    }

    private int OnDogSign(IntPtr user, IntPtr message, UIntPtr length, IntPtr signature)
    {
        try
        {
            var bytes = new byte[(int)length.ToUInt32()];
            Marshal.Copy(message, bytes, 0, bytes.Length);
            var sig = _config.Dog!.Sign(bytes);
            if (sig == null || sig.Length != 64)
            {
                return 0;
            }

            Marshal.Copy(sig, 0, signature, 64);
            return 1;
        }
        catch
        {
            return 0;
        }
    }

    private int OnStoreLoad(IntPtr user, IntPtr buffer, UIntPtr capacity, IntPtr length)
    {
        try
        {
            var data = _config.Store!.Load();
            if (data == null)
            {
                return 1;
            }

            Marshal.WriteIntPtr(length, new IntPtr(data.Length));
            if (buffer != IntPtr.Zero && capacity.ToUInt64() >= (ulong)data.Length)
            {
                Marshal.Copy(data, 0, buffer, data.Length);
            }

            return 0;
        }
        catch
        {
            return -1;
        }
    }

    private int OnStoreSave(IntPtr user, IntPtr data, UIntPtr length)
    {
        try
        {
            var bytes = new byte[(int)length.ToUInt32()];
            Marshal.Copy(data, bytes, 0, bytes.Length);
            _config.Store!.Save(bytes);
            return 0;
        }
        catch
        {
            return -1;
        }
    }

    private int OnStoreDelete(IntPtr user)
    {
        try
        {
            _config.Store!.Delete();
            return 0;
        }
        catch
        {
            return -1;
        }
    }
}

/// <summary>
/// Owns the native hexlm_client pointer and keeps callback delegates rooted until hexlm_destroy
/// returns, so GC finalization cannot leave native threads invoking collected delegates.
/// </summary>
internal sealed class ClientHandle : SafeHandle
{
    private readonly Action<IntPtr> _destroy;
    private Delegate[]? _callbacks;

    internal ClientHandle(IntPtr handle, Delegate[] callbacks, Action<IntPtr>? destroy = null)
        : base(IntPtr.Zero, ownsHandle: true)
    {
        _callbacks = callbacks;
        _destroy = destroy ?? NativeMethods.hexlm_destroy;
        SetHandle(handle);
    }

    public override bool IsInvalid => handle == IntPtr.Zero;

    protected override bool ReleaseHandle()
    {
        _destroy(handle);
        // Keep delegates rooted across the native destroy call, which joins background SDK threads.
        GC.KeepAlive(_callbacks);
        _callbacks = null;
        return true;
    }
}

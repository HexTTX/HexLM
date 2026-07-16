using System.Text.Json;
using System.Text;
using XlmRuntime.Internal;
using XlmRuntime.Models;
namespace XlmRuntime;
public class XlmClient : IXlmClient
{
    private readonly XlmConfig _cfg;
    private readonly HttpTransport _http;
    private readonly KeyStore _signKey = new();
    private readonly KeyStore _versionKey = new();
    private readonly KeyStore _consultKey = new();
    private readonly KeyStore _sessionToken = new();
    private readonly KeyStore _resetToken = new();
    private byte[]? _reqPrivateKey;
    private CancellationTokenSource? _hbCts;
    private int _hbFailCount;
    private Action<XlmResult, HeartbeatStatus?, ErrorInfo?>? _hbCallback;
    private readonly object _hbLock = new();
    private int _hbIntervalSeconds = 30;
    private string _encMode = "plain";
    private string _lastErr = "";
    private ErrorInfo _lastErrInfo = new();
    public string LastError => _lastErr;
    public ErrorInfo LastErrorInfo => _lastErrInfo;
    public bool IsLoggedIn => !_sessionToken.Empty;

    public XlmClient(XlmConfig c)
    {
        _cfg = c; _http = new HttpTransport(c.BaseUrl, c.TimeoutMs);
        if (!string.IsNullOrEmpty(c.EncryptionMode)) _encMode = c.EncryptionMode;
        _signKey.Set(c.SignKey); _versionKey.Set(c.VersionKey); _consultKey.Set(c.ConsultKey);
    }
    public void Dispose()
    {
        StopHeartbeat(); _http.Dispose(); _signKey.Dispose(); _versionKey.Dispose();
        _consultKey.Dispose(); _sessionToken.Dispose(); _resetToken.Dispose();
    }

    private void SetError(XlmResult r, string cat, string msg, int hs = 0, int ac = 0)
    { _lastErr = msg; _lastErrInfo = new ErrorInfo { Result=r, HttpStatus=hs, ApiCode=ac, Category=cat, Message=msg }; }
    private long Unix() => DateTimeOffset.UtcNow.ToUnixTimeSeconds();
    private string Nonce() => Guid.NewGuid().ToString("N")[..16];
    private static string J(object o) => JsonSerializer.Serialize(o);

    private Dictionary<string, string> Hdrs(string path, string body, bool ns, string ts, string nonce, string responsePubKey = "")
    {
        var h = new Dictionary<string, string>
        {
            ["Content-Type"] = "application/json",
            ["X-App-ID"] = _cfg.AppId, ["X-Timestamp"] = ts,
            ["X-Nonce"] = nonce, ["X-Encryption-Mode"] = _encMode,
        };
        if (!string.IsNullOrEmpty(_cfg.DeviceId)) h["X-Device-ID"] = _cfg.DeviceId;
        if (!string.IsNullOrEmpty(_cfg.ClientVersion)) h["X-Version-ID"] = _cfg.ClientVersion;
        if (!string.IsNullOrEmpty(responsePubKey)) h["X-Response-Pub-Key"] = responsePubKey;
        if (SignHelper.ModeRequiresSign(_encMode) && !_versionKey.Empty)
        {
            var signBody = string.IsNullOrEmpty(responsePubKey) ? body : responsePubKey;
            h["X-Sign"] = SignHelper.CalculateRequestSign(path, signBody, ts, nonce, _versionKey.Get());
        }
        if (_encMode == "dynamic") h["X-Key-Lifecycle"] = "request";
        if (ns && !_sessionToken.Empty) h["X-Session-Token"] = _sessionToken.Get();
        return h;
    }

    private XlmResult Send(string method, string path, string body, bool ns, out string resp)
    {
        resp = "";
        if (ns && _sessionToken.Empty)
        { SetError(XlmResult.ErrorState, "state", "no session"); return XlmResult.ErrorState; }
        var ts = Unix().ToString(); var nonce = Nonce();
        var requestBody = body;
        byte[]? responsePrivateKey = null;
        var responsePubKey = "";

        if (!string.IsNullOrEmpty(body) && _encMode == "lightweight")
        {
            if (_versionKey.Empty) { SetError(XlmResult.ErrorInvalidArgument, "crypto", "version key required"); return XlmResult.ErrorInvalidArgument; }
            if (!LightweightCrypto.EncryptBase64(body, _versionKey.Get(), out requestBody, out var cryptoError))
            { SetError(XlmResult.ErrorInvalidArgument, "crypto", cryptoError); return XlmResult.ErrorInvalidArgument; }
        }
        else if (!string.IsNullOrEmpty(body) && _encMode == "static")
        {
            if (!StaticCrypto.EncryptBase64(body, _consultKey.Get(), _cfg.AppId, ts, out requestBody, out responsePrivateKey, out var cryptoError))
            { SetError(XlmResult.ErrorInvalidArgument, "crypto", cryptoError); return XlmResult.ErrorInvalidArgument; }
        }
        else if (!string.IsNullOrEmpty(body) && _encMode == "dynamic")
        {
            if (!DynamicCrypto.EncryptBase64(body, _consultKey.Get(), _cfg.AppId, ts, out requestBody, out responsePrivateKey, out var cryptoError))
            { SetError(XlmResult.ErrorInvalidArgument, "crypto", cryptoError); return XlmResult.ErrorInvalidArgument; }
        }

        if ((method == "GET" || method == "DELETE") && (_encMode == "static" || _encMode == "dynamic"))
        {
            if (!StaticCrypto.EncryptBase64("", _consultKey.Get(), _cfg.AppId, ts, out _, out responsePrivateKey, out var cryptoError))
            { SetError(XlmResult.ErrorInvalidArgument, "crypto", cryptoError); return XlmResult.ErrorInvalidArgument; }
            responsePubKey = StaticCrypto.PublicKeyBase64FromPrivateKeyForTest(responsePrivateKey!);
        }

        var hdrs = Hdrs(path, body, ns, ts, nonce, responsePubKey);
        var httpResp = method switch
        {
            "GET" => _http.GetJson(path, hdrs),
            "DELETE" => _http.DeleteJson(path, hdrs),
            _ => _http.PostJson(path, requestBody, hdrs),
        };
        var status = (int)httpResp.StatusCode;
        resp = httpResp.Content.ReadAsStringAsync().Result;
        if (status < 200 || status >= 300)
        { SetError(XlmResult.ErrorHttp, "http", $"http {status}", status); return XlmResult.ErrorHttp; }

        var responseTs = httpResp.Headers.TryGetValues("X-Timestamp", out var tsVals) ? tsVals.FirstOrDefault() ?? ts : ts;
        if (!string.IsNullOrEmpty(resp) && _encMode == "lightweight")
        {
            if (!LightweightCrypto.DecryptBase64(resp, _versionKey.Get(), out resp, out var cryptoError))
            { SetError(XlmResult.ErrorJson, "crypto", cryptoError); return XlmResult.ErrorJson; }
        }
        else if (!string.IsNullOrEmpty(resp) && _encMode == "static" && responsePrivateKey != null)
        {
            if (!StaticCrypto.DecryptBase64WithPrivateKey(resp, responsePrivateKey, _cfg.AppId, responseTs, out resp, out var cryptoError))
            { SetError(XlmResult.ErrorJson, "crypto", cryptoError); return XlmResult.ErrorJson; }
        }
        else if (!string.IsNullOrEmpty(resp) && _encMode == "dynamic" && responsePrivateKey != null)
        {
            if (!DynamicCrypto.DecryptBase64WithPrivateKey(resp, responsePrivateKey, _cfg.AppId, responseTs, out resp, out var cryptoError))
            { SetError(XlmResult.ErrorJson, "crypto", cryptoError); return XlmResult.ErrorJson; }
        }
        // Response signature verification
        if (!_signKey.Empty && httpResp.Headers.TryGetValues("X-Response-Sign", out var sigVals))
        {
            var sig = sigVals.FirstOrDefault();
            if (!string.IsNullOrEmpty(sig))
            {
                var exp = SignHelper.HmacSha256Hex(_signKey.Get(), resp);
                if (exp != sig)
                { SetError(XlmResult.ErrorJson, "crypto", "response signature mismatch"); return XlmResult.ErrorJson; }
            }
        }
        return XlmResult.Ok;
    }

    private XlmResult ParseCode(string json)
    {
        var c = JsonHelper.GetInt(json, "code", -1);
        if (c != 100) { SetError(XlmResult.ErrorApi, "api", JsonHelper.GetString(json, "message")); return XlmResult.ErrorApi; }
        return XlmResult.Ok;
    }

    public XlmResult GetConfig()
    {
        var ts = Unix().ToString(); var nonce = Nonce();
        var h = new Dictionary<string, string>
        { ["X-App-ID"] = _cfg.AppId, ["X-Timestamp"] = ts, ["X-Nonce"] = nonce };
        if (!string.IsNullOrEmpty(_cfg.DeviceId)) h["X-Device-ID"] = _cfg.DeviceId;
        if (!string.IsNullOrEmpty(_cfg.ClientVersion)) h["X-Version-ID"] = _cfg.ClientVersion;
        var resp = _http.GetJson("/public/client/config", h);
        var raw = resp.Content.ReadAsStringAsync().Result;
        var status = (int)resp.StatusCode;
        if (status < 200 || status >= 300)
        { SetError(XlmResult.ErrorHttp, "http", $"http {status}", status); return XlmResult.ErrorHttp; }
        var r = ParseCode(raw); if (r != XlmResult.Ok) return r;
        var e = JsonHelper.GetString(raw, "data.encryption_mode");
        var ck = JsonHelper.GetString(raw, "data.consult_key");
        var sk = JsonHelper.GetString(raw, "data.sign_key");
        var vk = JsonHelper.GetString(raw, "data.version_key");
        var cfgSig = JsonHelper.GetString(raw, "data.config_signature");
        if (!string.IsNullOrEmpty(cfgSig) && !_versionKey.Empty)
        {
            var bill = JsonHelper.GetString(raw, "data.billing_mode");
            var msg = $"{e}|{ck}|{bill}";
            var exp = SignHelper.HmacSha256Hex(_versionKey.Get(), msg);
            if (exp != cfgSig)
            { SetError(XlmResult.ErrorInvalidArgument, "crypto", "config signature mismatch"); return XlmResult.ErrorInvalidArgument; }
        }
        if (!string.IsNullOrEmpty(e)) _encMode = e;
        if (!string.IsNullOrEmpty(ck)) _consultKey.Set(ck);
        if (!string.IsNullOrEmpty(sk)) _signKey.Set(sk);
        if (!string.IsNullOrEmpty(vk)) _versionKey.Set(vk);
        return XlmResult.Ok;
    }

    public XlmResult Register(RegisterRequest r)
    {
        if (string.IsNullOrEmpty(r.Username) || string.IsNullOrEmpty(r.Password))
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "required"); return XlmResult.ErrorInvalidArgument; }
        return Send("POST", "/client/register", J(new { username = r.Username, password = r.Password }), false, out _);
    }

    public XlmResult ChangePassword(ChangePasswordRequest r)
    {
        if (string.IsNullOrEmpty(r.Username) || string.IsNullOrEmpty(r.OldPassword) || string.IsNullOrEmpty(r.NewPassword))
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "required"); return XlmResult.ErrorInvalidArgument; }
        return Send("POST", "/client/change-password", J(new { username = r.Username, old_password = r.OldPassword, new_password = r.NewPassword }), false, out _);
    }

    public XlmResult ResetRequest(ResetRequestInput r)
    {
        if (string.IsNullOrEmpty(r.Username)) { SetError(XlmResult.ErrorInvalidArgument, "argument", "username required"); return XlmResult.ErrorInvalidArgument; }
        return Send("POST", "/client/reset/request", J(new { username = r.Username }), false, out _);
    }

    public XlmResult VerifyReset(VerifyResetInput r)
    {
        if (string.IsNullOrEmpty(r.Username) || string.IsNullOrEmpty(r.Method))
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "required"); return XlmResult.ErrorInvalidArgument; }
        var result = Send("POST", "/client/reset/verify", J(new { username = r.Username, method = r.Method }), false, out var resp);
        if (result == XlmResult.Ok)
        { var t = JsonHelper.GetString(resp, "data.reset_token"); if (!string.IsNullOrEmpty(t)) _resetToken.Set(t); }
        return result;
    }

    public XlmResult SetPassword(SetPasswordInput r)
    {
        if (string.IsNullOrEmpty(r.Username) || string.IsNullOrEmpty(r.ResetToken) || string.IsNullOrEmpty(r.NewPassword))
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "required"); return XlmResult.ErrorInvalidArgument; }
        return Send("POST", "/client/reset/password", J(new { username = r.Username, reset_token = r.ResetToken, new_password = r.NewPassword }), false, out _);
    }

    public XlmResult ResetPassword(string username)
    {
        if (string.IsNullOrEmpty(username)) { SetError(XlmResult.ErrorInvalidArgument, "argument", "username required"); return XlmResult.ErrorInvalidArgument; }
        return ResetRequest(new ResetRequestInput { Username = username });
    }

    public XlmResult LoginAccount(LoginRequest r, out Balance b)
    {
        b = new Balance();
        if (string.IsNullOrEmpty(r.Username) || string.IsNullOrEmpty(r.Password))
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "required"); return XlmResult.ErrorInvalidArgument; }
        var body = J(new { authCode = r.Username, password = r.Password, device_id = _cfg.DeviceId, device_info = _cfg.DeviceInfo });
        var result = Send("POST", "/client/login", body, false, out var resp);
        if (result != XlmResult.Ok) return result;
        var r2 = ParseCode(resp); if (r2 != XlmResult.Ok) return r2;
        var t = JsonHelper.GetString(resp, "data.token");
        if (string.IsNullOrEmpty(t)) { SetError(XlmResult.ErrorJson, "json", "no token"); return XlmResult.ErrorJson; }
        _sessionToken.Set(t);
        b.BalanceTime = JsonHelper.GetInt(resp, "data.balance_time");
        b.BalancePoints = JsonHelper.GetInt(resp, "data.balance_points");
        b.HeartbeatInterval = JsonHelper.GetInt(resp, "data.heartbeat_interval");
        if (b.HeartbeatInterval > 0) _hbIntervalSeconds = b.HeartbeatInterval;
        return XlmResult.Ok;
    }

    public XlmResult Authorize(AuthorizeRequest r, out AccessDecision d)
    {
        d = new AccessDecision();
        if (r.Action != "run" && r.Action != "feature")
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "action must be run or feature"); return XlmResult.ErrorInvalidArgument; }
        var body = r.Action == "feature"
            ? J(new { action = r.Action, feature_code = r.FeatureCode, quantity = r.Quantity > 0 ? r.Quantity : 1 })
            : J(new { action = r.Action });
        var result = Send("POST", "/client/access/decision", body, true, out var resp);
        if (result != XlmResult.Ok) return result;
        var r2 = ParseCode(resp); if (r2 != XlmResult.Ok) return r2;
        d.Allowed = JsonHelper.GetBool(resp, "data.allowed");
        d.Reason = JsonHelper.GetString(resp, "data.reason");
        d.Message = JsonHelper.GetString(resp, "data.message");
        d.Action = JsonHelper.GetString(resp, "data.action");
        d.BillingMode = JsonHelper.GetString(resp, "data.billing_mode");
        d.BalanceTime = JsonHelper.GetInt(resp, "data.balance_time");
        d.BalancePoints = JsonHelper.GetInt(resp, "data.balance_points");
        d.SessionStatus = JsonHelper.GetString(resp, "data.session_status");
        d.FeatureCode = JsonHelper.GetString(resp, "data.feature_code");
        d.Quantity = JsonHelper.GetInt(resp, "data.quantity", 1);
        d.ServerTime = JsonHelper.GetInt64(resp, "data.server_time");
        return XlmResult.Ok;
    }

    public XlmResult Ping()
    {
        var ts = Unix().ToString(); var nonce = Nonce();
        var h = new Dictionary<string, string> { ["X-App-ID"] = _cfg.AppId, ["X-Timestamp"] = ts, ["X-Nonce"] = nonce };
        if (!string.IsNullOrEmpty(_cfg.DeviceId)) h["X-Device-ID"] = _cfg.DeviceId;
        return (int)_http.GetJson("/ping", h).StatusCode == 200 ? XlmResult.Ok : XlmResult.ErrorHttp;
    }

    public XlmResult Heartbeat(out HeartbeatStatus status)
    {
        status = new HeartbeatStatus();
        var result = Send("POST", "/client/heartbeat", "{}", true, out var resp);
        if (result != XlmResult.Ok) return result;
        var r2 = ParseCode(resp); if (r2 != XlmResult.Ok) return r2;
        status.ServerTime = JsonHelper.GetInt64(resp, "data.server_time");
        status.SessionStatus = JsonHelper.GetString(resp, "data.session_status");
        status.NextHeartbeat = JsonHelper.GetInt(resp, "data.next_heartbeat");
        if (status.NextHeartbeat > 0) _hbIntervalSeconds = status.NextHeartbeat;
        return XlmResult.Ok;
    }

    public XlmResult RechargeCard(string cardCode, out Balance b)
    {
        b = new Balance();
        if (string.IsNullOrEmpty(cardCode))
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "card_code required"); return XlmResult.ErrorInvalidArgument; }
        return Send("POST", "/client/recharge", J(new { cardCode }), true, out _);
    }

    public XlmResult UnbindDevice() => Send("POST", "/client/unbind", "{}", true, out _);

    public XlmResult Logout()
    {
        var r = Send("POST", "/client/logout", "{}", true, out _);
        if (r == XlmResult.Ok) _sessionToken.Clear(); StopHeartbeat();
        return r;
    }

    public XlmResult DeductPoints(int points, string reason, out Balance b)
    {
        b = new Balance();
        if (points <= 0)
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "points must be positive"); return XlmResult.ErrorInvalidArgument; }
        var result = Send("POST", "/client/deduct", J(new { points, reason }), true, out var resp);
        if (result != XlmResult.Ok) return result;
        var r2 = ParseCode(resp); if (r2 != XlmResult.Ok) return r2;
        b.BalanceTime = JsonHelper.GetInt(resp, "data.balance_time");
        b.BalancePoints = JsonHelper.GetInt(resp, "data.balance_points");
        b.HeartbeatInterval = JsonHelper.GetInt(resp, "data.heartbeat_interval", JsonHelper.GetInt(resp, "data.next_heartbeat"));
        return XlmResult.Ok;
    }

    public XlmResult CloudSave(string key, string value)
    {
        if (string.IsNullOrEmpty(key) || string.IsNullOrEmpty(value))
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "required"); return XlmResult.ErrorInvalidArgument; }
        return Send("POST", "/client/storage", J(new { key, value }), true, out _);
    }

    public XlmResult CloudRead(string key, out string value)
    {
        value = "";
        if (string.IsNullOrEmpty(key))
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "key required"); return XlmResult.ErrorInvalidArgument; }
        var result = Send("GET", $"/client/storage/{key}", "{}", true, out var resp);
        if (result != XlmResult.Ok) return result;
        value = JsonHelper.GetString(resp, "data.value");
        return XlmResult.Ok;
    }

    public XlmResult CloudList(out CloudEntry[] entries, out int count)
    {
        entries = []; count = 0;
        var result = Send("GET", "/client/storage", "{}", true, out var resp);
        if (result != XlmResult.Ok) return result;
        count = JsonHelper.GetInt(resp, "data.total", 0);
        entries = new CloudEntry[count];
        for (int i = 0; i < count; i++)
            entries[i] = new CloudEntry
            { Key = JsonHelper.GetString(resp, $"data.items[{i}].key"),
              Size = JsonHelper.GetInt64(resp, $"data.items[{i}].size"),
              UpdatedAt = JsonHelper.GetInt64(resp, $"data.items[{i}].updated_at") };
        return XlmResult.Ok;
    }

    public XlmResult CloudDel(string key)
    {
        if (string.IsNullOrEmpty(key))
        { SetError(XlmResult.ErrorInvalidArgument, "argument", "key required"); return XlmResult.ErrorInvalidArgument; }
        return Send("DELETE", $"/client/storage/{key}", "{}", true, out _);
    }

    public XlmResult SetHeartbeatCallback(Action<XlmResult, HeartbeatStatus?, ErrorInfo?>? callback)
    { lock (_hbLock) { _hbCallback = callback; } return XlmResult.Ok; }

    public XlmResult StartHeartbeat()
    {
        lock (_hbLock) { if (_hbCts != null) { SetError(XlmResult.ErrorState, "state", "heartbeat already running"); return XlmResult.ErrorState; } _hbCts = new CancellationTokenSource(); }
        _hbFailCount = 0;
        var ct = _hbCts.Token;
        Task.Run(async () =>
        {
            try
            {
                while (!ct.IsCancellationRequested)
                {
                    var result = Heartbeat(out var status);
                    if (result == XlmResult.Ok) _hbFailCount = 0; else _hbFailCount++;
                    Action<XlmResult, HeartbeatStatus?, ErrorInfo?>? cb;
                    lock (_hbLock) { cb = _hbCallback; }
                    if (cb != null) cb(result, result == XlmResult.Ok ? status : null, result == XlmResult.Ok ? null : LastErrorInfo);

                    var intervalSeconds = _hbIntervalSeconds > 0 ? _hbIntervalSeconds : 30;
                    var delay = intervalSeconds * (_hbFailCount switch { 0 or 1 => 1, 2 => 2, _ => 4 });
                    await Task.Delay(delay * 1000, ct).ConfigureAwait(false);
                }
            }
            catch (OperationCanceledException) { }
        });
        return XlmResult.Ok;
    }

    public void StopHeartbeat()
    {
        CancellationTokenSource? cts;
        lock (_hbLock) { cts = _hbCts; _hbCts = null; }
        cts?.Cancel(); cts?.Dispose();
    }

    public bool IsHeartbeatRunning { get { lock (_hbLock) { return _hbCts != null; } } }

    public XlmResult ClearSession() { _sessionToken.Clear(); return XlmResult.Ok; }
}

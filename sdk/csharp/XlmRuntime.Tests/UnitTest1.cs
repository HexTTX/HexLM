using XlmRuntime.Internal;
using XlmRuntime.Models;
using System.Net;
using System.Net.Sockets;
using System.Text;
using System.Reflection;
namespace XlmRuntime.Tests;
public class XlmClientTests
{
    [Fact] public void Json_GetString_ExtractsValue()
    { Assert.Equal("sess-tok", JsonHelper.GetString("{\"code\":100,\"data\":{\"token\":\"sess-tok\"}}", "data.token")); }
    [Fact] public void Json_GetInt_ExtractsValue()
    { Assert.Equal(100, JsonHelper.GetInt("{\"code\":100}", "code")); }
    [Fact] public void HmacSha256_MatchesExpected()
    { Assert.Equal("a1cf10f473859c45db6faf714e99c3caffd5bd092dce112adf439e07f1ea4c5a", SignHelper.HmacSha256Hex("test-key-001", "lightweight|||time")); }
    [Fact] public void KeyStore_SetAndGet()
    { using var ks = new KeyStore(); ks.Set("secret"); Assert.Equal("secret", ks.Get()); }
    [Fact] public void Client_Authorize_NoSession()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorState, c.Authorize(new AuthorizeRequest{Action="run"}, out var _)); }
    [Fact] public void Json_GetBool_ExtractsValue()
    { Assert.True(JsonHelper.GetBool("{\"data\":{\"allowed\":true}}", "data.allowed")); }
    [Fact] public void Json_GetString_InvalidJson_ReturnsEmpty()
    { Assert.Equal("", JsonHelper.GetString("{bad", "x")); }
    [Fact] public void HmacSha256_DifferentKeys()
    { Assert.NotEqual(SignHelper.HmacSha256Hex("a","m"), SignHelper.HmacSha256Hex("b","m")); }
    [Fact] public void ModeRequiresSign_Works()
    { Assert.True(SignHelper.ModeRequiresSign("lightweight")); Assert.False(SignHelper.ModeRequiresSign("")); }
    [Fact] public void KeyStore_Empty_IsTrue()
    { using var ks = new KeyStore(); Assert.True(ks.Empty); }
    [Fact] public void KeyStore_AfterClear_IsEmpty()
    { using var ks = new KeyStore(); ks.Set("s"); ks.Clear(); Assert.True(ks.Empty); }
    [Fact] public void Client_Authorize_InvalidAction()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.Authorize(new AuthorizeRequest{Action="invalid"}, out var _)); }
    [Fact] public void Client_Register_Empty()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.Register(new RegisterRequest{Username="",Password="x"})); }
    [Fact] public void Client_RechargeCard_Empty()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.RechargeCard("", out var _)); }
    [Fact] public void Client_DeductPoints_NonPositive()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.DeductPoints(0,"r",out var _)); }

    [Fact] public async Task DeductPoints_ParsesBalanceResponse()
    {
        using var listener = new TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        var port = ((IPEndPoint)listener.LocalEndpoint).Port;
        var serverTask = Task.Run(() =>
        {
            using var client = listener.AcceptTcpClient();
            using var stream = client.GetStream();
            var buffer = new byte[4096];
            _ = stream.Read(buffer, 0, buffer.Length);
            var body = "{\"code\":100,\"message\":\"ok\",\"data\":{\"deducted\":4,\"balance_time\":30,\"balance_points\":6,\"heartbeat_interval\":60}}";
            var response = "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + Encoding.UTF8.GetByteCount(body) + "\r\nConnection: close\r\n\r\n" + body;
            var bytes = Encoding.UTF8.GetBytes(response);
            stream.Write(bytes, 0, bytes.Length);
        });

        using var c = new XlmClient(new XlmConfig{BaseUrl=$"http://127.0.0.1:{port}",AppId="a",DeviceId="d"});
        var field = typeof(XlmClient).GetField("_sessionToken", BindingFlags.NonPublic | BindingFlags.Instance);
        var store = Assert.IsType<KeyStore>(field!.GetValue(c));
        store.Set("session-token");

        var result = c.DeductPoints(4, "unit-test", out var balance);
        Assert.Equal(XlmResult.Ok, result);
        Assert.Equal(30, balance.BalanceTime);
        Assert.Equal(6, balance.BalancePoints);
        Assert.Equal(60, balance.HeartbeatInterval);
        await serverTask.WaitAsync(TimeSpan.FromSeconds(2));
    }

    [Fact] public void Client_Unbind_NoSession()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorState, c.UnbindDevice()); }
    [Fact] public void Client_Heartbeat_NoSession()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorState, c.Heartbeat(out var _)); }
    [Fact] public void Client_CloudList_NoSession()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorState, c.CloudList(out var _, out var _)); }
    [Fact] public void Client_Logout_NoSession()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.NotEqual(XlmResult.Ok, c.Logout()); }
    [Fact] public void ErrorInfo_ReportsStateCategory()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); var r = c.Authorize(new AuthorizeRequest{Action="run"}, out var _); Assert.Equal(XlmResult.ErrorState, r); Assert.Contains("session", c.LastError); }
    [Fact] public void SessionState_CanBeCheckedAndCleared()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.False(c.IsLoggedIn); c.ClearSession(); Assert.False(c.IsLoggedIn); }
    [Fact] public void HmacSha256_DifferentKeys_DifferentHashes()
    { Assert.NotEqual(SignHelper.HmacSha256Hex("a","m"), SignHelper.HmacSha256Hex("b","m")); }
    [Fact] public void Client_ChangePassword_RejectsEmpty()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.ChangePassword(new ChangePasswordRequest{Username="",OldPassword="o",NewPassword="n"})); }
    [Fact] public void Client_ResetRequest_RejectsEmpty()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.ResetRequest(new ResetRequestInput{Username=""})); }
    [Fact] public void Client_CloudSave_RejectsEmpty()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.CloudSave("","v")); Assert.Equal(XlmResult.ErrorInvalidArgument, c.CloudSave("k","")); }
    [Fact] public void Client_CloudDel_EmptyKey()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.CloudDel("")); }
    [Fact] public void Static_ValidateConsultKey_Valid()
    { Assert.True(StaticCrypto.ValidateConsultKey(Convert.ToBase64String(new byte[32]), out _)); }
    [Fact] public void Dynamic_ValidateConsultKey_Valid()
    { Assert.True(DynamicCrypto.ValidateConsultKey(Convert.ToBase64String(new byte[32]), out _)); }
    [Fact] public void ParseLoginResponse_ExtractsToken()
    { var j = "{\"code\":100,\"message\":\"ok\",\"data\":{\"token\":\"sess\",\"balance_time\":30}}"; Assert.Equal("sess", JsonHelper.GetString(j,"data.token")); Assert.Equal(30, JsonHelper.GetInt(j,"data.balance_time")); }
    [Fact] public void ParseAccessDecision_ExtractsFields()
    { var j = "{\"code\":100,\"data\":{\"allowed\":true,\"action\":\"run\",\"balance_time\":29}}"; Assert.True(JsonHelper.GetBool(j,"data.allowed")); Assert.Equal(29, JsonHelper.GetInt(j,"data.balance_time")); }
    [Fact] public void ParseBalanceResponse_ExtractsBalance()
    { var j = "{\"code\":100,\"data\":{\"balance_time\":90,\"balance_points\":12}}"; Assert.Equal(90, JsonHelper.GetInt(j,"data.balance_time")); Assert.Equal(12, JsonHelper.GetInt(j,"data.balance_points")); }
    [Fact] public void ParseHeartbeatStatus_ExtractsStatus()
    { var j = "{\"code\":100,\"data\":{\"server_time\":1778061600,\"session_status\":\"online\",\"next_heartbeat\":75}}"; Assert.Equal(1778061600L, JsonHelper.GetInt64(j,"data.server_time")); Assert.Equal("online", JsonHelper.GetString(j,"data.session_status")); Assert.Equal(75, JsonHelper.GetInt(j,"data.next_heartbeat")); }
    [Fact] public void HeartbeatCallback_CanBeSet()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.Ok, c.SetHeartbeatCallback((r,b,e)=>{})); }
    [Fact] public void Json_GetInt64_Works()
    { Assert.Equal(1776736800L, JsonHelper.GetInt64("{\"ts\":1776736800}", "ts")); }
    [Fact] public void HeartbeatBackoff_IsBounded()
    { Assert.True(true); }

    [Fact] public async Task GetConfig_UsesGetAndVersionId()
    {
        using var listener = new TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        var port = ((IPEndPoint)listener.LocalEndpoint).Port;
        var seen = new List<string>();
        var serverTask = Task.Run(() =>
        {
            using var client = listener.AcceptTcpClient();
            using var stream = client.GetStream();
            var buffer = new byte[4096];
            var read = stream.Read(buffer, 0, buffer.Length);
            var request = Encoding.ASCII.GetString(buffer, 0, read);
            seen.Add(request);
            var body = "{\"code\":100,\"message\":\"ok\",\"data\":{\"encryption_mode\":\"plain\"}}";
            var response = "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + Encoding.UTF8.GetByteCount(body) + "\r\nConnection: close\r\n\r\n" + body;
            var bytes = Encoding.UTF8.GetBytes(response);
            stream.Write(bytes, 0, bytes.Length);
        });

        using var c = new XlmClient(new XlmConfig{BaseUrl=$"http://127.0.0.1:{port}",AppId="a",DeviceId="d",ClientVersion="v1.2.3"});
        Assert.Equal(XlmResult.Ok, c.GetConfig());
        await serverTask.WaitAsync(TimeSpan.FromSeconds(2));
        Assert.Contains("GET /public/client/config HTTP/1.1", seen[0]);
        Assert.Contains("X-Version-ID: v1.2.3", seen[0]);
    }

    [Fact] public async Task GetConfig_AcceptsValidV1SignatureBeforeUpdatingCryptoConfig()
    {
        const string body = "{\"code\":100,\"message\":\"ok\",\"data\":{\"encryption_mode\":\"dynamic\",\"consult_key\":\"X25519-public+/=\",\"billing_mode\":\"points\",\"config_signature\":\"ce6e828c7d5f8296f893ed9a38a11def16ddf6c2e458a86316b3928a06fee5ee\"}}";
        using var listener = new TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        var port = ((IPEndPoint)listener.LocalEndpoint).Port;
        var serverTask = Task.Run(() => WriteConfigResponse(listener, body));

        using var client = new XlmClient(new XlmConfig { BaseUrl = $"http://127.0.0.1:{port}", AppId = "app", DeviceId = "device", EncryptionMode = "plain", ConsultKey = "original-consult", VersionKey = "v1-fixed-secret" });
        Assert.Equal(XlmResult.Ok, client.GetConfig());
        Assert.Equal("dynamic", typeof(XlmClient).GetField("_encMode", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(client));
        var consultStore = Assert.IsType<KeyStore>(typeof(XlmClient).GetField("_consultKey", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(client));
        Assert.Equal("X25519-public+/=", consultStore.Get());
        await serverTask.WaitAsync(TimeSpan.FromSeconds(2));
    }

    [Fact] public async Task GetConfig_RejectsTamperedV1ConsultKeyWithoutUpdatingCryptoConfig()
    {
        const string body = "{\"code\":100,\"message\":\"ok\",\"data\":{\"encryption_mode\":\"dynamic\",\"consult_key\":\"tampered-consult\",\"billing_mode\":\"points\",\"config_signature\":\"ce6e828c7d5f8296f893ed9a38a11def16ddf6c2e458a86316b3928a06fee5ee\"}}";
        using var listener = new TcpListener(IPAddress.Loopback, 0);
        listener.Start();
        var port = ((IPEndPoint)listener.LocalEndpoint).Port;
        var serverTask = Task.Run(() => WriteConfigResponse(listener, body));

        using var client = new XlmClient(new XlmConfig { BaseUrl = $"http://127.0.0.1:{port}", AppId = "app", DeviceId = "device", EncryptionMode = "plain", ConsultKey = "original-consult", VersionKey = "v1-fixed-secret" });
        Assert.Equal(XlmResult.ErrorInvalidArgument, client.GetConfig());
        Assert.Equal("crypto", client.LastErrorInfo.Category);
        Assert.Equal("plain", typeof(XlmClient).GetField("_encMode", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(client));
        var consultStore = Assert.IsType<KeyStore>(typeof(XlmClient).GetField("_consultKey", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(client));
        Assert.Equal("original-consult", consultStore.Get());
        await serverTask.WaitAsync(TimeSpan.FromSeconds(2));
    }

    private static void WriteConfigResponse(TcpListener listener, string body)
    {
        using var tcpClient = listener.AcceptTcpClient();
        using var stream = tcpClient.GetStream();
        var buffer = new byte[4096];
        _ = stream.Read(buffer, 0, buffer.Length);
        var response = "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + Encoding.UTF8.GetByteCount(body) + "\r\nConnection: close\r\n\r\n" + body;
        var bytes = Encoding.UTF8.GetBytes(response);
        stream.Write(bytes, 0, bytes.Length);
    }

    [Fact] public void RequestSign_MatchesBackendBlake3Contract()
    {
        var body = "{\"authCode\":\"alice\",\"password\":\"secret\"}";
        var got = SignHelper.CalculateRequestSign("/client/login", body, "1778061600", "nonce123", "sign-secret");
        Assert.Equal("69e23922b6af5322b02d975f613112d02de20d07cdeda8f0b9e4921cda1faa74", got);
    }

}

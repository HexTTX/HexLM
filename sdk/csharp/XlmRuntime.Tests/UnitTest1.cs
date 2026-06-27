using XlmRuntime.Internal;
using XlmRuntime.Models;

namespace XlmRuntime.Tests;

public class XlmClientTests
{
    [Fact] public void Json_GetString_ExtractsValue()
    { Assert.Equal("sess-tok", JsonHelper.GetString("""{"code":100,"data":{"token":"sess-tok"}}""", "data.token")); }
    [Fact] public void Json_GetInt_ExtractsValue()
    { Assert.Equal(100, JsonHelper.GetInt("""{"code":100}""", "code")); }
    [Fact] public void Json_GetBool_ExtractsValue()
    { Assert.True(JsonHelper.GetBool("""{"data":{"allowed":true}}""", "data.allowed")); }
    [Fact] public void Json_GetString_InvalidJson_ReturnsEmpty()
    { Assert.Equal("", JsonHelper.GetString("{bad", "x")); }
    [Fact] public void HmacSha256_MatchesExpected()
    { var h = SignHelper.HmacSha256Hex("test-key-001", "lightweight|||time"); Assert.Equal("a1cf10f473859c45db6faf714e99c3caffd5bd092dce112adf439e07f1ea4c5a", h); }
    [Fact] public void HmacSha256_DifferentKeys_DifferentHashes()
    { Assert.NotEqual(SignHelper.HmacSha256Hex("a","m"), SignHelper.HmacSha256Hex("b","m")); }
    [Fact] public void ModeRequiresSign_Works()
    { Assert.True(SignHelper.ModeRequiresSign("lightweight")); Assert.False(SignHelper.ModeRequiresSign("")); }
    [Fact] public void KeyStore_SetAndGet_ReturnsValue()
    { using var ks = new KeyStore(); ks.Set("secret"); Assert.Equal("secret", ks.Get()); }
    [Fact] public void KeyStore_Empty_IsTrue()
    { using var ks = new KeyStore(); Assert.True(ks.Empty); }
    [Fact] public void KeyStore_AfterClear_IsEmpty()
    { using var ks = new KeyStore(); ks.Set("s"); ks.Clear(); Assert.True(ks.Empty); }
    [Fact] public void Static_ValidateConsultKey_Valid()
    { Assert.True(StaticCrypto.ValidateConsultKey(Convert.ToBase64String(new byte[32]), out _)); }
    [Fact] public void Dynamic_ValidateConsultKey_Valid()
    { Assert.True(DynamicCrypto.ValidateConsultKey(Convert.ToBase64String(new byte[32]), out _)); }
    [Fact] public void Client_Authorize_InvalidAction()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="http://x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.Authorize(new AuthorizeRequest{Action="invalid"}, out var _)); }
    [Fact] public void Client_Authorize_NoSession()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="http://x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorState, c.Authorize(new AuthorizeRequest{Action="run"}, out var _)); }
    [Fact] public void Client_Register_Empty()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="http://x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.Register(new RegisterRequest{Username="",Password="x"})); }
    [Fact] public void Client_RechargeCard_Empty()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="http://x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.RechargeCard("", out var _)); }
    [Fact] public void Client_DeductPoints_NonPositive()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="http://x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.DeductPoints(0,"r", out var _)); }
    [Fact] public void Client_CloudDel_EmptyKey()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="http://x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorInvalidArgument, c.CloudDel("")); }
    [Fact] public void Client_Unbind_NoSession()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="http://x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorState, c.UnbindDevice()); }
    [Fact] public void Client_Heartbeat_NoSession()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="http://x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorState, c.Heartbeat(out var _)); }
    [Fact] public void Client_CloudList_NoSession()
    { using var c = new XlmClient(new XlmConfig{BaseUrl="http://x",AppId="a",DeviceId="d"}); Assert.Equal(XlmResult.ErrorState, c.CloudList(out var _, out var _)); }
}

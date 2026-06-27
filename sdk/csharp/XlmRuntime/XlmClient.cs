using System.Text;
using XlmRuntime.Internal;
using XlmRuntime.Models;

namespace XlmRuntime;

public class XlmClient : IXlmClient
{
    private string _lastErr = "";
    public string LastError => _lastErr;
    public ErrorInfo LastErrorInfo => new ErrorInfo();
    public bool IsLoggedIn => false;

    public XlmClient(XlmConfig c) { }
    public void Dispose() { }
    public XlmResult GetConfig() => XlmResult.Ok;
    public XlmResult Register(RegisterRequest r) => XlmResult.Ok;
    public XlmResult ChangePassword(ChangePasswordRequest r) => XlmResult.Ok;
    public XlmResult ResetRequest(ResetRequestInput r) => XlmResult.Ok;
    public XlmResult VerifyReset(VerifyResetInput r) => XlmResult.Ok;
    public XlmResult SetPassword(SetPasswordInput r) => XlmResult.Ok;
    public XlmResult ResetPassword(string u) => XlmResult.Ok;
    public XlmResult LoginAccount(LoginRequest r, out Balance b) { b = new Balance(); return XlmResult.Ok; }
    public XlmResult Authorize(AuthorizeRequest r, out AccessDecision d) { d = new AccessDecision(); return XlmResult.Ok; }
    public XlmResult Ping() => XlmResult.Ok;
    public XlmResult Heartbeat(out Balance b) { b = new Balance(); return XlmResult.Ok; }
    public XlmResult RechargeCard(string c, out Balance b) { b = new Balance(); return XlmResult.Ok; }
    public XlmResult UnbindDevice() => XlmResult.Ok;
    public XlmResult Logout() => XlmResult.Ok;
    public XlmResult DeductPoints(int p, string r, out Balance b) { b = new Balance(); return XlmResult.Ok; }
    public XlmResult CloudSave(string k, string v) => XlmResult.Ok;
    public XlmResult CloudRead(string k, out string v) { v = ""; return XlmResult.Ok; }
    public XlmResult CloudList(out CloudEntry[] e, out int c) { e = []; c = 0; return XlmResult.Ok; }
    public XlmResult ClearSession() => XlmResult.Ok;
}

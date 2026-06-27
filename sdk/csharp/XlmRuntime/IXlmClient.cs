using XlmRuntime.Models;

namespace XlmRuntime;

public interface IXlmClient : IDisposable
{
    // 1. 获取配置
    XlmResult GetConfig();

    // 2-4. 账户管理
    XlmResult Register(RegisterRequest request);
    XlmResult ChangePassword(ChangePasswordRequest request);
    XlmResult ResetRequest(ResetRequestInput input);
    XlmResult VerifyReset(VerifyResetInput input);
    XlmResult SetPassword(SetPasswordInput input);
    XlmResult ResetPassword(string username);

    // 5. 登录
    XlmResult LoginAccount(LoginRequest request, out Balance balance);

    // 6. 授权
    XlmResult Authorize(AuthorizeRequest request, out AccessDecision decision);

    // 7. Ping
    XlmResult Ping();

    // 8. 心跳
    XlmResult Heartbeat(out Balance balance);

    // 9. 充值
    XlmResult RechargeCard(string cardCode, out Balance balance);

    // 10. 解绑
    XlmResult UnbindDevice();

    // 11. 登出
    XlmResult Logout();

    // 12. 扣点
    XlmResult DeductPoints(int points, string reason, out Balance balance);

    // 13-15. 云端
    XlmResult CloudSave(string key, string value);
    XlmResult CloudRead(string key, out string value);
    XlmResult CloudList(out CloudEntry[] entries, out int count);
    XlmResult CloudDel(string key);

    XlmResult SetHeartbeatCallback(Action<XlmResult, Balance?, ErrorInfo?> callback);
    XlmResult StartHeartbeat(int intervalSeconds);
    void StopHeartbeat();
    bool IsHeartbeatRunning { get; }


    // 辅助
    XlmResult ClearSession();
    string LastError { get; }
    ErrorInfo LastErrorInfo { get; }
    bool IsLoggedIn { get; }
}

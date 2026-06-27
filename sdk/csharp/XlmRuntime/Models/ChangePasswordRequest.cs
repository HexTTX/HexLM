namespace XlmRuntime.Models;

public class ChangePasswordRequest
{
    public string Username { get; set; } = "";
    public string OldPassword { get; set; } = "";
    public string NewPassword { get; set; } = "";
    public string EmailOrPhone { get; set; } = "";
    public string VerificationCode { get; set; } = "";
    public string DeviceId { get; set; } = "";
    public string DeviceInfo { get; set; } = "";
    public string ClientVersion { get; set; } = "";
}

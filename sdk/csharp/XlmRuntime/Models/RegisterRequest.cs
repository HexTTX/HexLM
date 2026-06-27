namespace XlmRuntime.Models;

public class RegisterRequest
{
    public string Username { get; set; } = "";
    public string Password { get; set; } = "";
    public string Email { get; set; } = "";
    public string Phone { get; set; } = "";
    public string VerificationCode { get; set; } = "";
    public string DeviceId { get; set; } = "";
    public string DeviceInfo { get; set; } = "";
    public string ClientVersion { get; set; } = "";
}

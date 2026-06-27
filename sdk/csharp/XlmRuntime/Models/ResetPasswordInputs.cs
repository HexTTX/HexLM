namespace XlmRuntime.Models;

public class ResetRequestInput
{
    public string Username { get; set; } = "";
}

public class VerifyResetInput
{
    public string Username { get; set; } = "";
    public string Method { get; set; } = "";
    public string Code { get; set; } = "";
    public string Answer1 { get; set; } = "";
    public string Answer2 { get; set; } = "";
    public string DeviceId { get; set; } = "";
    public string CardCode { get; set; } = "";
}

public class SetPasswordInput
{
    public string Username { get; set; } = "";
    public string ResetToken { get; set; } = "";
    public string NewPassword { get; set; } = "";
}

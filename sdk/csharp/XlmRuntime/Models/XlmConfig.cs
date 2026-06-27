namespace XlmRuntime.Models;

public class XlmConfig
{
    public string BaseUrl { get; set; } = "";
    public string AppId { get; set; } = "";
    public string DeviceId { get; set; } = "";
    public string DeviceInfo { get; set; } = "";
    public int TimeoutMs { get; set; } = 10000;

    // 可选，GetConfig 会自动填充
    public string EncryptionMode { get; set; } = "";
    public string ClientVersion { get; set; } = "";
    public string SignKey { get; set; } = "";
    public string VersionKey { get; set; } = "";
    public string ConsultKey { get; set; } = "";
}

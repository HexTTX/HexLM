namespace XlmRuntime.Models;

public class HeartbeatStatus
{
    public long ServerTime { get; set; }
    public string SessionStatus { get; set; } = "";
    public int NextHeartbeat { get; set; }
}

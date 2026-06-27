namespace XlmRuntime.Models;

public class AccessDecision
{
    public bool Allowed { get; set; }
    public string Reason { get; set; } = "";
    public string Message { get; set; } = "";
    public string Action { get; set; } = "";
    public string BillingMode { get; set; } = "";
    public int BalanceTime { get; set; }
    public int BalancePoints { get; set; }
    public string SessionStatus { get; set; } = "";
    public string FeatureCode { get; set; } = "";
    public int Quantity { get; set; } = 1;
    public long ServerTime { get; set; }
}

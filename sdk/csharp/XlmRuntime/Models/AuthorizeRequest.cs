namespace XlmRuntime.Models;

public class AuthorizeRequest
{
    public string Action { get; set; } = "";
    public string FeatureCode { get; set; } = "";
    public int Quantity { get; set; } = 1;
    public string Reason { get; set; } = "";
}

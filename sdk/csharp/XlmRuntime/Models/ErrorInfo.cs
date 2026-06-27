namespace XlmRuntime.Models;

public class ErrorInfo
{
    public XlmResult Result { get; set; }
    public int HttpStatus { get; set; }
    public int ApiCode { get; set; }
    public string Category { get; set; } = "";
    public string Message { get; set; } = "";
}

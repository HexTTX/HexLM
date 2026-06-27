namespace XlmRuntime.Models;

public enum XlmResult
{
    Ok = 0,
    ErrorInvalidArgument = 1,
    ErrorHttp = 2,
    ErrorJson = 3,
    ErrorApi = 4,
    ErrorState = 5,
    ErrorInternal = 100
}

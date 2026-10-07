using HexLM.Json;

namespace HexLM;

/// <summary>
/// Why a call failed, as the C interface reports it.
/// </summary>
/// <remarks>
/// A server refusal has <see cref="Code"/> "refused" (or "human_check" for status 66) and a
/// <see cref="Status"/>; the SDK's own failures have the names of hexlm.h ("network",
/// "sign_in_required", ...). This side adds "cancelled" when the caller's token fired first.
/// </remarks>
public sealed class HexlmError
{
    /// <summary>
    /// What the C interface returned: the server's status (1-255) for a refusal, a negative SDK
    /// error otherwise.
    /// </summary>
    public int ReturnCode { get; internal set; }

    public string Code { get; internal set; } = string.Empty;

    /// <summary>The server's status, when known; also set on "sign_in_required" caused by 23.</summary>
    public Status? Status { get; internal set; }

    /// <summary>The status range: auth_session, biz_logic, rate_risk and the like.</summary>
    public string? Category { get; internal set; }

    /// <summary>What the server sent with a refusal; unauthenticated, so advisory only.</summary>
    public RejectPayload? Reject { get; internal set; }

    public string? Detail { get; internal set; }

    /// <summary>For "transfer_refused": the transfer endpoint's HTTP status.</summary>
    public int HttpStatus { get; internal set; }

    /// <summary>For "transfer_refused": how long to wait before trying again, when the server said.</summary>
    public long RetryAfterMs { get; internal set; }

    public override string ToString() =>
        Status.HasValue ? $"{Code} ({(int)Status.Value} {Status.Value}){Suffix}" : $"{Code}{Suffix}";

    private string Suffix => string.IsNullOrEmpty(Detail) ? string.Empty : ": " + Detail;

    internal static HexlmError Cancelled() => new() { ReturnCode = -8, Code = "cancelled", Detail = "the caller cancelled" };

    internal static HexlmError Invalid(string detail) => new() { ReturnCode = -1, Code = "invalid_argument", Detail = detail };

    internal static HexlmError BadResponse(string detail) => new() { ReturnCode = -7, Code = "bad_response", Detail = detail };

    internal static HexlmError FromJson(int returnCode, string? text)
    {
        var error = new HexlmError { ReturnCode = returnCode, Code = "system" };
        if (text == null || !JsonValue.TryParse(text, out var v))
        {
            error.Detail = "the SDK returned no error object";
            return error;
        }

        error.Code = v.Get("code")?.AsString() ?? "system";
        if (v.Get("status") is { } status && status.TryInt64(out var s))
        {
            error.Status = (Status)(int)s;
        }

        error.Category = v.Get("category")?.AsString();
        if (v.Get("reject") is { } reject && RejectPayload.TryFromJson(reject, out var payload))
        {
            error.Reject = payload;
        }

        error.Detail = v.Get("detail")?.AsString();
        if (v.Get("http_status") is { } http && http.TryInt64(out var h))
        {
            error.HttpStatus = (int)h;
        }

        if (v.Get("retry_after_ms") is { } retry && retry.TryInt64(out var r))
        {
            error.RetryAfterMs = r;
        }

        return error;
    }
}

/// <summary>The outcome of a call that returns nothing on success. Calls never throw.</summary>
public class HexlmResult
{
    internal HexlmResult(HexlmError? error)
    {
        Error = error;
    }

    public bool Ok => Error == null;

    /// <summary>Why the call failed; null on success.</summary>
    public HexlmError? Error { get; }

    public override string ToString() => Ok ? "ok" : Error!.ToString();

    internal static HexlmResult Success() => new(null);

    internal static HexlmResult Failure(HexlmError error) => new(error);
}

/// <summary>The outcome of a call with a value. <see cref="Value"/> is default unless <see cref="HexlmResult.Ok"/>.</summary>
public sealed class HexlmResult<T> : HexlmResult
{
    private HexlmResult(T value, HexlmError? error)
        : base(error)
    {
        Value = value;
    }

    public T Value { get; }

    internal static HexlmResult<T> Success(T value) => new(value, null);

    internal static new HexlmResult<T> Failure(HexlmError error) => new(default!, error);
}

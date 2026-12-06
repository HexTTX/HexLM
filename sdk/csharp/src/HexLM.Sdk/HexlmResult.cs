using HexLM.Json;

namespace HexLM;

/// <summary>
/// Negative return codes reported by the native SDK in <see cref="HexlmError.ReturnCode"/>.
/// Positive return codes are server <see cref="Status"/> values (1-255).
/// </summary>
public enum HexlmErrorCode
{
    Ok = 0,
    InvalidArgument = -1,
    SignInRequired = -2,
    NotSignedIn = -3,
    Closed = -4,
    Network = -5,
    NotFrame = -6,
    BadResponse = -7,
    Cancelled = -8,
    System = -9,
    TransferRefused = -10,
    ReleaseRejected = -11,
    EventInvalid = -12,
    CertPinMismatch = -17,
}

/// <summary>
/// Why a call failed, as the C interface reports it.
/// </summary>
/// <remarks>
/// A server refusal has <see cref="Code"/> "refused" (or "human_check" for status 66) and a
/// <see cref="Status"/>; the SDK's own failures have the names of hexlm.h ("network",
/// "sign_in_required", "cert_pin_mismatch", ...). This side adds "cancelled" when the caller's
/// token fired first.
/// </remarks>
public sealed class HexlmError
{
    /// <summary>
    /// What the C interface returned: the server's status (1-255) for a refusal, a negative SDK
    /// error otherwise.
    /// </summary>
    public int ReturnCode { get; internal set; }

    /// <summary>The SDK error code when <see cref="ReturnCode"/> is non-positive; null for server refusals.</summary>
    public HexlmErrorCode? ErrorCode => ReturnCode <= 0 ? (HexlmErrorCode)ReturnCode : null;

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

    internal static HexlmError Cancelled() => new() { ReturnCode = (int)HexlmErrorCode.Cancelled, Code = "cancelled", Detail = "the caller cancelled" };

    internal static HexlmError Invalid(string detail) => new() { ReturnCode = (int)HexlmErrorCode.InvalidArgument, Code = "invalid_argument", Detail = detail };

    internal static HexlmError BadResponse(string detail) => new() { ReturnCode = (int)HexlmErrorCode.BadResponse, Code = "bad_response", Detail = detail };

    internal static HexlmError FromJson(int returnCode, string? text)
    {
        var fallbackCode = DefaultCodeName(returnCode);
        var error = new HexlmError { ReturnCode = returnCode, Code = fallbackCode };
        if (text == null || !JsonValue.TryParse(text, out var v))
        {
            error.Detail = "the SDK returned no error object";
            return error;
        }

        error.Code = v.Get("code")?.AsString() ?? fallbackCode;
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

    private static string DefaultCodeName(int returnCode) => (HexlmErrorCode)returnCode switch
    {
        HexlmErrorCode.Ok => "ok",
        HexlmErrorCode.InvalidArgument => "invalid_argument",
        HexlmErrorCode.SignInRequired => "sign_in_required",
        HexlmErrorCode.NotSignedIn => "not_signed_in",
        HexlmErrorCode.Closed => "closed",
        HexlmErrorCode.Network => "network",
        HexlmErrorCode.NotFrame => "not_frame",
        HexlmErrorCode.BadResponse => "bad_response",
        HexlmErrorCode.Cancelled => "cancelled",
        HexlmErrorCode.TransferRefused => "transfer_refused",
        HexlmErrorCode.ReleaseRejected => "release_rejected",
        HexlmErrorCode.EventInvalid => "event_invalid",
        HexlmErrorCode.CertPinMismatch => "cert_pin_mismatch",
        _ => "system",
    };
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

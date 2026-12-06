using System.Collections.Generic;

namespace HexLM;

/// <summary>What any sign-in may add to its identity.</summary>
public sealed class SignInOptions
{
    /// <summary>
    /// Consent to take the oldest device's slot when the device quota is full; ask the user first,
    /// after a sign-in failed with 30.
    /// </summary>
    public bool RebindConfirm { get; set; }

    /// <summary>A rebind card, which also confirms the switch.</summary>
    public string? RebindCode { get; set; }

    /// <summary>Names the device for the console; null uses the system's name and AppVersion.</summary>
    public string? DeviceLabel { get; set; }

    /// <summary>Whose invitation a new identity came through; read only when the sign-in creates one.</summary>
    public string? InviteCode { get; set; }
}

/// <summary>The answer to the picture check: its ID and what the user read in the picture.</summary>
public sealed class HumanAnswer
{
    public HumanAnswer(string id, string text)
    {
        Id = id;
        Text = text;
    }

    public string Id { get; }

    public string Text { get; }
}

/// <summary>A code is on its way.</summary>
public sealed class CodeSent
{
    /// <summary>The earliest time another code may be asked for, Unix milliseconds.</summary>
    public long RetryAfterMs { get; internal set; }

    public string AgreementUrl { get; internal set; } = string.Empty;
}

/// <summary>What the host shows while a third-party sign-in waits for the user.</summary>
public sealed class OAuthPrompt
{
    public string ProviderId { get; internal set; } = string.Empty;

    /// <summary>The provider's authorization page.</summary>
    public string Url { get; internal set; } = string.Empty;

    /// <summary>Enterprise single sign-on opens in the system browser; the personal providers show a QR code in an embedded page.</summary>
    public bool Browser { get; internal set; }

    public string AgreementUrl { get; internal set; } = string.Empty;
}

/// <summary>A message the server held for the identity, for the host to show.</summary>
public sealed class HexlmMessage
{
    public string Id { get; internal set; } = string.Empty;

    /// <summary>How to show it; 0 is plain text and unknown values fall back to it.</summary>
    public uint StyleId { get; internal set; }

    public string Content { get; internal set; } = string.Empty;

    public MsgPriority Priority { get; internal set; }

    /// <summary>The enforcement record an enforcement notice is about, for an appeal.</summary>
    public string RecordId { get; internal set; } = string.Empty;
}

/// <summary>Why the session is gone.</summary>
public sealed class SessionEnd
{
    /// <summary>20 revoked version, 21 gate closed, 29 kicked, 62 frozen, 67 dropped by risk control, 23 when the chain cannot be rebuilt.</summary>
    public Status Status { get; internal set; }

    /// <summary>What came with it; on 20 it names the build to move to.</summary>
    public RejectPayload? Reject { get; internal set; }

    /// <summary>Only a new sign-in brings the session back.</summary>
    public bool SignInRequired { get; internal set; }
}

/// <summary>Whether the identity may keep working while the server cannot be reached.</summary>
public sealed class Grace
{
    /// <summary>Inside the offline window the server granted.</summary>
    public bool Allowed { get; internal set; }

    /// <summary>When the window closes on the local clock, Unix milliseconds; 0 without one.</summary>
    public long UntilMs { get; internal set; }

    /// <summary>The clock went back or stood still; the window counts as used up.</summary>
    public bool RolledBack { get; internal set; }
}

/// <summary>One thing the host reports through telemetry.</summary>
public sealed class TrackedEvent
{
    public TrackedEvent(string type)
    {
        Type = type;
    }

    public string Type { get; }

    public string? FeatCode { get; set; }

    /// <summary>When it happened, Unix milliseconds; 0 means now.</summary>
    public long AtMs { get; set; }

    public IDictionary<string, string> Extra { get; } = new Dictionary<string, string>();
}

/// <summary>The signed manifest of an upgrade package.</summary>
public sealed class ReleaseManifest
{
    public string Format { get; internal set; } = string.Empty;

    public string SoftwareId { get; internal set; } = string.Empty;

    public string VersionId { get; internal set; } = string.Empty;

    public string VersionNumber { get; internal set; } = string.Empty;

    public long VersionCode { get; internal set; }

    public string Platform { get; internal set; } = string.Empty;

    public string DownloadUrl { get; internal set; } = string.Empty;

    public long SizeBytes { get; internal set; }

    /// <summary>Lowercase hex SHA-256 of the package.</summary>
    public string Sha256 { get; internal set; } = string.Empty;

    /// <summary>The lowest version code the package installs over; 0 means any.</summary>
    public long MinVersionCode { get; internal set; }
}

/// <summary>An upgrade whose signed manifest passed every check.</summary>
public sealed class VerifiedRelease
{
    public ReleaseManifest Manifest { get; internal set; } = new();

    /// <summary>Only trustworthy when the offer came with a session or a bootstrap.</summary>
    public string Title { get; internal set; } = string.Empty;

    public string Notes { get; internal set; } = string.Empty;
}

/// <summary>The hardware key the client signs with.</summary>
public sealed class DogInfo
{
    public string KeyVer { get; internal set; } = string.Empty;

    /// <summary>The public key as the dog encodes it, in hex; what the owner registers.</summary>
    public string PublicKey { get; internal set; } = string.Empty;
}

/// <summary>
/// A verified server-signed entitlement lease returned by <see cref="HexlmClient.AttestAsync"/>
/// or cached in <see cref="HexlmClient.LatestLease"/>.
/// </summary>
public sealed class Attestation
{
    /// <summary>Raw serialized protobuf bytes of the <see cref="EntitlementLease"/>.</summary>
    public byte[] Lease { get; internal set; } = System.Array.Empty<byte>();

    /// <summary>Ed25519 signature over the domain-separated <see cref="Lease"/> bytes.</summary>
    public byte[] LeaseSig { get; internal set; } = System.Array.Empty<byte>();

    /// <summary>The verified lease claims decoded from <see cref="Lease"/>.</summary>
    public EntitlementLease Claims { get; internal set; } = new();
}

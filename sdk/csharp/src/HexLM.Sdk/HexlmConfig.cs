using System;
using System.Collections.Generic;

namespace HexLM;

/// <summary>
/// What a host fills in when it builds its client. The IDs and keys come from the version row in
/// the console and are fixed for a build.
/// </summary>
public sealed class HexlmConfig
{
    /// <summary>Where the server listens, such as https://lm.example.com; /term is appended.</summary>
    public string ServerUrl { get; set; } = string.Empty;

    /// <summary>The software line as the console shows it; hyphens are dropped before sending.</summary>
    public string SoftwareId { get; set; } = string.Empty;

    public string VersionId { get; set; } = string.Empty;

    /// <summary>The version's public key string, hlmv1: followed by base64.</summary>
    public string VersionKey { get; set; } = string.Empty;

    /// <summary>This build's version as people read it; the default device name is the system and this.</summary>
    public string? AppVersion { get; set; }

    /// <summary>
    /// This build's platform as the server names it (all, windows, macos, linux, android or ios)
    /// and its version code; an upgrade must name the same platform (or "all") and a larger code.
    /// </summary>
    public string? Platform { get; set; }

    public long VersionCode { get; set; }

    /// <summary>
    /// The line's code signing public key, standard base64 of 32 bytes, which every upgrade
    /// manifest must be signed with. Null turns upgrade checks off.
    /// </summary>
    public string? CodeSignKey { get; set; }

    /// <summary>The ProviderID of each enterprise single sign-on mapped to its authorization endpoint.</summary>
    public IDictionary<string, string> Sso { get; } = new Dictionary<string, string>();

    /// <summary>Strict certificate pinning: abort TLS before sending protocol bytes on mismatch.</summary>
    public const string PinModeStrict = "strict";

    /// <summary>Report-only certificate pinning: send the observed leaf pin on the next sign-in.</summary>
    public const string PinModeReport = "report";

    /// <summary>
    /// The expected server certificates, each the SHA-256 hash of a certificate's
    /// SubjectPublicKeyInfo in standard base64, with or without "sha256/". An https connection
    /// passes when any certificate of the server's chain matches any pin, so pin the edge
    /// certificate's key or an intermediate CA rather than an often renewed leaf. In "strict" mode
    /// (the default when <see cref="CertPins"/> is non-empty), a mismatch aborts the TLS request
    /// before protocol bytes are sent (<see cref="HexlmErrorCode.CertPinMismatch"/>). In "report"
    /// mode, the next sign-in reports the leaf's pin and the line's pin policy decides. Ordinary
    /// certificate validation applies either way; empty checks nothing. A malformed entry fails
    /// <see cref="HexlmClient.Create"/>.
    /// </summary>
    public IList<string> CertPins { get; } = new List<string>();

    /// <summary>
    /// Certificate pin enforcement mode: <see cref="PinModeStrict"/> (default when
    /// <see cref="CertPins"/> is non-empty) or <see cref="PinModeReport"/>.
    /// </summary>
    public string? PinMode { get; set; }

    /// <summary>
    /// Allows plain <c>http://</c> in <see cref="ServerUrl"/> for non-loopback hosts. Loopback
    /// addresses (<c>localhost</c>, <c>127.0.0.1</c>, <c>::1</c>) are always allowed.
    /// </summary>
    public bool AllowInsecureHttp { get; set; }

    /// <summary>
    /// Allows legacy unauthenticated server rejections to trigger session-ending or chain-clearing
    /// actions. Leave false unless talking to a pre-P1 server.
    /// </summary>
    public bool AllowUnauthenticatedRejects { get; set; }

    /// <summary>
    /// Uses a purely process-local session area without creating Windows named IPC objects shared
    /// with other instances of the same software line.
    /// </summary>
    public bool IsolateSession { get; set; }

    /// <summary>Overrides the device identifier the SDK derives from the machine.</summary>
    public string? DeviceId { get; set; }

    /// <summary>Where the default chain store lives; null uses %LOCALAPPDATA%\HexLM\&lt;line&gt;.</summary>
    public string? StoreDir { get; set; }

    /// <summary>Keeps the device chain instead of the SDK's DPAPI-sealed file; it then sees the chain in the clear.</summary>
    public IChainStore? Store { get; set; }

    /// <summary>A hardware key that signs through the host; the SDK signs in again with it on its own when the chain is gone.</summary>
    public IHexlmDog? Dog { get; set; }

    /// <summary>A hardware key in software, for development; ignored when <see cref="Dog"/> is set.</summary>
    public SoftDog? SoftDog { get; set; }

    /// <summary>The random wait before the first bootstrap after start; null means 3 s, zero or negative none.</summary>
    public TimeSpan? StartJitter { get; set; }

    /// <summary>The longest a call runs in the SDK (default 60 s).</summary>
    public TimeSpan CallTimeout { get; set; } = TimeSpan.FromSeconds(60);

    /// <summary>The longest a third-party sign-in waits for the user to scan and confirm (default 5 min).</summary>
    public TimeSpan OAuthTimeout { get; set; } = TimeSpan.FromMinutes(5);

    /// <summary>The longest a hosted file or package transfer runs (default 5 min).</summary>
    public TimeSpan TransferTimeout { get; set; } = TimeSpan.FromMinutes(5);
}

/// <summary>A hardware key in software: ed25519 from an optional 32-byte seed, or a random p256.</summary>
public sealed class SoftDog
{
    public SoftDog(string keyVer, byte[]? seed = null)
    {
        KeyVer = keyVer;
        Seed = seed;
    }

    public string KeyVer { get; }

    public byte[]? Seed { get; }
}

/// <summary>Signs as a hardware key. Called on SDK threads; implementations must be thread-safe.</summary>
public interface IHexlmDog
{
    /// <summary>The key version: ed25519, p256 or sm2.</summary>
    string KeyVer { get; }

    /// <summary>The public key as the dog encodes it, in hex.</summary>
    string PublicKey { get; }

    /// <summary>Signs <paramref name="message"/>; returns the 64-byte signature, or null when the dog refuses or is gone.</summary>
    byte[]? Sign(byte[] message);
}

/// <summary>
/// Keeps the device chain between runs. Called only while the SDK holds its instance lock, so
/// implementations need no locking of their own. The bytes are the chain in the clear.
/// </summary>
public interface IChainStore
{
    /// <summary>What was saved, or null when nothing is stored. Throwing fails the SDK call.</summary>
    byte[]? Load();

    void Save(byte[] data);

    /// <summary>Removes what was saved; removing nothing is not an error.</summary>
    void Delete();
}

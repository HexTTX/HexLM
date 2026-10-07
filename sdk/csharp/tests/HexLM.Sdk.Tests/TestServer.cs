using System;
using System.Diagnostics;
using System.IO;
using System.Net.Http;
using System.Text;
using HexLM.Json;

namespace HexLM.Tests;

/// <summary>
/// The real terminal server from internal/sdktest/cmd/testserver: it prints one JSON line with
/// its address and keys, serves until its stdin closes, and takes control calls under /_test/.
/// </summary>
internal sealed class TestServer : IDisposable
{
    public const string Password = "Correct-Horse-9";

    private readonly Process _process;
    private readonly HttpClient _http = new(new HttpClientHandler { UseProxy = false }) { Timeout = TimeSpan.FromSeconds(10) };

    public TestServer()
    {
        var exe = Environment.GetEnvironmentVariable("HEXLM_TEST_SERVER");
        Check.Require(!string.IsNullOrEmpty(exe), "HEXLM_TEST_SERVER is not set");
        _process = Process.Start(new ProcessStartInfo(exe!)
        {
            UseShellExecute = false,
            RedirectStandardInput = true,
            RedirectStandardOutput = true,
        })!;
        var line = _process.StandardOutput.ReadLine();
        Check.Require(line != null && JsonValue.TryParse(line, out _), "the test server said no hello");
        JsonValue.TryParse(line!, out var hello);
        string Field(string name) => hello.Get(name)?.AsString() ?? string.Empty;
        Url = Field("url");
        SoftwareId = Field("software_id");
        VersionId = Field("version_id");
        VersionKey = Field("version_key");
        CodeSignKey = Field("code_sign_key");
        PublicBaseUrl = Field("public_base_url");
    }

    public string Url { get; }

    public string SoftwareId { get; }

    public string VersionId { get; }

    public string VersionKey { get; }

    public string CodeSignKey { get; }

    public string PublicBaseUrl { get; }

    /// <summary>A config for this server that keeps its chain under <paramref name="dir"/> and starts at once.</summary>
    public HexlmConfig Config(string dir) => new()
    {
        ServerUrl = Url,
        SoftwareId = SoftwareId,
        VersionId = VersionId,
        VersionKey = VersionKey,
        StoreDir = dir,
        StartJitter = TimeSpan.Zero,
    };

    public JsonValue Call(string method, string path, string body = "")
    {
        using var request = new HttpRequestMessage(new HttpMethod(method), Url + path);
        if (method != "GET")
        {
            request.Content = new StringContent(body, Encoding.UTF8, "application/json");
        }

        using var response = _http.SendAsync(request).GetAwaiter().GetResult();
        var text = response.Content.ReadAsStringAsync().GetAwaiter().GetResult();
        Check.Require(response.IsSuccessStatusCode && JsonValue.TryParse(text, out _), $"{path} answered {(int)response.StatusCode} {text}");
        JsonValue.TryParse(text, out var value);
        var error = value.Get("error")?.AsString();
        Check.Require(string.IsNullOrEmpty(error), $"{path}: {error}");
        return value;
    }

    public JsonValue Call(string method, string path, JsonValue body) => Call(method, path, body.ToString());

    public long Count(string path) => Call("GET", path).Get("count") is { } c && c.TryInt64(out var n) ? n : -1;

    public void Queue(string userName, string content)
    {
        var body = JsonValue.Object();
        body.Set("user_name", JsonValue.From(userName));
        body.Set("content", JsonValue.From(content));
        Call("POST", "/_test/messages", body);
    }

    public void Dispose()
    {
        _http.Dispose();
        _process.StandardInput.Close();
        if (!_process.WaitForExit(15000))
        {
            _process.Kill();
        }

        _process.Dispose();
    }
}

/// <summary>A directory removed with the object.</summary>
internal sealed class TempDir : IDisposable
{
    public TempDir()
    {
        Path = System.IO.Path.Combine(System.IO.Path.GetTempPath(), "hexlm-cs-" + Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(Path);
    }

    public string Path { get; }

    public string File(string name) => System.IO.Path.Combine(Path, name);

    public void Dispose()
    {
        try
        {
            Directory.Delete(Path, true);
        }
        catch (IOException)
        {
            // A file still open elsewhere leaves the directory for the system's temp cleanup.
        }
    }
}

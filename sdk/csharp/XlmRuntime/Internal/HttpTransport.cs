using System.Net.Http.Headers;
using System.Text;

namespace XlmRuntime.Internal;

internal class HttpTransport : IDisposable
{
    private readonly HttpClient _client;
    private readonly string _baseUrl;
    private bool _disposed;

    public HttpTransport(string baseUrl, int timeoutMs)
    {
        _baseUrl = baseUrl.TrimEnd('/');
        _client = new HttpClient { Timeout = TimeSpan.FromMilliseconds(timeoutMs) };
    }

    public HttpResponseMessage PostJson(string path, string body,
        Dictionary<string, string> headers)
    {
        var request = new HttpRequestMessage(HttpMethod.Post, _baseUrl + path);
        request.Content = new StringContent(body, Encoding.UTF8, "application/json");
        foreach (var h in headers)
            request.Headers.TryAddWithoutValidation(h.Key, h.Value);
        return _client.Send(request);
    }

    public HttpResponseMessage GetJson(string path, Dictionary<string, string> headers)
    {
        var request = new HttpRequestMessage(HttpMethod.Get, _baseUrl + path);
        foreach (var h in headers)
            request.Headers.TryAddWithoutValidation(h.Key, h.Value);
        return _client.Send(request);
    }

    public HttpResponseMessage DeleteJson(string path, Dictionary<string, string> headers)
    {
        var request = new HttpRequestMessage(HttpMethod.Delete, _baseUrl + path);
        foreach (var h in headers)
            request.Headers.TryAddWithoutValidation(h.Key, h.Value);
        return _client.Send(request);
    }

    public void Dispose()
    {
        if (!_disposed)
        {
            _client.Dispose();
            _disposed = true;
        }
    }
}

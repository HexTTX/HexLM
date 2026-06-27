import json
import urllib.request
import urllib.error
from typing import Optional

class HttpResponse:
    def __init__(self, status_code: int = 0, body: str = "", headers: Optional[dict] = None):
        self.status_code = status_code
        self.body = body
        self.headers = headers or {}


def _http_request(method: str, base_url: str, path: str,
                  body: str, headers: dict, timeout_ms: int) -> HttpResponse:
    url = base_url.rstrip("/") + path
    data = body.encode("utf-8") if body else None

    req = urllib.request.Request(url, data=data, method=method)
    for k, v in headers.items():
        req.add_header(k, v)

    try:
        resp = urllib.request.urlopen(req, timeout=timeout_ms / 1000)
        return HttpResponse(
            status_code=resp.status,
            body=resp.read().decode("utf-8", errors="replace"),
            headers=dict(resp.headers),
        )
    except urllib.error.HTTPError as e:
        return HttpResponse(
            status_code=e.code,
            body=e.read().decode("utf-8", errors="replace"),
            headers=dict(e.headers),
        )
    except Exception as e:
        return HttpResponse(status_code=0, body=str(e))


def post_json(base_url: str, path: str, body: str,
              headers: dict, timeout_ms: int) -> HttpResponse:
    return _http_request("POST", base_url, path, body, headers, timeout_ms)


def get_json(base_url: str, path: str, headers: dict, timeout_ms: int) -> HttpResponse:
    return _http_request("GET", base_url, path, "", headers, timeout_ms)


def delete_json(base_url: str, path: str, headers: dict, timeout_ms: int) -> HttpResponse:
    return _http_request("DELETE", base_url, path, "", headers, timeout_ms)

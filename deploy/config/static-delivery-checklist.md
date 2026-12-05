# Static Delivery Checklist

This boundary keeps transfer compression at the reverse-proxy edge while the
Go application continues to serve the same bytes and cache headers.

## Compression Boundary

- Caddy negotiates `zstd` or `gzip` with its built-in `encode @compressible zstd gzip`
  handler (`@compressible not path /api/order/*`).
- Nginx enables gzip only for responses whose MIME type is in the template's
  explicit allowlist: HTML, plain text, CSS, XML/XHTML, JSON, JavaScript, SVG
  and WebAssembly, and explicitly sets `gzip off` under `location ^~ /api/order/`.
- The Nginx minimum response size is 1 KiB and the compression level is 5.
- Both proxy paths must emit `Vary: Accept-Encoding` when negotiation is
  active.
- Direct Go deployments remain uncompressed. Adding application-layer
  compression requires a separate design covering buffering, streaming,
  cancellation and response-size limits.

## Exclusions

Do not force compression for `/api/order/*` (responses carry sensitive redeem
card numbers), JPEG, PNG, WebP, AVIF, already-compressed fonts, ZIP/gzip
archives, PDF, arbitrary downloads, WebSocket upgrades or encrypted payloads.
The proxy must not change API, authentication, health-check or payment-callback
semantics.

## Keep-Alive Alignment

- The Go HTTP server sets `IdleTimeout: 180s` (`main.go`) so terminals on the
  default 120-second heartbeat interval reuse TCP/TLS connections across pings.
- Nginx keeps `keepalive_timeout 180s`, `upstream keepalive 32` with
  `keepalive_timeout 180s`, `proxy_http_version 1.1`, and `proxy_set_header Connection ""`
  on proxied locations.
- Caddy sets `reverse_proxy` HTTP transport `keepalive 180s`.

## Cache Contract

Hashed `/assets/*` responses keep:

```text
Cache-Control: public, max-age=31536000, immutable
```

The header applies to GET and HEAD requests for embedded and external assets.
`index.html`, API responses and health checks do not receive the immutable
asset header.

## Verification

After substituting `__SERVER_NAME__` and `__HEXLM_UPSTREAM__` in disposable
copies of the templates:

```bash
caddy fmt --diff hexlm-caddy-validation.Caddyfile
caddy validate --config hexlm-caddy-validation.Caddyfile
# hexlm.conf is an http{} include fragment; wrap it in an events{} + http{ include ...; } test file for standalone nginx -t.
nginx -t -c hexlm-nginx-validation.conf
curl -I --compressed https://example.invalid/assets/app-<hash>.js
curl -I -H 'Accept-Encoding: identity' https://example.invalid/assets/app-<hash>.js
curl -I https://example.invalid/
```

Compare the same JS and CSS asset in compressed and identity requests. Record
the encoded byte size, `Content-Encoding`, `Vary` and `Cache-Control` headers;
do not claim a transfer improvement from unrelated assets or different builds.

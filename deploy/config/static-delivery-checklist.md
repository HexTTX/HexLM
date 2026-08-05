# Static Delivery Checklist

This boundary keeps transfer compression at the reverse-proxy edge while the
Go application continues to serve the same bytes and cache headers.

## Compression Boundary

- Caddy negotiates `zstd` or `gzip` with its built-in `encode zstd gzip`
  handler.
- Nginx enables gzip only for responses whose MIME type is in the template's
  explicit allowlist: HTML, plain text, CSS, XML/XHTML, JSON, JavaScript, SVG
  and WebAssembly.
- The Nginx minimum response size is 1 KiB and the compression level is 5.
- Both proxy paths must emit `Vary: Accept-Encoding` when negotiation is
  active.
- Direct Go deployments remain uncompressed. Adding application-layer
  compression requires a separate design covering buffering, streaming,
  cancellation and response-size limits.

## Exclusions

Do not force compression for JPEG, PNG, WebP, AVIF, already-compressed fonts,
ZIP/gzip archives, PDF, arbitrary downloads, WebSocket upgrades or encrypted
payloads. The proxy must not change API, authentication, health-check or
payment-callback semantics.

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
nginx -t -c hexlm-nginx-validation.conf
curl -I --compressed https://example.invalid/assets/app-<hash>.js
curl -I -H 'Accept-Encoding: identity' https://example.invalid/assets/app-<hash>.js
curl -I https://example.invalid/
```

Compare the same JS and CSS asset in compressed and identity requests. Record
the encoded byte size, `Content-Encoding`, `Vary` and `Cache-Control` headers;
do not claim a transfer improvement from unrelated assets or different builds.

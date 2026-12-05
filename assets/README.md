# Runtime Assets

This directory contains immutable assets used by the HexLM runtime.

`changelogs.json` is bundled with the source tree.

`ip2region.xdb` (IPv4) and `ip2region_v6.xdb` are intentionally not committed. Deployment and release builds download both from the upstream `lionsoul2014/ip2region` project at the same pinned commit and verify each SHA256 checksum before packaging or starting the local Docker workflow.

If you also drop an optional ZXINC `ipv6wry.db` (IPDB v1) file into this directory, HexLM automatically prefers it for IPv6 lookups and falls back to `ip2region_v6.xdb` when `ipv6wry.db` is absent.

Pinned upstream commit:

```text
268430d02355c190558c7f3dde77a9092a2eb5e1
```

IPv4 source and SHA256:

```text
https://raw.githubusercontent.com/lionsoul2014/ip2region/268430d02355c190558c7f3dde77a9092a2eb5e1/data/ip2region_v4.xdb
8e31bbdccb5bf21028af10592d4312ec975da0bffa108c0c5d862a12190f9ad3
```

IPv6 source and SHA256:

```text
https://raw.githubusercontent.com/lionsoul2014/ip2region/268430d02355c190558c7f3dde77a9092a2eb5e1/data/ip2region_v6.xdb
939f6b46bd2b8bec3cf7c5ceb8ba782266ae9b1f35b5ba7916700dec0b7506ed
```

To update either asset, change its pinned URL and checksum together in `Dockerfile`, `.github/workflows/release.yml`, `.gitea/workflows/release.yml`, and `deploy/deploy.sh`. Preserve the upstream Apache-2.0 OR MIT license notice when redistributing the databases.

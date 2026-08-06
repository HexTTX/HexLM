# Runtime Assets

This directory contains immutable assets used by the HexLM runtime.

`changelogs.json` is bundled with the source tree.

`ip2region.xdb` (IPv4) and `ip2region_v6.xdb` are intentionally not committed. Deployment and release builds download both from the upstream `lionsoul2014/ip2region` project at the same pinned commit and verify each SHA256 checksum before packaging or starting the local Docker workflow.

Pinned upstream commit:

```text
5a401aaebbe26b80cf0702bcc1934f1a556c9cf7
```

IPv4 source and SHA256:

```text
https://raw.githubusercontent.com/lionsoul2014/ip2region/5a401aaebbe26b80cf0702bcc1934f1a556c9cf7/data/ip2region_v4.xdb
7ae88a996f8b464b68813609fe725f687bf484f5b1480c39f0f3eeb1c6c597be
```

IPv6 source and SHA256:

```text
https://raw.githubusercontent.com/lionsoul2014/ip2region/5a401aaebbe26b80cf0702bcc1934f1a556c9cf7/data/ip2region_v6.xdb
5b93da35ac28bc316dccc54a758381f7a874ae0461dd51ff5df5e34815586f11
```

To update either asset, change its pinned URL and checksum together in `Dockerfile`, `.github/workflows/release.yml`, `.gitea/workflows/release.yml`, and `deploy/deploy.sh`. Preserve the upstream Apache-2.0 OR MIT license notice when redistributing the databases.

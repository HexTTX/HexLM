# Runtime Assets

This directory contains immutable assets used by the HexLM runtime.

`changelogs.json` is bundled with the source tree.

`ip2region.xdb` is intentionally not committed. Deployment and release builds download it from the upstream `lionsoul2014/ip2region` project at a pinned commit and verify its SHA256 checksum before packaging or starting the local Docker workflow.

Default source:

```text
https://raw.githubusercontent.com/lionsoul2014/ip2region/82a73fa60d8c/data/ip2region_v4.xdb
```

Default SHA256:

```text
cabf0493883e94015da95ce9ef22b514d9494eb47f66b22942c7710c5d6720be
```

To update this asset, change the pinned URL and checksum together in `Dockerfile`, `.github/workflows/release.yml`, and `deploy/deploy.sh`.

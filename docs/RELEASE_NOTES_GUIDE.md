# Release Notes Guide

This guide defines how HexLM GitHub Release notes are written and generated.

## Goal

Release notes are user-facing product notes for the public GitHub repository. They should help operators choose the correct download, understand why the release matters, and upgrade safely. Do not publish a release body that only says "download the archive".

GitHub Release notes SHOULD be written in English. The in-app changelog may stay Chinese, but `docs/releases/vX.Y.Z.md` is the public English draft used by the release workflow.

## Required Structure

Every GitHub Release body SHOULD use this structure:

1. `## 📋 Release Metadata`
2. `## 📦 Download based on your OS`
3. `## ✨ Release Highlights`
4. `## 🛠️ What's Changed`
5. `## ⚙️ Upgrade Notes`
6. `## 🔍 Verify Downloads`

The release workflow may let GitHub append additional generated notes after the generated body. The HexLM-generated sections must still stand on their own.

## Release Metadata

Generate a compact table before the download section:

| Item | Value |
| --- | --- |
| Release tag | Link to `https://github.com/HexTTX/HexLM/releases/tag/vX.Y.Z` |
| Release commit | Link to the exact commit SHA used by the release workflow |
| Full changelog | Link to `vPrevious...vCurrent` |
| Checksums | Link to `SHA256SUMS.txt` |
| Windows package | Link to the primary Windows archive |

This metadata makes the release page auditable even before GitHub appends its
generated commit notes. It should reference the exact release commit rather
than a branch name alone.

## Download Section

Generate a table with direct links to release assets:

| OS | Asset |
| --- | --- |
| Windows | `hexlm_X.Y.Z_windows_amd64.zip` |
| Linux | `hexlm_X.Y.Z_linux_amd64.tar.gz`, `hexlm_X.Y.Z_linux_arm64.tar.gz` |
| macOS | `hexlm_X.Y.Z_darwin_amd64.tar.gz`, `hexlm_X.Y.Z_darwin_arm64.tar.gz` |
| Checksum | `SHA256SUMS.txt` |
| SDKs A.B.C | `hexlm-sdk-go-A.B.C.zip`, `hexlm-sdk-cpp-A.B.C.zip`, `hexlm-sdk-csharp-A.B.C.zip`, `hexlm-sdk-python-A.B.C.zip` |

Badge-style links are allowed when the asset names are stable.

The SDK archives carry the SDK version, which moves independently of the server version, and
are attached to every GitHub release. Releases published from Gitea carry the server only, so
their notes leave the SDK row out (`RELEASE_INCLUDE_SDKS=false`).

## ✨ Release Highlights

Write 3 to 6 highlights. Each highlight SHOULD have a short heading (preferably with a thematic emoji, e.g. 🔦 for key highlight or 🤖 for AI) and a short paragraph. Use product language, not commit language.

Good:

```md
### SDK integration is safer to roll out

This release tightens request signing, encrypted transport, and session reuse so SDK callers can move closer to real client integration instead of sample-only flows.
```

Avoid:

```md
### fix(security): require X-Sign
```

## 🛠️ What's Changed

Group user-visible items by:

- Features
- Fixes
- Improvements
- Security
- Breaking Changes

Prefer `assets/changelogs.json` as the source of curated user-facing entries, then translate and rewrite them into English release text. Use commit history only to fill gaps.

## ⚙️ Upgrade Notes

Always include:

- Back up the database before upgrading.
- Review `config.example.yaml` for new configuration keys.
- Run the bundled `dbmigrate` binary (or Docker Compose `--profile migration run --rm dbmigrate`) before starting the updated server when `DB_AUTO_MIGRATE=false`.
- Replace `hexlm`, `dbmigrate`, and `hexlm-codesign` from the archive, then restart the service.

If a release changes links, keys, authentication, encryption, database behavior, or deployment files, call that out explicitly.

## 🔍 Verify Downloads

Always include SHA256 verification commands:

```bash
sha256sum -c SHA256SUMS.txt
```

```powershell
Get-FileHash -Algorithm SHA256 .\hexlm_X.Y.Z_windows_amd64.zip
```

## Agent Release Cruise Rules

When preparing a new release, the Agent SHOULD create or update:

```text
docs/releases/vX.Y.Z.md
```

That file MUST be written in English. It may contain only the sections that need human wording, usually `## ✨ Release Highlights`, `## 🛠️ What's Changed`, and release-specific `## ⚙️ Upgrade Notes`. The workflow generator combines it with downloads and verification instructions.

If `docs/releases/vX.Y.Z.md` is missing, the generator falls back to `assets/changelogs.json` and produces a complete but less editorial release body. This fallback is acceptable for local previews, but official releases SHOULD include the English draft. If the draft omits `## 🛠️ What's Changed`, that section falls back to `assets/changelogs.json`.

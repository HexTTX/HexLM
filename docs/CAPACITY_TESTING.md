# Capacity Testing

HexLM capacity testing drives the real binary terminal protocol (`POST /term`, HPKE / Ed25519 / AES-GCM / MAC) through Caddy HTTPS using clients built directly on `sdk/go/termclient`. Generated accounts, version keys, and raw run logs must never be committed to Git.

For multi-profile sizing and resource budgets calibrated against the latest `/term` run, see [CAPACITY_ASSESSMENT.md](CAPACITY_ASSESSMENT.md) and [SINGLE_NODE_CAPACITY.md](SINGLE_NODE_CAPACITY.md).

## Prerequisites

- Use an isolated target instance and SQLite database whose state may be discarded after the run.
- Keep production rate limits (`60/min` per source IP, `60/min` per session, `admission.per_line=32`) and the full `RiskService` enabled; simulate distributed public client IPs across a trusted reverse proxy rather than disabling rate limits or risk checks.
- Seed a realistic mature database (for example, `100,000` existing end-users and device chains) and run `ANALYZE` plus `PRAGMA wal_checkpoint(TRUNCATE)` before measurement so B-tree depth and index selectivity match real production deployments.
- Use Poisson / jittered human-like inter-arrival times (`120s ± 10s` staggered heartbeats; exponential `CV ≈ 1.0` daily intervals) so `SignalReqPattern` tests real risk accuracy rather than tripping on synthetic uniform clocks.
- Start a target resource sampler alongside the runner to record `hexlm` / Caddy CPU, RSS, SQLite DB and WAL sizes, load average, and application warning/error logs.

## Workloads

1. **Cold-start session rebuild (`Reissue`)**: bring `20,000` distinct multi-IP users online concurrently within `admission.per_line` (`24` workers + SDK backoff retry on `BOOTSTRAP_ADMIT_FULL`) to measure recovery rate, memory footprint of live sessions, and DB index behavior.
2. **Realistic steady-state mixed traffic + Risk Engine audit (5m+)**: hold `20,000` active sessions on staggered `120s ± 10s` heartbeats alongside Poisson `KindDaily` (`75%` `ACTION_VAR_FETCH`, `15%` `ACTION_VAR_STORE`, `5%` `ACTION_MSG_FETCH`, `5%` `ACTION_RELEASE_CHECK`), concurrent background auth (`FirstAuth` password login, `ACCT_INTENT_SIGNUP` password registration, `OneCard` registration, `Reissue`), and injected bad-actor samples (uniform-interval bot traffic and corrupted-MAC protocol anomalies) across a full 5-minute `RunScoreCycle`.
3. **Stepped ceilings**: ramp pure `Heartbeat`, mixed `KindDaily` (with live heartbeat background), pure-read `ACTION_VAR_FETCH`, `OneCard` registration, and `Argon2id` password login/signup to find physical CPU, SQLite WAL, and public egress ceilings.
4. **Wire-level byte calibration**: wrap client TCP `net.Conn` over real public HTTPS to measure exact TX/RX wire bytes (including TLS 1.3 and HTTP/2 framing) for reused keep-alive connections (`>= 180s`) versus short-lived TLS handshakes.

## 2026-12-05 Reference Run (`v3.8.3` + Migration `000106`, Binary `/term`)

### Target Environment

- **Host**: Isolated `4C / 3.8 GiB RAM / 40 GiB disk / 3 Mbps public egress` Debian 12 server running `HexLM v3.8.3` (commit `198016c4`, including migration `000106_reissue_credentials_app_device_index`) behind `Caddy 2.6.2` (HTTP/2 + TLS 1.3 + `zstd` + `keepalive 180s`).
- **Database & runtime settings**: SQLite WAL (`sqlite_max_open_conns: 1`, `sqlite_cache_size: -131072`, `sqlite_busy_timeout_ms: 5000`), `GOMEMLIMIT=2600MiB`, `ADMISSION_ARGON2_POOL=8`, `RATE_LIMIT_MEMORY_MAX_ENTRIES=65536`, `Argon2id(32 MiB, t=3, p=1)`, default rate limits (`60/min` per source IP and per session, `admission.per_line=32`), and default `RiskService`.
- **Dataset & transport caveat**: `100,300` seeded mature end-users (`~204 MB` initial SQLite database) with `20,000` live logical `termsession` entries and `20,000+` distinct simulated regional ISP IP buckets held simultaneously in `hexlm` (95% unique IPs, 5% small NAT groups of 3–4 users/IP). The load runner multiplexed those `20,000` logical sessions across `256` persistent HTTP/2 TCP/TLS connections (`MaxConnsPerHost=256`); therefore `hexlm` session/rate-limit/DB/crypto costs were measured at full 20k scale, while Caddy and Linux kernel socket memory (`55–78 MB`) reflected `256` sockets rather than `20,000` independent client TLS sockets. Direct-to-Caddy deployments without an upstream TLS-terminating LB/CDN should budget an additional `~40–60 KB` per persistent client TLS socket (`~0.8–1.2 GB` at 20k direct sockets).

### Covering Index A/B Comparison (`000106_reissue_credentials_app_device_index`)

Running the 100k-user mature database test exposed a missing composite index on `reissue_credentials(app_id, device_id, end_user_id)` queried by `RiskService.ObserveAuth` on every `FirstAuth` and `Reissue`. Adding migration `000106` produced the following direct A/B improvement on the identical 100k-user dataset:

| Metric (`100k-user DB`, `20k` live sessions) | Before `000106` | After `000106` | Improvement |
| --- | ---: | ---: | ---: |
| `20,000`-user `Reissue` cold start (`24` workers) | `68.0 /s` (P95 `509.1 ms`, `294 s`) | `709.5 /s` (P95 `63.2 ms`, `28.2 s`) | **10.4× faster** |
| Peak SQLite WAL size | `791.5 MB` (checkpoint starved) | `6.6 MB` | **120× smaller** |
| `hexlm` CPU avg / peak | `276.5%` / `298.0%` | `85.2%` / `132.0%` | **-69% CPU** |
| `KindDaily` `700 RPS` (+`167/s` HB) | `626.9 RPS` (P95 `296.0 ms`) | `689.5 RPS` (P95 `29.9 ms`) | **10× lower P95** |
| Public `KindDaily` `3 Mbps` ceiling | `543–557 RPS` (`2.31 Mbps`) | `715–721 RPS` (`2.97 Mbps`) | **+30% public RPS** |

### Loopback Server Ceilings (`v3.8.3` + `000106`, `100k`-User DB, `20,000` Live Sessions)

Across `317,108` real encrypted `/term` frames in the post-`000106` ceiling suite, business error rate was **`0.00%`** with **zero SQLite `locked`/`busy` errors**:

| Workload | Test Tier | Actual RPS | Success | P50 | P95 | P99 |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Cold-start `Reissue` | `20,000` users / `24` workers | `709.5` | `100.00%` | `30.3 ms` | `63.2 ms` | `77.7 ms` |
| Pure `Heartbeat` (`20k` pool) | `1,000 RPS` (`20 s`) | `997.3` | `100.00%` | `0.6 ms` | `1.1 ms` | `1.8 ms` |
| Pure `Heartbeat` (`20k` pool) | `2,000 RPS` (`20 s`) | `2,002.9` | `100.00%` | `0.6 ms` | `1.4 ms` | `2.4 ms` |
| Pure `Heartbeat` (`20k` pool) | `3,500 RPS` (`20 s`) | `3,476.3` | `100.00%` | `0.9 ms` | `3.0 ms` | `6.3 ms` |
| Pure `Heartbeat` (`20k` pool) | `5,000 RPS` (`20 s`) | `4,999.7` | `100.00%` | `1.4 ms` | `6.2 ms` | `11.3 ms` |
| Mixed `KindDaily` (+`167/s` HB) | `400 RPS` (`25 s`) | `391.0` | `100.00%` | `2.0 ms` | `7.6 ms` | `13.7 ms` |
| Mixed `KindDaily` (+`167/s` HB) | `700 RPS` (`25 s`) | `689.5` | `100.00%` | `7.5 ms` | `29.9 ms` | `49.1 ms` |
| Mixed `KindDaily` (+`167/s` HB) | `1,000 RPS` (`25 s`) | `791.5` | `100.00%` | `182.7 ms` | `393.8 ms` | `519.1 ms` |
| Pure-read `VAR_FETCH` | `1,200 RPS` (`20 s`) | `882.1` | `100.00%` | `165.8 ms` | `344.4 ms` | `444.6 ms` |
| `OneCard` registration | `1,500` cards / `24` workers | `236.9` | `100.00%` | `93.1 ms` | `175.0 ms` | `230.5 ms` |
| Password `FirstAuth` (`Argon2id`) | `300` accounts / `16` workers | `45.7` | `100.00%` | `342.1 ms` | `471.0 ms` | `535.9 ms` |
| Password self-signup (`Argon2id`) | `300` new users / `16` workers | `44.7` | `100.00%` | `350.4 ms` | `536.0 ms` | `627.3 ms` |

### Public HTTPS Wire Calibration & `3 Mbps` Egress Ceiling

| Measurement | Tier / Sample | Actual RPS | Error Rate | P50 | P95 | Wire Bytes / Server Egress |
| --- | --- | ---: | ---: | ---: | ---: | --- |
| Wire calibration: `Heartbeat` (reused HTTP/2) | `60` reqs | `52.1` | `0.00%` | `19.2 ms` | `19.8 ms` | `180 B` TX + `215 B` RX = **`395 B`** |
| Wire calibration: `Heartbeat` (fresh TLS 1.3) | `20` reqs | `14.4` | `0.00%` | `68.4 ms` | `79.0 ms` | `2,007 B` TX + `4,500 B` RX = **`6,507 B` (16.5×)** |
| Wire calibration: `VAR_FETCH` (3 keys, reused) | `60` reqs | `48.3` | `0.00%` | `20.6 ms` | `21.4 ms` | `249 B` TX + `655 B` RX = **`904 B`** |
| Public `KindDaily` (multi-IP default limits) | `400 RPS` (`25 s`) | `393.4` | `0.00%` | `23.2 ms` | `38.7 ms` | `1.64 Mbps` (`200.6 KB/s`) |
| Public `KindDaily` (multi-IP default limits) | `600 RPS` (`25 s`) | `606.6` | `0.00%` | `60.9 ms` | `138.9 ms` | `2.53 Mbps` (`308.7 KB/s`) |
| Public `KindDaily` (multi-IP default limits) | `800 RPS` (`25 s`) | `721.4` | `0.00%` | `214.3 ms` | `308.6 ms` | **`2.97 Mbps`** (`362.3 KB/s`, `3 Mbps` wall) |
| Public `Heartbeat` (multi-IP default limits) | `800 RPS` (`20 s`) | `802.9` | `0.00%` | `18.1 ms` | `18.7 ms` | `1.39 Mbps` (`169.3 KB/s`) |
| Public `Heartbeat` (multi-IP default limits) | `1,500 RPS` (`20 s`) | `1,509.2` | `0.00%` | `46.6 ms` | `85.7 ms` | `2.59 Mbps` (`316.1 KB/s`) |
| Public `Heartbeat` (multi-IP default limits) | `2,500 RPS` (`20 s`) | `2,006.3` | `0.30%`* | `79.4 ms` | `105.6 ms` | **`2.94 Mbps`** (`358.4 KB/s`, `3 Mbps` wall) |

> \* In the `2,500 RPS` public heartbeat tier, `122` frames (`0.30%`) received `STATUS_RATE_LIMITED` from the 5% simulated shared-NAT IPs hitting the default `60/min` source bucket as expected.

### Four Core Sizing Signals (`v3.8.3` + `000106`, `4C4G-40G-3Mbps`)

For multi-axis capacity modeling (`min(CPU, Memory, Bandwidth, Rate-Limit Buckets)`):

- **Peak CPU%**: `hexlm` averaged `85.2%` and peaked at `132.0%` out of `400%` (4 vCPU, ~33% host CPU utilization) during the post-`000106` ceiling suite; Caddy peaked at `3.5%`.
- **Peak RSS**: `hexlm` started at `80.8 MB`, held `426–539 MB` under steady `20,000`-session mixed traffic (with 128 MiB SQLite cache and 20k+ IP rate-limit entries), and peaked transiently at `1,486.7 MB` under combined `5,000 RPS` heartbeat + `16`-worker `Argon2id` bursts (`GOMEMLIMIT=2600MiB`); Caddy stayed at `55–78 MB` over `256` multiplexed HTTP/2 sockets.
- **Peak Egress Bandwidth**: `20,000` sessions on `120 s` heartbeats (`167 RPS`) used only `~0.28 Mbps` (`9%` of `3 Mbps`); adding `250 RPS` mixed `KindDaily` used `~1.46 Mbps` (`49%`); public `3 Mbps` saturation occurred at `721 RPS` `KindDaily` (`2.97 Mbps`) and `2,006 RPS` `Heartbeat` (`2.94 Mbps`).
- **P99 & Error Rate at `20,000` Logical Sessions**: `0.00%` business error rate across `20k Reissue` (P99 `77.7 ms`), `400 RPS` mixed `KindDaily` + `167/s` HB (P99 `13.7 ms`), `700 RPS` mixed `KindDaily` + `167/s` HB (P99 `49.1 ms`), and `600 RPS` public `KindDaily` (P99 `195.7 ms`).

### Risk Engine & Resource Audit

- **Risk accuracy (5-minute steady state across one full `RunScoreCycle`)**: `20,000` normal live users + `7,575` background authentications produced **`0` false-positive risk signals** and **`0` enforcements**; all `5/5` injected uniform-interval bot actors triggered `req_pattern`, and all `5/5` injected corrupted-MAC actors triggered `fail_streak` plus immediate `restrict_device:protocol_anomaly` enforcement.
- **Admission protection**: driving `48` concurrent `Reissue` workers against one software line (`admission.per_line=32`) cleanly rejected excess load with `STATUS_BOOTSTRAP_ADMIT_FULL` and zero SQLite lock failures.
- **Storage & WAL**: `hexlm.db` grew from `203.7 MB` to `215.9 MB` across the post-`000106` ceiling suite while SQLite WAL stayed bounded at `6.6 MB`.

---

## Stop Conditions

Stop or mark a tier invalid when unexpected business failures occur, SQLite `locked`/`busy` conflicts grow, database pool wait time rises continuously, sustained CPU stays above 70 percent, or container memory exceeds 80 percent of its limit.

The stable operating capacity is the highest tier that remains below all stop conditions for its full hold period, reduced by a 30 percent operating reserve. Always report the proxy keep-alive setting, application rate limits, protocol/transport configuration, cache backend, SQLite settings, dataset size, and host resource limits alongside every result.

---

## Archived Baseline: 2026-07-15 Reference Run (`3.6.x`, Legacy `/client` JSON API)

> Historical record only: the former JSON `/client` API has been removed and superseded by the binary `/term` protocol measured above.

This archived run used an isolated `1C1G + SQLite + memory cache` target behind Caddy HTTPS with the former `lightweight` `/client` transport, `APP_ENV=pressure_test`, and raised runner limits at Caddy:

| Workload (Legacy `/client`) | Test tier | Result | P95 |
| --- | ---: | --- | ---: |
| Access decision authorization | 10 RPS | 100% business success | 117.6 ms |
| Access decision authorization | 20 RPS | 100% business success | 110.6 ms |
| Access decision authorization | 40 RPS | 100% business success | 111.4 ms |
| Authenticated heartbeat | 40 RPS | 100% business success | 113.7 ms |
| Registration | 1 TPS | 100% business success | 124.7 ms |
| Registration | 3 TPS | 98.34% business success | 128.5 ms |
| Registration | 5 TPS | about 99.0% business success | 126.5 ms |
| Registration | 10 TPS | 95.33% business success | 131.0 ms |
| Active online sessions | 400 sessions | 99.79% heartbeat success | 116.9 ms |
| Active online sessions | 500 sessions | 98.95% heartbeat success | 113.8 ms |
| Active online sessions | 600 sessions | 98.42% heartbeat success | 118.3 ms |

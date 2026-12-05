# Capacity Testing

HexLM capacity testing uses the real client protocol through Caddy HTTPS. The k6 suite, its environment file, generated accounts, and result data intentionally remain in the Git-local `.local/k6/` directory.

> The workloads and the reference run below drove the former JSON client API (`/client`), which has been removed. They are retained as an archived 3.6.x historical baseline and must be rewritten for the current binary terminal protocol (`/term`); for current `v3.8.1` single-node sizing and resource budgets, see [CAPACITY_ASSESSMENT.md](CAPACITY_ASSESSMENT.md) and [SINGLE_NODE_CAPACITY.md](SINGLE_NODE_CAPACITY.md).

## Prerequisites

- Use an isolated server whose SQLite data may be reset.
- Enable `APP_ENV=pressure_test` only for the test container and configure an explicit client rate and burst.
- Limit any reverse-proxy exception to the fixed test-runner source IP.
- Create a dedicated application line for the test workload. Do not place version keys, session tokens, passwords, or generated account pools in Git.
- Start the target sampler before k6. It records container CPU, memory, PIDs, SQLite lock logs and, when supplied with an administrator credential, database runtime metrics.

## Workloads

1. Registration: bootstrap once, then create unique users and devices at a constant arrival rate. Treat any 503 or business failure as an unstable write tier.
2. Authorization: pre-create a distributed session pool, then issue `/client/access/decision` at a constant arrival rate. Do not reuse a small session subset or per-session rate limits will dominate the result.
3. Online sessions: pre-create sessions in setup, ramp only their active heartbeat loops, and add initial random jitter before the first heartbeat. This measures sustained liveness rather than a synchronized cold start.

## 2026-07-15 Reference Run

This reference run used an isolated `1C1G + SQLite + memory cache` target behind Caddy HTTPS. The k6 runner first fetched `/public/client/config`, verified its configuration signature, and used the returned `lightweight` client transport for every `/client/*` request. Lightweight requests and responses therefore used the same version-key-derived transform and request signing path as the client protocol, rather than plain JSON requests.

The run temporarily set only the target container to `APP_ENV=pressure_test` and raised the test-runner source limit at Caddy. Production was restored afterwards. These exceptions were required to measure server capacity; they are not the production registration policy.

| Workload | Test tier | Result | P95 |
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

Interpretation:

- The 40 RPS authorization tiers prove a short-hold lower bound, not an authorization ceiling.
- Registration is a SQLite write path. One TPS was stable in this run; three to five TPS were already at the error threshold, and ten TPS was unstable.
- Four hundred active sessions was the archived 3.6.x `/client` baseline operating boundary in this run (superseded by the 2026-08-30 retest in [SINGLE_NODE_CAPACITY.md](SINGLE_NODE_CAPACITY.md) and the current `/term` estimates in [CAPACITY_ASSESSMENT.md](CAPACITY_ASSESSMENT.md)). Five hundred and six hundred sessions in this 3.6.x run produced increasing heartbeat failures, SQLite write-busy delays, and capacity guardrail warnings.
- Registration capacity above is measured with the temporary pressure-test override. Production keeps the per-IP registration anti-abuse limit and must not be interpreted as accepting these rates from one public IP.

### Target Sampling

The target sampler collected 282 samples at roughly three-second intervals over the staged run:

- HexLM container CPU averaged 12.31%, peaked at 92.75%, and exceeded 70% in 25 samples.
- Container memory ranged from about 88 MiB to 124 MiB within its 1 GiB limit. No OOM event occurred.
- Application logs recorded two SQLite write-busy warnings and eleven SQLite capacity guardrail warnings.
- Database pool `WaitCount`, `WaitDuration`, `InUse`, and `Idle` were not collected because the target sampler had no administrator metrics credential. The sampler's English `locked`/`busy` log pattern also does not count the localized write-busy warning; use the application warning count above for this run.
- No independent device-bind workload was executed, so this run does not establish bind TPS.

## Stop Conditions

Stop or mark a tier invalid when non-expected failures occur, SQLite locked/busy conflicts grow, database pool wait time rises continuously, CPU remains above 70 percent, or container memory exceeds 80 percent of its limit.

The stable capacity is the highest tier that remains below all stop conditions for its full hold period, reduced by a 30 percent operating reserve. Report the proxy limit, application rate limit, protocol/transport configuration, cache backend, SQLite settings, and host resource limits alongside every result.

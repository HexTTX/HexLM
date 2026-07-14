# Capacity Testing

HexLM capacity testing uses the real client protocol through Caddy HTTPS. The k6 suite, its environment file, generated accounts, and result data intentionally remain in the Git-local `.local/k6/` directory.

## Prerequisites

- Use an isolated server whose SQLite data may be reset.
- Enable `APP_ENV=pressure_test` only for the test container and configure an explicit client rate and burst.
- Limit any reverse-proxy exception to the fixed test-runner source IP.
- Create a dedicated application for each encryption mode. Do not place version keys, session tokens, passwords, or generated account pools in Git.
- Start the target sampler before k6. It records container CPU, memory, PIDs, SQLite lock logs and, when supplied with an administrator credential, database runtime metrics.

## Workloads

1. Registration: bootstrap once, then create unique users and devices at a constant arrival rate. Treat any 503 or business failure as an unstable write tier.
2. Authorization: pre-create a distributed session pool, then issue `/client/access/decision` at a constant arrival rate. Do not reuse a small session subset or per-session rate limits will dominate the result.
3. Online sessions: pre-create sessions in setup, ramp only their active heartbeat loops, and add initial random jitter before the first heartbeat. This measures sustained liveness rather than a synchronized cold start.

## Stop Conditions

Stop or mark a tier invalid when non-expected failures occur, SQLite locked/busy conflicts grow, database pool wait time rises continuously, CPU remains above 70 percent, or container memory exceeds 80 percent of its limit.

The stable capacity is the highest tier that remains below all stop conditions for its full hold period, reduced by a 30 percent operating reserve. Report the proxy limit, application rate limit, encryption mode, cache backend, SQLite settings, and host resource limits alongside every result.

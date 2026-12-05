<p align="center">
  <img src="frontend/public/HexLM.svg" alt="HexLM" width="128">
</p>

<p align="center">
  <b>English</b> | <a href="README.zh-CN.md">中文</a>
</p>

<h1 align="center">HexLM</h1>

<p align="center">
  <b>A self-hosted license, activation, commerce, and client-cloud platform for commercial software.</b>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/Gin-1.11-00ACD7?style=for-the-badge" alt="Gin">
  <img src="https://img.shields.io/badge/Vue-3-42B883?style=for-the-badge&logo=vue.js&logoColor=white" alt="Vue">
  <img src="https://img.shields.io/badge/Vite-7-646CFF?style=for-the-badge&logo=vite&logoColor=white" alt="Vite">
  <img src="https://img.shields.io/badge/DB-MySQL%20%7C%20PostgreSQL%20%7C%20SQLite-336791?style=for-the-badge" alt="Database">
  <img src="https://img.shields.io/badge/Docker-Ready-2496ED?style=for-the-badge&logo=docker&logoColor=white" alt="Docker">
</p>

**HexLM helps software vendors operate licensing and client services from one unified backend.** It covers software lines, end-user identities and entitlements, redeem cards, reseller distribution, order/payment workflows, version delivery, cloud functions, push messages, storage, and operational audit logs.

Run it as a full **MySQL** or **PostgreSQL** deployment for production-style environments, or as a lightweight **SQLite** deployment for single-node installations. The Vue admin console is built into the Go service for production images, so HexLM can be deployed as a compact service or container stack.

<table>
<tr><td width="210"><b>License operations</b></td><td>Manage software lines, end-user identities (account, one-card, hardware key, and third-party sign-in), calendar-based time or coin entitlements, redeem card batches, sessions, and version releases.</td></tr>
<tr><td><b>Commerce workflows</b></td><td>Operate products, orders, payment channels, refunds, promotions, reseller wholesale orders, and chain commission settlements.</td></tr>
<tr><td><b>Client-cloud services</b></td><td>Client authentication, heartbeat, entitlement checks, cloud variables, cloud functions, push messages, and data storage are served over the encrypted binary terminal protocol (<code>POST /term</code>) alongside Go/C++/C#/Python SDKs.</td></tr>
<tr><td><b>Visual admin console</b></td><td>Use the embedded Vue dashboard with role-based access control (<code>super_admin</code>, <code>admin</code>, <code>auditor</code>, <code>readonly_ops</code>), Passkey/TOTP console MFA, enterprise organization portal (<code>/org-portal</code>), MCP server (<code>/mcp</code>), audit review, and runtime monitoring.</td></tr>
<tr><td><b>Flexible deployment</b></td><td>Use Docker images, local source container builds, SQLite lightweight mode, or local Go + Vite development.</td></tr>
</table>

---

## Contents

- [Quick Start](#quick-start)
- [Documentation](#documentation)
- [Upgrade and Local Development](#upgrade-and-local-development)
- [Configuration](#configuration)
- [Public API](#public-api)
- [Admin Console](#admin-console)
- [Core Capabilities](#core-capabilities)
- [Project Structure](#project-structure)
- [License](#license)

---

## Quick Start

> For detailed deployment instructions, see [DEPLOYMENT.md](docs/DEPLOYMENT.md).

### Interactive Deployment

```bash
git clone <repository-url> hexlm
cd hexlm
bash deploy/deploy.sh
```

The interactive helper prepares or incrementally updates `.env` (preserving existing secrets on reruns), pins versioned release images, runs `dbmigrate` on upgrades, starts the selected Docker Compose stack with health-check verification, and supports `bash deploy/deploy.sh rollback`.

### Deployment Modes

| Mode | File | Use Case |
| --- | --- | --- |
| Docker image deployment | `deploy/compose/docker-compose.yml` | Recommended for servers and test environments using the prebuilt image |
| PostgreSQL Docker image deployment | `deploy/compose/docker-compose.postgres.yml` | PostgreSQL server database with Redis |
| External database deployment | `deploy/compose/docker-compose.external.yml` | Managed external MySQL/PostgreSQL and Redis |
| Local source container build | `deploy/compose/docker-compose.local.yml` | Full container verification after local source changes |
| SQLite lightweight deployment | `deploy/compose/docker-compose.sqlite.yml` | Single-node deployment without an external MySQL service |
| SQLite local source build | `deploy/compose/docker-compose.sqlite.local.yml` | Local source verification for the lightweight SQLite mode |
| Local development | `go run .` + `npm run dev` | Backend and frontend development |

### Commands

Standard image mode:

```bash
cp deploy/env/.env.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

Standard local build mode:

```bash
cp deploy/env/.env.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml up -d --build
docker compose --env-file .env -f deploy/compose/docker-compose.local.yml logs -f hexlm
```

SQLite image mode:

```bash
cp deploy/env/.env.sqlite.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.yml logs -f hexlm
```

SQLite local build mode:

```bash
cp deploy/env/.env.sqlite.example .env
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.local.yml up -d --build
docker compose --env-file .env -f deploy/compose/docker-compose.sqlite.local.yml logs -f hexlm
```

After startup:

- Admin console: `http://localhost:8080/` (redirects to `/login`)
- Health check: `http://localhost:8080/health`
- Readiness check: `http://localhost:8080/ready`

---

## Documentation

| Document | Description | Path |
| --- | --- | --- |
| [Chinese README](README.zh-CN.md) | Main Chinese project overview | `README.zh-CN.md` |
| [API Documentation](docs/API.md) | Public API categories, entry points, and response conventions | `docs/API.md` |
| [Deployment Guide](docs/DEPLOYMENT.md) | Deployment modes, startup commands, upgrade notes | `docs/DEPLOYMENT.md` |
| [Release Checklist](docs/RELEASE.md) | Release preflight command, fact sources, and manual gates | `docs/RELEASE.md` |
| [Configuration Guide](docs/CONFIGURATION.md) | Configuration files, environment variables, runtime settings | `docs/CONFIGURATION.md` |
| [Capacity Assessment](docs/CAPACITY_ASSESSMENT.md) | Eight-dimension daily capacity model and host sizing guide | `docs/CAPACITY_ASSESSMENT.md` |
| [Architecture](docs/ARCHITECTURE.md) | System modules, storage layout, admin embedding model | `docs/ARCHITECTURE.md` |
| [Troubleshooting](docs/TROUBLESHOOTING.md) | Common deployment and runtime checks | `docs/TROUBLESHOOTING.md` |
| [Contributing](docs/CONTRIBUTING.md) | Development workflow, testing, and PR expectations | `docs/CONTRIBUTING.md` |
| [Changelog](docs/CHANGELOG.md) | Release notes and notable changes | `docs/CHANGELOG.md` |

---

## Upgrade and Local Development

Upgrade an image deployment (or rerun `bash deploy/deploy.sh`, which preserves secrets, runs `dbmigrate`, and supports rollback):

```bash
# 1. Update HEXLM_IMAGE in .env to the target release tag (for example v3.8.3)
docker compose --env-file .env -f deploy/compose/docker-compose.yml pull
# 2. Apply versioned migrations before starting the new container (production disables DB_AUTO_MIGRATE)
docker compose --env-file .env -f deploy/compose/docker-compose.yml --profile migration run --rm dbmigrate
# 3. Recreate and verify the service
docker compose --env-file .env -f deploy/compose/docker-compose.yml up -d
docker compose --env-file .env -f deploy/compose/docker-compose.yml logs -f hexlm
```

Backend and embedded frontend run:

```bash
go mod download
cd frontend
npm ci
npm run build
cd ..
go run .
```

Frontend dev server:

```bash
cd frontend
npm ci
npm run dev
```

Build checks:

```bash
make release-preflight
```

Manual equivalent:

```bash
cd frontend
npm run build
npm run test -- --run --maxWorkers=1 --no-file-parallelism

cd ..
go test ./...
(cd sdk/go && go test ./...)
go test ./api -run TestReleaseFactsStayInSync -count=1
golangci-lint run --enable-only depguard ./api/...
git diff --check
```

---

## Configuration

Main configuration references:

| File | Purpose |
| --- | --- |
| `deploy/config/config.example.yaml` | Backend runtime configuration example |
| `deploy/env/.env.example` | MySQL deployment environment example |
| `deploy/env/.env.postgres.example` | PostgreSQL deployment environment example |
| `deploy/env/.env.sqlite.example` | SQLite deployment environment example |
| `deploy/env/.env.external.example` | External database and Redis environment example |
| `deploy/compose/docker-compose.yml` | Docker image + MySQL deployment |
| `deploy/compose/docker-compose.postgres.yml` | Docker image + PostgreSQL deployment |
| `deploy/compose/docker-compose.external.yml` | Docker image + external database and Redis |
| `deploy/compose/docker-compose.local.yml` | Local source build + MySQL deployment |
| `deploy/compose/docker-compose.sqlite.yml` | Docker image + SQLite deployment |
| `deploy/compose/docker-compose.sqlite.local.yml` | Local source build + SQLite deployment |

Common environment variables:

| Variable | Description |
| --- | --- |
| `BIND_HOST` | Host address used by Docker Compose port binding |
| `HEXLM_PORT` | External HTTP port used by Docker Compose |
| `HEXLM_IMAGE` | Docker image used by image-based deployments |
| `CONFIG_PATH` | Backend runtime configuration file path |
| `APP_ENV` | Runtime environment, such as `production` |
| `SERVER_HOST` | HTTP host used inside the container or process |
| `SERVER_PORT` | HTTP port used inside the container or process |
| `DB_TYPE` | Database type: `mysql`, `postgres` / `postgresql`, `sqlite`, or `auto`; names are normalized for case and surrounding whitespace |
| `DB_HOST` | MySQL or PostgreSQL host |
| `DB_PORT` | MySQL or PostgreSQL port |
| `DB_USERNAME` | MySQL or PostgreSQL application user |
| `DB_PASSWORD` | MySQL or PostgreSQL application password |
| `DB_NAME` | Database name |
| `JWT_SECRET` | Optional JWT signing secret |
| `HEXLM_SECRETS_FILE` | Server secrets file written by the installer; back it up apart from the database |

---

## Public API

HexLM exposes backend APIs for the admin console, agent portal, public shop pages, and client applications over the encrypted `/term` binary terminal protocol. Main API groups include:

| Area | Capabilities |
| --- | --- |
| Admin | Dashboard, software lines, end users, card batches, orders, payments, agents, audit logs, system settings |
| Terminal | Encrypted binary terminal protocol (`POST /term`) for authentication, heartbeat, licensing, commerce, and cloud runtime calls |
| Agent | Agent accounts, wholesale orders, customer and card batch views, commission settlements, card fetch records |
| Enterprise | Organization portal (`/org-portal`), seat pool management, shared credentials, OIDC member sign-in |
| Cloud | Cloud configuration, cloud functions, push messages, storage, telemetry |
| System | Health/readiness checks, changelog, API guide, OpenAPI metadata, MCP server (`/mcp`), runtime diagnostics |

---

## Admin Console

The admin console is built with Vue 3 and Vite, then served by the Go backend in production builds.

| Area | Capabilities |
| --- | --- |
| Dashboard | Overview, trend panels, operation status |
| Applications | Application settings, versions, shop announcements |
| End users | Identities, credentials, entitlements, sessions, holds, data export |
| Cards | Card batches, trial issuing, lookup by number, revocation |
| Market | Products, orders, payment channels, promotions |
| Agents | Reseller accounts, wholesale orders, commission settlements, audits |
| Cloud | Configuration, functions, push messages, storage |
| System | Runtime status, changelog, notifications, API docs |

---

## Core Capabilities

### Application and License Lifecycle

HexLM models each software product as a software line. A line has its own sign-in methods, billing mode, device and session policy, sign-up settings, version records, and operational switches.

### Identities, Entitlements, and Cards

Each line keeps its own end-user identities. An identity signs in with an account, a one-card number, a hardware key, or a third-party account, and holds one entitlement: calendar-based time up to a permanent tier, or a coin balance. Card numbers are never stored; only a hash is kept, and a number is shown once when issued or derived again on the buyer's order page. Free trial cards are capped per line, and paid cards come from shop orders or reseller wholesale.

### Commerce and Reseller Operations

HexLM includes products, orders, payment channels, refund handling, promotions, reseller accounts, reseller wholesale orders, and chain commission settlements.

### Cloud Runtime Services

Cloud configuration, cloud functions, push messages, and storage are managed per line from the console and accessed by client applications through the `/term` terminal protocol.

### Single-Service Deployment

The frontend can be built into static assets and embedded into the Go backend, allowing the system to be released as a compact service or container image.

---

## Project Structure

```text
HexLM/
|- main.go                     # Root server entrypoint and production embed for frontend/dist
|- Dockerfile                  # Multi-stage production image build
|- Makefile                    # Common development and build commands
|- api/                        # HTTP handlers and generated API docs
|- assets/                     # Backend runtime assets
|- cmd/                        # Standalone CLI binaries (hexlm-codesign)
|- config/                     # Configuration loading
|- database/                   # Database core, versioned migrations, and GORM models
|- deploy/                     # Deployment script, Compose files, proxy templates, and examples
|- docs/                       # Public project documentation
|- frontend/                   # Vue 3 admin, agent, enterprise, and storefront UI
|- internal/                   # Bootstrap, middleware, services, terminal protocol, MCP, and dbmigrate
|- payment/                    # Payment provider integrations
|- proto/                      # Terminal protocol Protobuf definitions
|- scripts/                    # Release notes generator and automation helpers
`- sdk/                        # Go, C++, C#, and Python client SDKs and test vectors
```

---

## License

Apache License 2.0

---

## Links

- [LINUX DO](https://linux.do/)
- [NodeSeek](https://nodeseek.com/)
- [V2EX](https://v2ex.com/)

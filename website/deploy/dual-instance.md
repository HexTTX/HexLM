---
title: 2C4G 生产 + Demo 双容器隔离部署
description: 在单台 2C4G 云主机上使用独立网络、独立目录、独立密钥、cgroup 配额、Caddy 反代、Cloudflare 源站隐藏与每 6 小时自动重置机制，安全并存生产实例与公开 Demo 沙箱。
---

# 2C4G 同机生产 + 公开 Demo 双容器隔离部署指南

在成本敏感的独立软件团队或开源项目官网场景中，经常需要在同一台 **2C4G** 服务器上同时运行：

- **生产授权实例**（例如 `lm.hexlm.org`）—— 面向真实付费终端与后台运维，要求高稳定、低延迟、密钥绝对隔离；
- **公开在线 Demo 沙箱**（例如 `demo.hexlm.org`）—— 面向访客自由试用后台与商城，随时可能遭遇扫描、暴力点击或脏数据污染。

本指南给出经过隔离边界加固的双容器部署方案，确保**公开 Demo 的流量洪峰、内存增长、脏数据或潜在误操作绝不影响同机生产授权实例**。

## 隔离拓扑与资源预算（2C4G 宿主机）

```text
Internet ──► Cloudflare (Proxy / WAF / 源站隐藏)
                    │  (仅放行 Cloudflare IP / Authenticated Origin Pulls → :443)
                    ▼
          Host Caddy (:443, keepalive 180s, 独立域限流桶)
           ├── lm.hexlm.org   ──► 127.0.0.1:18080 ──► [hexlm-prod] (net: hexlm-prod-net)
           │                                          └─ /srv/hexlm-prod/{runtime,secrets}
           │
           └── demo.hexlm.org ──► 127.0.0.1:18081 ──► [hexlm-demo] (net: hexlm-demo-net, internal)
                                                      └─ /srv/hexlm-demo/{runtime,secrets}
                                                      └─ systemd timer 每 6 小时从只读黄金库重置
```

### 2C4G 宿主机资源切分建议

| 组件 | 内存上限 (`mem_limit`) | Go GC 软上限 (`GOMEMLIMIT`) | CPU 配额 | Argon2 池 / 限流桶 | 说明 |
| --- | ---: | ---: | ---: | --- | --- |
| **生产实例 (`hexlm-prod`)** | `2048m` | `1750MiB` | `1.5` 核（保留余量） | `4` / `65536` | 承接真实终端授权与业务后台，优先保障内存与 CPU |
| **Demo 实例 (`hexlm-demo`)** | `512m` | `400MiB` | `0.5` 核（硬顶） | `2` / `8192` | `pids_limit: 128`，遇突发压力只触发自身 OOM/限流 |
| **宿主机 Caddy + OS + Page Cache** | 剩余 ~1.4 GB | — | 共享 | 独立域限流 | 建议额外配置 `2 GB Swap` 作为极端峰值缓冲 |

## 1. 创建严格隔离的目录与权限

生产与 Demo 绝不共享目录、Docker Volume、`.env` 或任何密钥文件：

```bash
sudo mkdir -p /srv/hexlm-prod/{runtime,secrets,backups}
sudo mkdir -p /srv/hexlm-demo/{runtime,secrets,golden}

# 严格收窄密钥目录权限（容器内运行用户按镜像 UID 对齐）
sudo chmod 700 /srv/hexlm-prod/secrets /srv/hexlm-demo/secrets
```

分别为生产与 Demo 生成**完全独立**的随机 `JWT_SECRET`（绝不复用）：

```bash
# 生产环境独立 .env
cat <<EOF | sudo tee /srv/hexlm-prod/.env >/dev/null
HEXLM_IMAGE=ghcr.io/hexttx/hexlm:v3.8.3
JWT_SECRET=$(openssl rand -base64 32)
APP_PUBLIC_BASE_URL=https://lm.hexlm.org
EOF

# Demo 环境独立 .env
cat <<EOF | sudo tee /srv/hexlm-demo/.env >/dev/null
HEXLM_IMAGE=ghcr.io/hexttx/hexlm:v3.8.3
JWT_SECRET=$(openssl rand -base64 32)
APP_PUBLIC_BASE_URL=https://demo.hexlm.org
EOF

sudo chmod 600 /srv/hexlm-prod/.env /srv/hexlm-demo/.env
```

## 2. 双独立 Compose 编排与网络隔离

### 生产实例 `/srv/hexlm-prod/docker-compose.yml`

```yaml
name: hexlm-prod

networks:
  hexlm-prod-net:
    driver: bridge

services:
  hexlm-prod:
    image: ${HEXLM_IMAGE}
    container_name: hexlm-prod
    restart: unless-stopped
    stop_grace_period: 35s
    mem_limit: 2048m
    cpus: "1.5"
    pids_limit: 256
    security_opt:
      - no-new-privileges:true
    networks:
      - hexlm-prod-net
    ports:
      - "127.0.0.1:18080:8080"
    env_file:
      - ./.env
    environment:
      CONFIG_PATH: /app/runtime/config.yaml
      GIN_MODE: release
      APP_ENV: production
      SERVER_HOST: 0.0.0.0
      SERVER_PORT: 8080
      SERVER_PROXY_MODE: caddy
      SERVER_TRUSTED_PROXIES: 127.0.0.1,::1
      DB_TYPE: sqlite
      DB_PATH: data/hexlm.db
      DB_AUTO_MIGRATE: "false"
      DB_AUTO_SEED: "false"
      GOMEMLIMIT: 1750MiB
      ADMISSION_ARGON2_POOL: "4"
      RATE_LIMIT_MEMORY_MAX_ENTRIES: "65536"
      QUEUE_WORKERS: "2"
      HEXLM_SECRETS_FILE: /app/secrets/hexlm-secrets.json
    volumes:
      - /srv/hexlm-prod/runtime:/app/runtime
      - /srv/hexlm-prod/secrets:/app/secrets
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"
```

### 公开 Demo 实例 `/srv/hexlm-demo/docker-compose.yml`

关键加固点：
- **`internal: true` 隔离网**：Demo 容器处于无默认外网路由的隔离网络，**从网络层彻底阻断真实发信（SMTP/短信）、真实支付外呼、云函数出站调用、Webhook 外发与 SSRF**，同时仍可通过端口映射由本机 Caddy 访问！
- **更严 cgroup 配额**：`mem_limit: 512m`、`cpus: "0.5"`、`pids_limit: 128`、`read_only: true`（仅放行 `/app/runtime`、`/app/secrets` 与 `/tmp`）。

```yaml
name: hexlm-demo

networks:
  # internal: true 彻底切断容器主动出站网络（防真实发信、支付外呼、云函数出站与 SSRF）
  hexlm-demo-net:
    driver: bridge
    internal: true
  # 仅用于宿主机 127.0.0.1 端口发布（若宿主机 Docker 版本在 internal 网络下不支持端口发布，
  # 请改用默认 bridge 并通过宿主机 DOCKER-USER iptables 规则禁止 hexlm-demo-net 发起公网出站）
  hexlm-demo-ingress:
    driver: bridge

services:
  hexlm-demo:
    image: ${HEXLM_IMAGE}
    container_name: hexlm-demo
    restart: unless-stopped
    stop_grace_period: 20s
    mem_limit: 512m
    cpus: "0.5"
    pids_limit: 128
    read_only: true
    tmpfs:
      - /tmp:size=32m,noexec,nosuid
    security_opt:
      - no-new-privileges:true
    networks:
      - hexlm-demo-ingress
    ports:
      - "127.0.0.1:18081:8080"
    env_file:
      - ./.env
    environment:
      CONFIG_PATH: /app/runtime/config.yaml
      GIN_MODE: release
      APP_ENV: production
      SERVER_HOST: 0.0.0.0
      SERVER_PORT: 8080
      SERVER_PROXY_MODE: caddy
      SERVER_TRUSTED_PROXIES: 127.0.0.1,::1
      DB_TYPE: sqlite
      DB_PATH: data/hexlm.db
      DB_AUTO_MIGRATE: "false"
      DB_AUTO_SEED: "false"
      GOMEMLIMIT: 400MiB
      ADMISSION_ARGON2_POOL: "2"
      RATE_LIMIT_MEMORY_MAX_ENTRIES: "8192"
      QUEUE_WORKERS: "1"
      HEXLM_SECRETS_FILE: /app/secrets/hexlm-secrets.json
    volumes:
      - /srv/hexlm-demo/runtime:/app/runtime
      - /srv/hexlm-demo/secrets:/app/secrets
    logging:
      driver: json-file
      options:
        max-size: "5m"
        max-file: "2"
```

::: warning 出站阻断核验（DOCKER-USER）
因为 Docker 映射 `127.0.0.1:18081:8080` 需要附挂非 `internal` 的 bridge 网络，请务必在宿主机防火墙 `DOCKER-USER` 链为 `hexlm-demo-ingress` 子网（例如固定 `172.30.20.0/24`）添加出站丢弃规则（仅允许已建立的回包 `ESTABLISHED,RELATED`），即可在保留 `127.0.0.1:18081` 反代入口的同时，100% 阻断 Demo 容器发起任何出站 TCP/UDP 请求：

```bash
# 示例：为 hexlm-demo-ingress 指定固定网段 172.30.20.0/24 后执行
sudo iptables -I DOCKER-USER -s 172.30.20.0/24 -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
sudo iptables -I DOCKER-USER 2 -s 172.30.20.0/24 -j DROP
```
:::

## 3. Caddy 双域名反代与 Demo 边缘防护

Caddy 同时承载生产域名与 Demo 域名，各自拥有独立的限流桶；Demo 站点额外在边缘层拦截改密、MFA 绑定、删除管理员与新建 Webhook 等高破坏性请求，避免访客锁死共享演示账号：

```text
# 生产实例：lm.hexlm.org
lm.hexlm.org {
    # 推荐配合 Cloudflare Origin Certificate 或 Authenticated Origin Pulls
    # tls /etc/caddy/certs/origin.pem /etc/caddy/certs/origin.key

    rate_limit {
        zone prod_public_api {
            match {
                path /auth/* /api/install/* /api/oauth/callback/* /api/store/* /api/order/* /store/* /order/* /pay/back/* /term /api/xfer/* /pay/notify/* /ping /health /ready
            }
            key {http.request.header.CF-Connecting-IP}
            events 20
            window 1s
        }
    }

    @compressible not path /api/order/*
    encode @compressible zstd gzip

    reverse_proxy 127.0.0.1:18080 {
        header_up X-Forwarded-For {http.request.header.CF-Connecting-IP}
        transport http {
            # 高于默认 120s 心跳周期，保持长连接复用
            keepalive 180s
        }
    }
}

# 公开沙箱：demo.hexlm.org
demo.hexlm.org {
    # 边缘拦截 Demo 禁止动作：保护共享演示账号不被篡改密码或绑死 MFA
    @demo_blocked {
        method POST PUT PATCH DELETE
        path /auth/me/password* /auth/me/mfa/* /api/v1/system/accounts* /api/v1/system/merchant-configs* /api/v1/system/webhooks*
    }
    respond @demo_blocked `{"code":403,"message":"演示环境已禁用修改演示管理员凭据与外发通道，每 6 小时自动重置"}` 403 {
        header Content-Type "application/json; charset=utf-8"
    }

    rate_limit {
        zone demo_strict_limit {
            match {
                path /*
            }
            key {http.request.header.CF-Connecting-IP}
            events 10
            window 1s
        }
    }

    @compressible not path /api/order/*
    encode @compressible zstd gzip

    reverse_proxy 127.0.0.1:18081 {
        header_up X-Forwarded-For {http.request.header.CF-Connecting-IP}
        transport http {
            keepalive 180s
        }
    }
}
```

::: tip 关于 Cloudflare 源站隐藏与直连选择
- **源站隐藏**：在云防火墙 / 安全组中**仅允许 Cloudflare 官方回源 IP 段访问 443 端口**，关闭 80、18080、18081 的公网入站；开启 Cloudflare **Full (Strict)** TLS 与 **Authenticated Origin Pulls（mTLS 客户端证书验证）**，防止攻击者绕过 Cloudflare 扫 IP 直打源站。
- **反代信任头**：仅当防火墙严格锁定只收 Cloudflare IP 时，才可将 `CF-Connecting-IP` 透传给后端 `X-Forwarded-For`。
- **终端 TLS Pinning 提示**：若客户端在生产环境启用了 `CertPins` 严格证书锁定，请锁定 Cloudflare 边缘证书链的中级 CA 或为 `/term` 单独配置直连证书，避免边缘叶证书自动轮换触发 `ErrCertPinMismatch`。
:::

## 4. 制作黄金镜像快照与每 6 小时自动重置 Demo

### 制作 Demo 黄金快照（一次性）

1. 启动 `hexlm-demo`，通过安装向导创建公开演示管理员账号，并执行内置种子数据命令注入完整演示软件线、版本、卡批次与订单：

```bash
docker compose -f /srv/hexlm-demo/docker-compose.yml exec \
  -e HEXLM_DEMO_AGENT_PASSWORD="DemoAgent#ChangeMe" \
  hexlm-demo /app/hexlm -seed-demo
```

2. 停止 Demo 容器，将初始化干净的 `runtime/` 与 `secrets/` 复制为只读黄金快照：

```bash
docker compose -f /srv/hexlm-demo/docker-compose.yml stop hexlm-demo
sudo cp -a /srv/hexlm-demo/runtime /srv/hexlm-demo/golden/runtime
sudo cp -a /srv/hexlm-demo/secrets /srv/hexlm-demo/golden/secrets
sudo chmod -R a-w /srv/hexlm-demo/golden
docker compose -f /srv/hexlm-demo/docker-compose.yml start hexlm-demo
```

### 每 6 小时自动重置脚本与 systemd Timer

创建 `/usr/local/sbin/reset-hexlm-demo.sh`：

```bash
#!/usr/bin/env bash
set -euo pipefail

DEMO_DIR="/srv/hexlm-demo"
COMPOSE_FILE="${DEMO_DIR}/docker-compose.yml"

docker compose -f "${COMPOSE_FILE}" stop hexlm-demo

# 清空运行态脏数据并从只读黄金快照还原（含 SQLite 数据库与配置）
rm -rf "${DEMO_DIR}/runtime"
cp -a "${DEMO_DIR}/golden/runtime" "${DEMO_DIR}/runtime"
chmod -R u+w "${DEMO_DIR}/runtime"

docker compose -f "${COMPOSE_FILE}" up -d hexlm-demo

# 探活等待就绪
for i in $(seq 1 20); do
  if curl -fsS http://127.0.0.1:18081/ready >/dev/null 2>&1; then
    echo "[reset-hexlm-demo] reset completed and ready"
    exit 0
  fi
  sleep 1
done

echo "[reset-hexlm-demo] warning: container did not pass /ready within 20s" >&2
exit 1
```

通过 `systemd` timer 按 `00:00 / 06:00 / 12:00 / 18:00` 定时重置：

```ini
# /etc/systemd/system/hexlm-demo-reset.service
[Unit]
Description=Reset HexLM Public Demo Sandbox from Golden Snapshot
After=docker.service

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/reset-hexlm-demo.sh
```

```ini
# /etc/systemd/system/hexlm-demo-reset.timer
[Unit]
Description=Run HexLM Demo Reset every 6 hours

[Timer]
OnCalendar=00/6:00:00
Persistent=true

[Install]
WantedBy=timers.target
```

启用定时任务：

```bash
sudo chmod +x /usr/local/sbin/reset-hexlm-demo.sh
sudo systemctl daemon-reload
sudo systemctl enable --now hexlm-demo-reset.timer
sudo systemctl list-timers hexlm-demo-reset.timer
```

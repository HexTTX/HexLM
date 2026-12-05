# syntax=docker/dockerfile:1.7

FROM --platform=$BUILDPLATFORM node:24-bookworm AS frontend
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm AS builder
ARG TARGETARCH
# Optional Go build flags (for example `-p=1` on memory-constrained CI runners).
ARG GOFLAGS=""
WORKDIR /src
COPY go.mod go.sum ./
COPY sdk/go/go.mod sdk/go/go.sum ./sdk/go/
RUN go mod download
COPY . .
COPY --from=frontend /src/frontend/dist/ ./frontend/dist/
ADD --checksum=sha256:8e31bbdccb5bf21028af10592d4312ec975da0bffa108c0c5d862a12190f9ad3 \
	https://raw.githubusercontent.com/lionsoul2014/ip2region/268430d02355c190558c7f3dde77a9092a2eb5e1/data/ip2region_v4.xdb \
	assets/ip2region.xdb
ADD --checksum=sha256:939f6b46bd2b8bec3cf7c5ceb8ba782266ae9b1f35b5ba7916700dec0b7506ed \
	https://raw.githubusercontent.com/lionsoul2014/ip2region/268430d02355c190558c7f3dde77a9092a2eb5e1/data/ip2region_v6.xdb \
	assets/ip2region_v6.xdb
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} \
	go build -trimpath -ldflags="-s -w" -o /out/hexlm . \
	&& CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} \
	go build -trimpath -ldflags="-s -w" -o /out/dbmigrate ./internal/tools/dbmigrate

FROM alpine:3.22 AS runtime
# Alpine 3.22 drops superseded package revisions from APKINDEX, so rolling CA
# and timezone packages cannot stay pinned without breaking future builds.
# hadolint ignore=DL3018
RUN apk add --no-cache ca-certificates tzdata \
	&& addgroup -S -g 10001 hexlm \
	&& adduser -S -u 10001 -G hexlm -h /app hexlm

WORKDIR /app
COPY --from=builder /out/hexlm /app/hexlm
COPY --from=builder /out/dbmigrate /app/dbmigrate
COPY --from=builder /src/assets /app/assets
COPY deploy/config/config.example.yaml /app/config.example.yaml
RUN mkdir -p /app/runtime/data /app/runtime/logs /app/runtime/uploads /app/runtime/downloads /app/secrets \
	&& chown -R hexlm:hexlm /app \
	&& chmod 700 /app/secrets

USER 10001:10001
EXPOSE 8080
# HEXLM_SECRETS_FILE is a mount path, not an embedded credential value.
# hadolint ignore=DL3064
ENV GIN_MODE=release \
	APP_ENV=production \
	CONFIG_PATH=/app/runtime/config.yaml \
	HEXLM_SECRETS_FILE=/app/secrets/hexlm-secrets.json \
	ASSET_DIR=/app/assets \
	SERVER_HOST=0.0.0.0 \
	SERVER_PORT=8080
# The secrets live on their own volume so a runtime backup never carries them.
VOLUME ["/app/runtime", "/app/secrets"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
	CMD ["sh", "-c", "wget -qO- \"http://127.0.0.1:${SERVER_PORT:-8080}/health\" >/dev/null 2>&1 || exit 1"]
ENTRYPOINT ["/app/hexlm"]

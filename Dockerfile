# syntax=docker/dockerfile:1.7

FROM --platform=$BUILDPLATFORM node:24-bookworm AS frontend
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.25.12-bookworm AS builder
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/frontend/dist/ ./frontend/dist/
ADD --checksum=sha256:cabf0493883e94015da95ce9ef22b514d9494eb47f66b22942c7710c5d6720be \
	https://raw.githubusercontent.com/lionsoul2014/ip2region/82a73fa60d8c/data/ip2region_v4.xdb \
	assets/ip2region.xdb
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags="-s -w" -o /out/hexlm . \
	&& CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags="-s -w" -o /out/dbmigrate ./internal/tools/dbmigrate

FROM alpine:3.22 AS runtime
RUN apk add --no-cache ca-certificates=20260611-r0 tzdata=2026c-r0 \
	&& addgroup -S hexlm \
	&& adduser -S -G hexlm -h /app hexlm

WORKDIR /app
COPY --from=builder /out/hexlm /app/hexlm
COPY --from=builder /out/dbmigrate /app/dbmigrate
COPY --from=builder /src/assets /app/assets
COPY deploy/config/config.example.yaml /app/config.example.yaml
RUN mkdir -p /app/runtime/data /app/runtime/logs /app/runtime/uploads /app/runtime/downloads \
	&& chown -R hexlm:hexlm /app

USER hexlm
EXPOSE 8080
ENV GIN_MODE=release \
	APP_ENV=production \
	CONFIG_PATH=/app/runtime/config.yaml \
	ASSET_DIR=/app/assets \
	SERVER_HOST=0.0.0.0 \
	SERVER_PORT=8080
VOLUME ["/app/runtime"]
ENTRYPOINT ["/app/hexlm"]

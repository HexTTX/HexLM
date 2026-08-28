# syntax=docker/dockerfile:1.7

FROM --platform=$BUILDPLATFORM node:24-bookworm AS frontend
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.25.13-bookworm AS builder
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/frontend/dist/ ./frontend/dist/
ADD --checksum=sha256:7ae88a996f8b464b68813609fe725f687bf484f5b1480c39f0f3eeb1c6c597be \
	https://raw.githubusercontent.com/lionsoul2014/ip2region/5a401aaebbe26b80cf0702bcc1934f1a556c9cf7/data/ip2region_v4.xdb \
	assets/ip2region.xdb
ADD --checksum=sha256:5b93da35ac28bc316dccc54a758381f7a874ae0461dd51ff5df5e34815586f11 \
	https://raw.githubusercontent.com/lionsoul2014/ip2region/5a401aaebbe26b80cf0702bcc1934f1a556c9cf7/data/ip2region_v6.xdb \
	assets/ip2region_v6.xdb
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} \
	go build -trimpath -ldflags="-s -w" -o /out/hexlm . \
	&& CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} \
	go build -trimpath -ldflags="-s -w" -o /out/dbmigrate ./internal/tools/dbmigrate

FROM alpine:3.22 AS runtime
RUN apk add --no-cache ca-certificates=20260611-r0 tzdata=2026c-r0 \
	&& addgroup -S -g 10001 hexlm \
	&& adduser -S -u 10001 -G hexlm -h /app hexlm

WORKDIR /app
COPY --from=builder /out/hexlm /app/hexlm
COPY --from=builder /out/dbmigrate /app/dbmigrate
COPY --from=builder /src/assets /app/assets
COPY deploy/config/config.example.yaml /app/config.example.yaml
RUN mkdir -p /app/runtime/data /app/runtime/logs /app/runtime/uploads /app/runtime/downloads \
	&& chown -R hexlm:hexlm /app

USER 10001:10001
EXPOSE 8080
ENV GIN_MODE=release \
	APP_ENV=production \
	CONFIG_PATH=/app/runtime/config.yaml \
	ASSET_DIR=/app/assets \
	SERVER_HOST=0.0.0.0 \
	SERVER_PORT=8080
VOLUME ["/app/runtime"]
ENTRYPOINT ["/app/hexlm"]

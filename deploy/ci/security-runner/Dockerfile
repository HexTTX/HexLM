FROM docker:29.6.1-cli AS docker-cli

FROM debian:bookworm-slim AS sonar-scanner

ARG SONAR_SCANNER_VERSION=8.0.1.6346

# Debian bookworm drops superseded package versions from apt indexes; keep apt packages unpinned.
# hadolint ignore=DL3008
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl unzip \
    && curl -fsSL "https://binaries.sonarsource.com/Distribution/sonar-scanner-cli/sonar-scanner-cli-${SONAR_SCANNER_VERSION}-linux-x64.zip" -o /tmp/sonar-scanner.zip \
    && unzip -q /tmp/sonar-scanner.zip -d /opt \
    && mv "/opt/sonar-scanner-${SONAR_SCANNER_VERSION}-linux-x64" /opt/sonar-scanner \
    && rm -rf /tmp/sonar-scanner.zip /var/lib/apt/lists/*

FROM golang:1.27.4-bookworm

ARG NODE_VERSION=24.11.0
ARG TEA_VERSION=0.14.2

COPY --from=docker-cli /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker-cli /usr/local/libexec/docker/cli-plugins/docker-buildx /usr/local/lib/docker/cli-plugins/docker-buildx
COPY --from=sonar-scanner /opt/sonar-scanner /opt/sonar-scanner

ENV SONAR_SCANNER_HOME=/opt/sonar-scanner
ENV PATH=/opt/sonar-scanner/bin:${PATH}
SHELL ["/bin/bash", "-o", "pipefail", "-c"]

# Debian apt packages roll with security updates; `ssh -V` verifies openssh-client installation.
# hadolint ignore=DL3008,DL3001
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl git make openssh-client xz-utils zip \
    && rm -rf /var/lib/apt/lists/* \
    && curl -fsSL "https://gitea.com/gitea/tea/releases/download/v${TEA_VERSION}/tea-${TEA_VERSION}-linux-amd64.xz" -o /tmp/tea.xz \
    && xz -d /tmp/tea.xz \
    && install -m 0755 /tmp/tea /usr/local/bin/tea \
    && rm /tmp/tea \
    && curl -fsSLO "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-x64.tar.xz" \
    && tar -xJf "node-v${NODE_VERSION}-linux-x64.tar.xz" -C /usr/local --strip-components=1 \
    && rm "node-v${NODE_VERSION}-linux-x64.tar.xz" \
    && node --version \
    && npm --version \
    && GOBIN=/usr/local/bin go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2 \
    && GOBIN=/usr/local/bin go install github.com/securego/gosec/v2/cmd/gosec@v2.28.0 \
    && GOBIN=/usr/local/bin go install golang.org/x/vuln/cmd/govulncheck@v1.6.0 \
    && rm -rf /go/pkg/mod /root/.cache/go-build \
    && curl -fsSL https://raw.githubusercontent.com/aquasecurity/trivy/main/contrib/install.sh | sh -s -- -b /usr/local/bin v0.72.0 \
    && curl -fsSL https://github.com/hadolint/hadolint/releases/download/v2.14.0/hadolint-Linux-x86_64 -o /usr/local/bin/hadolint \
    && chmod 0755 /usr/local/bin/hadolint \
    && curl -fsSL https://github.com/gitleaks/gitleaks/releases/download/v8.30.1/gitleaks_8.30.1_linux_x64.tar.gz -o /tmp/gitleaks.tar.gz \
    && tar -xzf /tmp/gitleaks.tar.gz -C /usr/local/bin gitleaks \
    && rm /tmp/gitleaks.tar.gz \
    && npm install --global vue-tsc@3.3.7 typescript@5.9.3 \
    && npm cache clean --force \
    && docker --version \
    && docker buildx version \
    && tea --version \
    && golangci-lint version \
    && gosec --version \
    && govulncheck -version \
    && vue-tsc --version \
    && trivy --version \
    && hadolint --version \
    && gitleaks version \
    && sonar-scanner --version \
    && ssh -V

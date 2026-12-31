FROM golang:1.26.12-trixie AS go
FROM node:26.15.1-trixie-slim AS node

FROM debian:trixie-slim

ARG TARGETARCH
ARG PNPM_VERSION=12.31.0
ARG GOLANGCI_LINT_VERSION=2.16.0

RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl gcc git libatomic1 libc6-dev make \
 && rm -rf /var/lib/apt/lists/*

COPY --from=go /usr/local/go /usr/local/go
ENV GOPATH=/go PATH=/go/bin:/usr/local/go/bin:$PATH

COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules /usr/local/lib/node_modules
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
 && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx \
 && npm install -g --allow-scripts=pnpm "pnpm@${PNPM_VERSION}" \
 && npm cache clean --force

# TARGETARCH は BuildKit でしか入らないので、ないときは dpkg から取る
RUN set -eu; \
    arch="${TARGETARCH:-$(dpkg --print-architecture)}"; \
    name="golangci-lint-${GOLANGCI_LINT_VERSION}-linux-${arch}"; \
    base="https://github.com/golangci/golangci-lint/releases/download/v${GOLANGCI_LINT_VERSION}"; \
    cd /tmp; \
    curl -fsSLO "${base}/${name}.tar.gz"; \
    curl -fsSL "${base}/golangci-lint-${GOLANGCI_LINT_VERSION}-checksums.txt" | grep " ${name}.tar.gz\$" | sha256sum -c -; \
    tar -xzf "${name}.tar.gz"; \
    mv "${name}/golangci-lint" /usr/local/bin/; \
    rm -rf /tmp/golangci-lint-*

WORKDIR /workspace

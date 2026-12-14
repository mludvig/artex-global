# syntax=docker/dockerfile:1
#
# One file, two ways to produce the image:
#
#   --target release (the default, last stage) — runtime-only image, nothing is compiled inside it: it installs
#     only common tools and adds a **precompiled Linux single binary**. The binary is cross-compiled by the CI
#     binaries job (pure Go, no QEMU) and placed, per target architecture, at dist/<TARGETARCH>/artex in the
#     build context. This way a multi-arch build only has to emulate the apt layer for arm64, and the Next/Go
#     compilation is no longer emulated, which is much faster. The release workflow uses this stage.
#
#   --target local — compiles the frontend and the Go binary inside the build, so `docker compose build artex`
#     picks up source changes instead of repackaging a stale dist/<arch>/artex. docker-compose.override.yml
#     selects it. BuildKit cache mounts keep the npm cache, the Go module cache and the Go build cache between
#     builds, so a rebuild after a small source change recompiles only the affected packages. They live in the
#     local builder cache (not in a volume and not in any image layer); `docker builder prune` clears them.
#
# To build the release image manually on a local machine, prepare the binary yourself first:
#   cd web && npm run build:static && cd ..
#   mkdir -p server/webui/dist && cp -r web/out server/webui/dist
#   CGO_ENABLED=0 GOARCH=amd64 go build -tags embedui -o dist/amd64/artex ./cmd/artex
#   docker build -t artex:local .
# Or let the local stage do all of that: docker compose build artex (see docker-compose.override.yml).

# ── runtime: everything except the binary, shared by both flavours ─────────────
FROM python:3.12-slim-bookworm AS runtime
# Common tools: ripgrep / curl / vim plus a set of tools often used for recon (add or remove as needed).
# Node 20.x is installed from NodeSource: bookworm's default apt nodejs is 18, and Playwright requires >=20.
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates ripgrep curl wget vim git jq unzip \
      dnsutils iputils-ping netcat-openbsd inetutils-telnet whois nmap \
    && curl -fsSL https://deb.nodesource.com/setup_20.x | bash - \
    && apt-get install -y --no-install-recommends nodejs \
    && rm -rf /var/lib/apt/lists/*
# Preinstall the Playwright MCP and CLI globally (so npx does not download them over the network at runtime).
# @playwright/mcp: the browser MCP runs directly with `npx @playwright/mcp` (installed globally, no -y/@latest needed).
# @playwright/cli: provides playwright-cli; after installing, --help checks that it runs.
# Then install playwright (provides browser management) and preinstall chromium and its system dependencies with --with-deps.
# This way the MCP/CLI in the container is usable right from the first start, without downloading a browser over the network.
RUN npm install -g @playwright/mcp@latest @playwright/cli@latest playwright@latest \
    && playwright-cli --help \
    && playwright install --with-deps chromium \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
# Supervisor start script: after the process exits it decides from the exit code whether to restart it; the UI's one-click update completes the swap through this script.
# The script also forwards SIGTERM to artex: docker stop sends the signal only to PID 1, so
# without forwarding, artex never gets the signal, cannot shut down gracefully, and is force-killed with SIGKILL after 10 seconds.
COPY start.sh /app/start.sh
RUN chmod +x /app/start.sh
COPY skills/ /app/skills/
# Persistence point for data/ (SQLite + jwt.key)
VOLUME ["/app/data"]
EXPOSE 8787 8788
ENTRYPOINT ["/app/start.sh"]
CMD ["-addr", ":8787", "-proxy", ":8788"]

# ── local: build the static frontend and the single binary from source ─────────
# Node 22 matches CI (.github/workflows/release.yml) and web/package.json engines expectations.
FROM node:22-bookworm-slim AS web
ENV NEXT_TELEMETRY_DISABLED=1
WORKDIR /src/web
# Dependencies first: editing frontend sources then reuses this layer and only reruns `next build`.
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY web/ ./
RUN npm run build:static

FROM golang:1.26.3-bookworm AS gobuild
WORKDIR /src
# go.mod/go.sum first so the module cache mount only has to fetch what actually changed.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
# The frontend is compiled in with `-tags embedui`, which embeds server/webui/dist (see server/webui_embed.go).
COPY --from=web /src/web/out/ ./server/webui/dist/
# Defaults to "dev", which selfupdate.CompareVersions treats as non-comparable: the UI's one-click update
# then refuses to replace a locally built binary with a downloaded release. Pass a release version to enable it.
ARG ARTEX_VERSION=dev
# /root/.cache/go-build holds the compiled package objects — this is what makes a rebuild after a small
# source change take seconds instead of recompiling the whole dependency tree from scratch.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build \
      -tags embedui \
      -trimpath \
      -ldflags "-s -w -buildid= -X main.version=${ARTEX_VERSION}" \
      -o /out/artex \
      ./cmd/artex

FROM runtime AS local
COPY --from=gobuild /out/artex /app/artex
RUN chmod +x /app/artex

# ── release (default target): the precompiled binary for this architecture ─────
FROM runtime AS release
ARG TARGETARCH
# dist/amd64/artex or dist/arm64/artex, cross-compiled outside the image (CI binaries job).
COPY dist/${TARGETARCH}/artex /app/artex
RUN chmod +x /app/artex

#!/usr/bin/env bash
# ARTEX update script: ① Docker update (pull the new image and recreate)  ② local compile update (rebuild the binary)
# Paired with install.sh: install handles the first installation, update handles upgrading to a new version.
# There is no need to run DB migrations yourself. artex re-runs schema.sql idempotently on every start (including ADD COLUMN/CREATE
# INDEX IF NOT EXISTS), so "a restart is the migration". Data (the pgdata volume, ./data, ./skills) is not affected.
set -euo pipefail
cd "$(cd "$(dirname "$0")" && pwd)"

info(){ printf '\033[36m[*]\033[0m %s\n' "$*"; }
ok(){   printf '\033[32m[+]\033[0m %s\n' "$*"; }
warn(){ printf '\033[33m[!]\033[0m %s\n' "$*"; }
die(){  printf '\033[31m[x]\033[0m %s\n' "$*" >&2; exit 1; }
ask(){  local p="$1" d="${2:-}" a; read -rp "$p${d:+ [$d]}: " a; echo "${a:-$d}"; }

# ── Optional: sync the repository to the latest code (this updates the compose file, scripts and local build sources) ───────
sync_repo(){
  [ -d .git ] && command -v git >/dev/null 2>&1 || { warn "not a git working copy; skipping git pull"; return; }
  [ "$(ask 'Pull the latest code (git pull --ff-only)? (y/n)' y)" = y ] || return
  if ! git pull --ff-only; then
    warn "git pull could not fast-forward (there are local changes or the branch has diverged). Resolve it yourself and try again; this run continues with the current code"
  fi
}

# ── ① Docker update ─────────────────────────────────
update_docker(){
  command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1 \
    || die "docker / docker compose not found. Install and deploy with ./install.sh first"
  [ -f .env ] || die ".env not found. Complete the first deployment with ./install.sh first"

  # Optional: upgrade to a specific version tag (if left empty, ARTEX_TAG from .env is used; the default is latest)
  local tag; tag="$(ask 'Target image tag (press Enter to use .env / latest)' '')"
  if [ -n "$tag" ]; then
    if grep -q '^ARTEX_TAG=' .env; then
      sed -i.bak "s|^ARTEX_TAG=.*|ARTEX_TAG=${tag}|" .env && rm -f .env.bak
    else
      printf '\nARTEX_TAG=%s\n' "$tag" >> .env
    fi
    ok "Set ARTEX_TAG to ${tag}"
  fi

  # Only artex is touched. postgres is pinned to 16-alpine, so there is no need to upgrade it along (pulling it wastes bandwidth,
  # and a major version change would risk compatibility). artex declares depends_on postgres, so running up with the service
  # name starts pg automatically if it is not running, and leaves it as is, without recreating it, if it already is.
  info "Pulling the new image (artex only)…"
  if ! docker compose pull artex; then
    warn "Could not pull the ghcr.io/jiwoochris/artex-global image (check that the given tag is a published release tag and that the network works)"
    die "Image update failed. You can also update with \"2) Local update (recompile with go)\""
  fi
  info "Recreating and starting (artex migrates the schema automatically on restart)…"
  docker compose up -d artex
  ok "Update complete → http://localhost:8787"
  info "View logs: docker compose logs -f artex"
  info "Clean up old images (optional): docker image prune -f"
}

# ── ② local compile update ──────────────────────────────
update_local(){
  command -v go >/dev/null 2>&1 || die "Go not found (>=1.26 required): https://go.dev/dl/"
  [ -f config.json ] || warn "config.json not found. For a first deployment, use ./install.sh"
  ok "Go: $(go version)"

  if command -v npm >/dev/null 2>&1; then
    info "Rebuilding the static frontend…"
    ( cd web && npm ci && npm run build:static )
    rm -rf server/webui/dist && cp -r web/out server/webui/dist
    info "Recompiling the single binary with the embedded frontend…"
    CGO_ENABLED=0 go build -tags embedui -trimpath -o artex ./cmd/artex
  else
    warn "npm not found. Compiling the backend only, without the embedded frontend (the frontend must be run separately with npm run dev)"
    CGO_ENABLED=0 go build -o artex ./cmd/artex
  fi
  ok "Compiled → ./artex"
  warn "Restart the running artex process to apply the changes (the schema is migrated automatically on restart)"
}

echo "=============================="
echo "  ARTEX update"
echo "  1) Docker update (pull the new image and recreate)"
echo "  2) Local update (recompile with go)"
echo "=============================="
case "$(ask 'Choice' 1)" in
  1) sync_repo; update_docker ;;
  2) sync_repo; update_local ;;
  *) die "invalid choice" ;;
esac

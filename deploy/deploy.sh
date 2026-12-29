#!/usr/bin/env bash
# Build on dev machine, rsync to VPS, restart API, check health.
# Usage: deploy/deploy.sh            (code only; never runs migrations)
set -euo pipefail
HOST="${EVN_HOST:-alvenix@14.225.83.14}"
APP=/srv/alvenix-evn
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT; OUT="$TMP/bin"; mkdir -m 755 "$OUT"

cd "$ROOT/backend"
for c in api permission-sync recover-media create-user; do
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$OUT/$c" "./cmd/$c"
done
# goose pinned by README; cross-compiled install lands in $GOPATH/bin/linux_amd64
GOBIN= CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go install github.com/pressly/goose/v3/cmd/goose@v3.29.0
cp "$(go env GOPATH)/bin/linux_amd64/goose" "$OUT/goose"

cd "$ROOT/admin" && npm ci --silent && npm run build --silent

# One multiplexed SSH connection with retries: the VPS sometimes refuses new connections briefly.
CP="$TMP/cp.sock"; SSHO=(-o ControlPath="$CP" -o ControlMaster=auto -o ControlPersist=300)
for i in 1 2 3 4 5 6; do ssh "${SSHO[@]}" -o ConnectTimeout=10 "$HOST" true && break; [ "$i" = 6 ] && exit 1; sleep 5; done
ssh() { command ssh "${SSHO[@]}" "$@"; }
export RSYNC_RSH="ssh ${SSHO[*]}"

ssh "$HOST" "mkdir -p $APP/bin.new"
rsync -az "$OUT/" "$HOST:$APP/bin.new/"
rsync -az --delete "$ROOT/backend/migrations/" "$HOST:$APP/migrations/"
rsync -az --delete "$ROOT/admin/dist/" "$HOST:$APP/admin/"
rsync -az "$ROOT/deploy/migrate.sh" "$HOST:$APP/migrate.sh"

# keep previous binaries in bin.prev for rollback
ssh "$HOST" "cd $APP && rm -rf bin.prev && { [ -d bin ] && mv bin bin.prev || true; } && mv bin.new bin && chmod 755 bin bin/* migrate.sh"
ssh "$HOST" "sudo -n systemctl restart alvenix-evn-api"
sleep 2
ssh "$HOST" "curl -fsS http://127.0.0.1:8080/api/v1/health && echo && curl -fsS http://127.0.0.1:8080/api/v1/ready"
echo; echo "Deployed. Migrations are separate: ssh -t $HOST $APP/migrate.sh (needs approval)."

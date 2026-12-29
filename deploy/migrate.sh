#!/usr/bin/env bash
# Runs ON the VPS as alvenix (member of group evn, so it can read the env file).
# Production migrations require explicit approval.
# Usage: ./migrate.sh up|status|perms [flags]   (perms = permission-sync)
set -euo pipefail
APP=/srv/alvenix-evn
set -a; . /etc/alvenix-evn.env; set +a
cd "$APP"
export GOOSE_DRIVER=postgres GOOSE_MIGRATION_DIR=$APP/migrations GOOSE_DBSTRING="$DATABASE_URL"
case "${1:-status}" in
  up|status) exec bin/goose -env=none "$1" ;;
  perms)     shift; exec bin/permission-sync "$@" ;;
  *) echo "usage: $0 up|status|perms [flags]"; exit 2 ;;
esac

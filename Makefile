.PHONY: dev dev-api dev-admin fresh

ifneq (,$(wildcard backend/.env))
include backend/.env
endif

ifneq (,$(wildcard .env))
include .env
endif

TAILSCALE_IP := $(strip $(TAILSCALE_IP))

# The browser opens the admin origin and Vite proxies /api to the API, so APP_ORIGIN is the admin
# origin. It overrides any APP_ORIGIN from backend/.env or .env.
ifeq ($(TAILSCALE_IP),)
DEV_HOST := 127.0.0.1
APP_ORIGIN := http://localhost:5173
API_PROXY_TARGET := http://127.0.0.1:8080
else
DEV_HOST := $(TAILSCALE_IP)
HTTP_ADDR := $(TAILSCALE_IP):8080
APP_ORIGIN := http://$(TAILSCALE_IP):5173
API_PROXY_TARGET := http://$(TAILSCALE_IP):8080
APP_ENV := development
SESSION_COOKIE_SECURE := false
endif

export

dev:
	@python3 -c 'import ipaddress; ip="$(TAILSCALE_IP)"; ip and ipaddress.IPv4Address(ip)'
ifeq ($(TAILSCALE_IP),)
	@echo "dev: API http://127.0.0.1:8080  admin http://localhost:5173"
else
	@echo "dev: API http://$(TAILSCALE_IP):8080  admin http://$(TAILSCALE_IP):5173"
endif
	@$(MAKE) --no-print-directory -j2 dev-api dev-admin

dev-api:
	cd backend && go run ./cmd/api

dev-admin:
ifeq ($(TAILSCALE_IP),)
	cd admin && npm run dev
else
	cd admin && npm run dev -- --host $(DEV_HOST) --port 5173 --strictPort
endif

# Rebuild the local database from nothing (like `php artisan migrate:fresh --seed`): drop the
# public schema, apply every migration, seed developer + admin@alvenix.vn, register permissions.
# db-seed refuses anything but APP_ENV=development|test on loopback with the contract database name.
# Needs DATABASE_URL and SEED_ADMIN_PASSWORD (backend/.env or .env). FORCE=1 skips the prompt.
fresh:
ifneq ($(FORCE),1)
	@printf 'Delete ALL data in the local database and rebuild it? [y/N] '; read ans; [ "$$ans" = y ] || [ "$$ans" = Y ] || { echo aborted; exit 1; }
endif
	cd backend && go run ./cmd/db-seed -wipe
	cd backend && GOOSE_DRIVER=postgres GOOSE_DBSTRING="$$DATABASE_URL" GOOSE_MIGRATION_DIR=./migrations goose -env=none up
	# make's include keeps surrounding quotes literally; strip one pair. The value is never shell-parsed.
	cd backend && v="$$SEED_ADMIN_PASSWORD" && case "$$v" in \'*\') v="$${v#?}"; v="$${v%?}";; \"*\") v="$${v#?}"; v="$${v%?}";; esac && SEED_ADMIN_PASSWORD="$$v" go run ./cmd/db-seed
	cd backend && go run ./cmd/permission-sync -ts ../admin/src/features/identity/permissions.ts
	@echo "fresh: done. Restart the API (make dev) and sign in as admin@alvenix.vn."

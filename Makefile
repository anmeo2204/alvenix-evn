.PHONY: dev dev-api dev-admin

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

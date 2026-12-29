#!/usr/bin/env bash
# One-time VPS setup. Run ON the VPS as alvenix, from the repo's deploy/ dir copied there:
#   scp -r deploy alvenix@14.225.83.14:/tmp/evn-deploy && ssh -t alvenix@14.225.83.14 'bash /tmp/evn-deploy/setup-vps.sh'
# Idempotent where practical. Does NOT touch existing nginx sites. Does NOT run migrations.
set -euo pipefail
D="$(cd "$(dirname "$0")" && pwd)"
APP=/srv/alvenix-evn
ENVF=/etc/alvenix-evn.env

sudo apt-get update
sudo apt-get install -y postgresql postgresql-contrib webp  # webp: cwebp required by API startup

id evn >/dev/null 2>&1 || sudo useradd --system --home "$APP" --shell /usr/sbin/nologin evn
sudo mkdir -p "$APP"/{bin,admin,migrations,media/originals,media/spool}
sudo chown -R alvenix:alvenix "$APP"
sudo chown -R evn:evn "$APP/media"
sudo chmod 750 "$APP/media"

if [ ! -f "$ENVF" ]; then
  PW="$(openssl rand -hex 24)"
  sudo -u postgres psql -v ON_ERROR_STOP=1 -c "CREATE ROLE evn LOGIN PASSWORD '$PW'" \
    -c "CREATE DATABASE alvenix_evn OWNER evn"
  sed "s/CHANGE_ME/$PW/" "$D/env.production.example" | sudo tee "$ENVF" >/dev/null
  sudo chown root:evn "$ENVF"; sudo chmod 640 "$ENVF"
else
  echo "$ENVF exists, skipped DB/env creation"
fi

# Routine ops without sudo: alvenix reads the env (group evn) and may restart only this service.
sudo usermod -aG evn,systemd-journal alvenix
echo 'alvenix ALL=(root) NOPASSWD: /usr/bin/systemctl restart alvenix-evn-api' | sudo tee /etc/sudoers.d/alvenix-evn >/dev/null
sudo chmod 440 /etc/sudoers.d/alvenix-evn && sudo visudo -c -f /etc/sudoers.d/alvenix-evn

sudo cp "$D/alvenix-evn-api.service" /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable alvenix-evn-api   # not started: binary and migrations come first

sudo mkdir -p /etc/ssl/cloudflare /etc/nginx/snippets
sudo cp "$D/nginx-cloudflare-realip.conf" /etc/nginx/snippets/cloudflare-realip.conf
# Cert: prefer a dedicated evn cert, else reuse alvenix.vn cert (giz uses it) if it covers evn.alvenix.vn.
CF=/etc/ssl/cloudflare
if sudo test -f $CF/evn.alvenix.vn.pem && sudo test -f $CF/evn.alvenix.vn.key; then CERT=evn.alvenix.vn
elif sudo test -f $CF/alvenix.vn.pem && sudo openssl x509 -in $CF/alvenix.vn.pem -noout -checkhost evn.alvenix.vn | grep -q 'does match'; then CERT=alvenix.vn
else echo "No usable cert: need $CF/evn.alvenix.vn.{pem,key} (Cloudflare Origin Certificate), or a wildcard $CF/alvenix.vn.pem."; exit 1; fi
echo "Using cert: $CERT"
sed "s#/cloudflare/evn.alvenix.vn\.#/cloudflare/$CERT.#" "$D/nginx-evn.alvenix.vn.conf" | sudo tee /etc/nginx/sites-available/evn.alvenix.vn.conf >/dev/null
sudo ln -sf /etc/nginx/sites-available/evn.alvenix.vn.conf /etc/nginx/sites-enabled/evn.alvenix.vn.conf
sudo nginx -t
echo "nginx -t OK. After deploy + migrations: sudo systemctl reload nginx"
echo '15 * * * * evn set -a; . /etc/alvenix-evn.env; set +a; /srv/alvenix-evn/bin/recover-media -limit 100' \
  | sudo tee /etc/cron.d/alvenix-evn >/dev/null

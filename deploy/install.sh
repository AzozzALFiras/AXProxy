#!/usr/bin/env bash
# ProxyBot bootstrap installer for a fresh Ubuntu 22.04/24.04 server.
#
# Run as root on a clean VPS:
#   curl -L https://raw.githubusercontent.com/AzozzALFiras/AXProxy/main/deploy/install.sh | bash
#
# Or after cloning the repo:
#   sudo bash deploy/install.sh
#
# The installer:
#   1. Installs apt deps (Go, nginx, postgresql, mtg, xray, ufw, tcpdump).
#   2. Applies kernel sysctl tuning.
#   3. Configures UFW (allow 22, 80, 443, MTG_PORT_START..MTG_PORT_END).
#   4. Generates a Reality keypair if you don't have one yet.
#   5. Initialises the database from deploy/schema.sql.
#   6. Installs systemd units.
#   7. Builds and installs the bot binary at /opt/proxybot/bin/proxybot.
#
# What it DOES NOT do:
#   • create /etc/proxybot/bot.env (you copy it from .env.example and fill it).
#   • set up DNS for your subdomains (do this in your DNS provider, "DNS only").
#   • configure your Telegram bot in @BotFather.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_VERSION="${GO_VERSION:-1.23.4}"
MTG_VERSION="${MTG_VERSION:-2.1.7}"
DB_NAME="${DB_NAME:-proxybot}"
DB_USER="${DB_USER:-proxybot}"
PORT_START="${MTG_PORT_START:-10001}"
PORT_END="${MTG_PORT_END:-10100}"

if [[ $EUID -ne 0 ]]; then
    echo "Run as root."
    exit 1
fi

echo "==> apt deps"
DEBIAN_FRONTEND=noninteractive apt-get update -qq
DEBIAN_FRONTEND=noninteractive apt-get install -y -qq \
    curl wget unzip jq tar ca-certificates \
    nginx-full postgresql postgresql-client \
    ufw tcpdump openssl

echo "==> Go ${GO_VERSION}"
if ! command -v go >/dev/null || ! go version | grep -q "go${GO_VERSION}"; then
    cd /tmp
    wget -q "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz"
    rm -rf /usr/local/go
    tar -C /usr/local -xzf "go${GO_VERSION}.linux-amd64.tar.gz"
    rm "go${GO_VERSION}.linux-amd64.tar.gz"
    ln -sf /usr/local/go/bin/go /usr/local/bin/go
fi

echo "==> mtg v${MTG_VERSION}"
mkdir -p /opt/proxybot/bin /opt/proxybot/logs /etc/proxybot/users
chmod 700 /etc/proxybot/users
if [[ ! -x /opt/proxybot/bin/mtg ]]; then
    wget -q "https://github.com/9seconds/mtg/releases/download/v${MTG_VERSION}/mtg-${MTG_VERSION}-linux-amd64.tar.gz" -O /tmp/mtg.tar.gz
    tar -xzf /tmp/mtg.tar.gz -C /tmp/
    install -m 0755 "/tmp/mtg-${MTG_VERSION}-linux-amd64/mtg" /opt/proxybot/bin/mtg
    rm -rf "/tmp/mtg-${MTG_VERSION}-linux-amd64" /tmp/mtg.tar.gz
fi

echo "==> XRay-core"
if ! command -v xray >/dev/null; then
    bash -c "$(curl -L https://github.com/XTLS/Xray-install/raw/main/install-release.sh)" @ install -u root
    systemctl stop  xray 2>/dev/null || true
    systemctl disable xray 2>/dev/null || true
fi

echo "==> sysctl"
install -m 0644 "$REPO_ROOT/deploy/sysctl.conf" /etc/sysctl.d/99-proxybot.conf
modprobe nf_conntrack 2>/dev/null || true
sysctl -p /etc/sysctl.d/99-proxybot.conf >/dev/null

echo "==> file limits"
cat > /etc/security/limits.d/99-proxybot.conf <<EOF
* soft nofile 1048576
* hard nofile 1048576
root soft nofile 1048576
root hard nofile 1048576
EOF

echo "==> UFW"
ufw --force reset >/dev/null 2>&1 || true
ufw default deny incoming
ufw default allow outgoing
ufw allow 22/tcp comment "ssh"
ufw allow 80/tcp comment "http (acme)"
ufw allow 443/tcp comment "https (mtg/reality via nginx-stream)"
ufw allow "${PORT_START}:${PORT_END}/tcp" comment "per-user mtg"
ufw --force enable

echo "==> systemd units"
install -m 0644 "$REPO_ROOT/deploy/systemd/proxybot-bot.service"      /etc/systemd/system/
install -m 0644 "$REPO_ROOT/deploy/systemd/proxybot-mtg.service"      /etc/systemd/system/
install -m 0644 "$REPO_ROOT/deploy/systemd/proxybot-mtg@.service"     /etc/systemd/system/
install -m 0644 "$REPO_ROOT/deploy/systemd/proxybot-xray.service"    /etc/systemd/system/
systemctl daemon-reload

echo "==> nginx stream"
mkdir -p /etc/nginx/streams-enabled
install -m 0644 "$REPO_ROOT/deploy/nginx/streams.conf" /etc/nginx/streams-enabled/proxybot.conf
if ! grep -q "streams-enabled" /etc/nginx/nginx.conf; then
    cat >> /etc/nginx/nginx.conf <<'EOF'

# proxybot stream router
stream {
    include /etc/nginx/streams-enabled/*.conf;
}
EOF
fi
nginx -t
systemctl reload nginx

echo "==> Reality keypair"
if [[ ! -f /etc/proxybot/xray.priv ]]; then
    keys=$(xray x25519)
    priv=$(echo "$keys" | awk '/[Pp]rivate/ {print $NF}')
    pub=$(echo "$keys"  | awk '/[Pp]ublic/  {print $NF}')
    short=$(openssl rand -hex 8)
    echo "$priv" > /etc/proxybot/xray.priv
    echo "$pub"  > /etc/proxybot/xray.pub
    echo "$short" > /etc/proxybot/xray.short_id
    chmod 600 /etc/proxybot/xray.*
    echo "    public key: $pub"
    echo "    short id:   $short"
    echo "    >>> copy these into your .env (REALITY_PUBKEY / REALITY_SHORT_ID)"
fi

echo "==> Database"
if ! sudo -u postgres psql -tAc "SELECT 1 FROM pg_database WHERE datname='${DB_NAME}'" | grep -q 1; then
    DB_PASS=$(openssl rand -hex 24)
    sudo -u postgres psql -tAc "CREATE ROLE ${DB_USER} WITH LOGIN PASSWORD '${DB_PASS}'"
    sudo -u postgres psql -tAc "CREATE DATABASE ${DB_NAME} OWNER ${DB_USER} ENCODING 'UTF8'"
    sudo -u postgres psql -d "${DB_NAME}" -f "$REPO_ROOT/deploy/schema.sql"
    echo "DBPASS=${DB_PASS}" > /etc/proxybot/db.env
    chmod 600 /etc/proxybot/db.env
    echo "    >>> generated DB password is in /etc/proxybot/db.env"
    echo "    >>> copy DBPASS into your .env"
else
    echo "    database '${DB_NAME}' already exists; skipping"
fi

echo "==> build bot"
cd "$REPO_ROOT/bot"
go mod tidy
go build -o /opt/proxybot/bin/proxybot ./cmd/proxybot

echo
echo "================================================================"
echo "Install complete. Next steps:"
echo "  1) cp .env.example /etc/proxybot/bot.env"
echo "  2) edit /etc/proxybot/bot.env (BOT_TOKEN, OWNER_IDS, REALITY_*, DBPASS, SERVER_IP)"
echo "  3) chmod 600 /etc/proxybot/bot.env"
echo "  4) systemctl enable --now proxybot-xray proxybot-bot"
echo "  5) (optional) systemctl enable --now proxybot-mtg   # shared :443 fallback"
echo "================================================================"

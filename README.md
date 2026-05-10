# ProxyBot

Self-hosted Telegram bot that sells subscription-based access to a private
**MTProto + VLESS Reality** proxy. Built for operators who want a turnkey
panel — code-based redemption, per-user credentials, multilingual UI
(Russian / English / Arabic), and built-in anti-sharing enforcement.

> **Status:** working production code. The repo contains the Go bot, the
> XRay / mtg / nginx configuration, and a one-shot installer for Ubuntu.

---

## What you get

| Component        | Role                                                                 |
|------------------|----------------------------------------------------------------------|
| **mtg**          | MTProto FakeTLS proxy. Each subscriber gets their **own** instance on a unique port + secret, so individual revocation works without disturbing others. |
| **XRay-core**    | VLESS + Reality + Vision. Each subscriber gets their own UUID + email tag for per-user bandwidth and connection tracking. |
| **nginx-stream** | SNI-based router on `:443`. Sends Reality SNIs to XRay; everything else (including FakeTLS handshakes) to the shared mtg fallback. |
| **PostgreSQL**   | Stores subscribers, codes, port pool, and aggregated counters. |
| **Go bot**       | Telegram UI + reseller panel + lifecycle worker (provision / expire / rotate / track). |

### Subscription model

- **Owner** (you) credits balance to a **reseller**.
- Reseller generates **activation codes** from their balance and sells them.
- User pastes a code in the bot → instant provisioning of:
  - per-user `tg://proxy?...` link (MTProto, opens inside Telegram)
  - per-user `vless://...` link + QR (Reality, full-VPN clients)
- Subscription auto-expires after the configured number of days.

### Anti-sharing (the honest part)

The bot does **not** log user traffic, IPs, or content. What it *does* track,
purely as aggregate counters:

1. Number of distinct IPs that connected to a given subscription per day.
2. Bytes pushed through that subscription per day.

Counters reset every UTC day. If a subscription crosses thresholds, the bot
sends graduated warnings in three languages, and finally auto-suspends after
N consecutive bad days. The IPs themselves are **never** persisted — only
the count.

Defaults (configurable via `.env`):

| Threshold | Default | Action |
|---|---|---|
| Distinct IPs / 24h | `4` | Soft warning |
| Distinct IPs / 24h | `6` | Counts toward ban streak |
| Bad days in a row | `3` | Auto-suspend + free port + tri-lingual notice |

---

## Architecture at a glance

```
                        :443 (TLS)
                          │
                  ┌───────▼────────┐
                  │ nginx (stream) │  ssl_preread, no decrypt
                  └─┬──────────────┘
                    │ SNI = www.microsoft.com   →  XRay :8444 (Reality)
                    │ SNI = anything else       →  mtg shared :3128 (FakeTLS)
                    │
        :10001-10100 (per-user mtg, direct on eth0)
                    │
        ┌───────────┴────────────┐
        │  per-user mtg instance │  unique secret + port
        │  systemd: proxybot-mtg@<port>
        └────────────────────────┘
```

Per-user provisioning flow on `redeem`:

1. Bot allocates a port from `port_pool` (transactional, `SKIP LOCKED`).
2. Bot generates a fresh MTProto secret + Reality UUID + email tag.
3. Bot writes `/etc/proxybot/users/<port>.toml` and starts
   `proxybot-mtg@<port>.service`.
4. Bot rebuilds `xray.json` to add the new client and restarts XRay (debounced
   so a burst of redemptions collapses to one restart).
5. User receives both links.

On expiry / auto-ban: stop and disable the systemd unit, free the port,
remove the XRay client. The user's session drops within seconds.

---

## Prerequisites

- A clean Ubuntu 22.04 or 24.04 VPS (root SSH).
- A registered Telegram bot (`@BotFather` → `/newbot`).
- A domain you own with at least one A record pointing to the server.
  Multiple subdomains work better — store them in the `domains` table to
  give every user a different one (the bot picks deterministically from a
  hash of the user ID).
  - **Important:** if you use Cloudflare, set the DNS records to **DNS only**
    (gray cloud). Reality and FakeTLS won't survive Cloudflare's TLS
    termination.

> The default `MTG_FAKE_HOST` (`www.cloudflare.com`) and `REALITY_SNI`
> (`www.microsoft.com`) are deliberate: both are wide-CDN, ubiquitous, and
> thus safe to imitate. Change them only if you know what you're doing.

---

## Install

```bash
# On the server (as root)
git clone https://github.com/AzozzALFiras/AXProxy.git
cd AXProxy
bash deploy/install.sh
```

The installer is idempotent. It:

1. Installs Go, mtg, XRay-core, nginx, PostgreSQL, ufw.
2. Applies kernel sysctl tuning (`bbr`, `somaxconn=65535`, large
   `tcp_max_syn_backlog`).
3. Configures UFW to allow `22`, `80`, `443`, and the per-user mtg port range.
4. Generates a Reality keypair (or reuses an existing one).
5. Creates the database, runs `deploy/schema.sql`.
6. Installs the systemd units.
7. Wires up nginx-stream.
8. Builds the bot binary at `/opt/proxybot/bin/proxybot`.

After install:

```bash
# Copy the env template and fill in the required fields:
cp .env.example /etc/proxybot/bot.env
$EDITOR /etc/proxybot/bot.env     # at minimum: BOT_TOKEN, OWNER_IDS, REALITY_*, DBPASS, SERVER_IP
chmod 600 /etc/proxybot/bot.env

systemctl enable --now proxybot-xray proxybot-bot
# Optional: shared MTProto fallback on :443 for users on restricted networks
systemctl enable --now proxybot-mtg
```

Add subdomains to the bot:

```sql
INSERT INTO domains (domain) VALUES ('proxy.example.com'), ('cdn.example.com');
```

Open the bot, send `/start`, and you're in.

---

## Configuration

Everything lives in `.env` (see `.env.example` for the canonical list).
Highlights:

| Variable | Default | Notes |
|---|---|---|
| `BOT_TOKEN` | — | from `@BotFather` |
| `OWNER_IDS` | — | comma-separated Telegram user IDs |
| `REQUIRED_CHANNEL` | unset | optional channel-subscription gate |
| `SERVER_IP` | — | public IPv4 of the server |
| `REALITY_PUBKEY` / `REALITY_PRIVKEY` / `REALITY_SHORT_ID` | — | from `xray x25519` |
| `REALITY_SNI` / `REALITY_DEST` | `www.microsoft.com` | the steal-target |
| `MTG_FAKE_HOST` | `www.cloudflare.com` | host name shown in FakeTLS handshake |
| `MTG_PORT_START` / `MTG_PORT_END` | `10001` / `10100` | per-user mtg port pool |
| `SHARING_WARN_IPS` / `SHARING_BAN_IPS` / `SHARING_BAN_STREAK_DAYS` | `4` / `6` / `3` | anti-sharing thresholds |

---

## Bot UX

```
/start          → role-based menu (User / Reseller / Owner)

User:
  🎟 Redeem code  → paste any text containing XXXX-XXXX-XXXX-XXXX
  📊 Subscription → expiry + days left
  🌐 Connections  → MTProto link + Reality link + QR
  🌍 Language     → ru / en / ar
  💬 Support

Reseller:
  💼 Reseller panel → balance + sold counters
  🎟 Generate code  → debits balance, emits a fresh code
  📋 My codes       → 20 most recent

Owner:
  👑 Owner panel
  💰 Credit reseller   → promote-or-credit a user
  👥 Set reseller role → toggle a user's role
  🎟 Free code         → no balance debit
  📊 Stats             → user/sub/code totals
  🚫 Ban / unban       → toggle is_banned
  🔄 Rotate MTProto    → fresh secret on the shared fallback
```

Codes are 16 alphanumeric chars in `XXXX-XXXX-XXXX-XXXX` form. The bot
extracts a code from any message — users can paste with arbitrary surrounding
text.

---

## Operations

```bash
# Watch the bot
journalctl -u proxybot-bot -f

# Inspect a per-user mtg instance
journalctl -u proxybot-mtg@10042 -n 100

# DB sanity
sudo -u postgres psql -d proxybot -c \
  "SELECT id, user_id, mtg_port, expires_at FROM subscriptions WHERE is_active"

# Free a stuck port
sudo -u postgres psql -d proxybot -c \
  "UPDATE port_pool SET in_use=FALSE, sub_id=NULL WHERE port=10042"
systemctl disable --now proxybot-mtg@10042
```

Logs:

- `journalctl -u proxybot-bot` — bot logic, anti-sharing decisions, errors.
- `/opt/proxybot/logs/mtg-<port>.log` — per-user mtg debug stream (the
  tracker reads this; `logrotate` keeps it bounded).
- `/var/log/nginx/proxybot-stream-error.log` — only TLS-preread errors.

The proxy data plane (mtg, XRay) writes **no access logs** by design.

---

## Security notes

- The bot binary runs as root because mtg needs to bind low ports and
  `systemctl` per-user instances. If that's too generous for your taste,
  drop it into a sandboxed user with `CAP_NET_BIND_SERVICE` and a polkit
  rule for `systemctl start/stop` of the `proxybot-mtg@*.service` template.
- Database password is generated by the installer and stored in
  `/etc/proxybot/db.env` (`chmod 600`).
- TLS keys and the Reality private key live under `/etc/proxybot/`
  (`chmod 600`).
- Telegram bot token is in `/etc/proxybot/bot.env`. Treat it like an
  SSH key.

---

## Acknowledgements

Built on top of:

- [9seconds/mtg](https://github.com/9seconds/mtg) — MTProto FakeTLS proxy.
- [XTLS/Xray-core](https://github.com/XTLS/Xray-core) — VLESS + Reality.
- [aiogram-style Telegram lib for Go: telebot.v3](https://github.com/tucnak/telebot).

## License

MIT — see [LICENSE](LICENSE).
# AXProxy

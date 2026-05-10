-- ProxyBot database schema. Apply once on a fresh PostgreSQL database.
--
-- Recommended setup before running this:
--   CREATE ROLE proxybot WITH LOGIN PASSWORD '<strong-random>';
--   CREATE DATABASE proxybot OWNER proxybot ENCODING 'UTF8';
--   psql -d proxybot -f deploy/schema.sql

CREATE TABLE IF NOT EXISTS users (
    tg_id      BIGINT PRIMARY KEY,
    username   VARCHAR(64),
    role       VARCHAR(20) DEFAULT 'user',
    lang       VARCHAR(5)  DEFAULT 'en',
    is_banned  BOOLEAN     DEFAULT FALSE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS reseller_balance (
    reseller_id BIGINT PRIMARY KEY REFERENCES users(tg_id) ON DELETE CASCADE,
    plan_30  INT DEFAULT 0, plan_90  INT DEFAULT 0,
    plan_180 INT DEFAULT 0, plan_365 INT DEFAULT 0,
    sold_30  INT DEFAULT 0, sold_90  INT DEFAULT 0,
    sold_180 INT DEFAULT 0, sold_365 INT DEFAULT 0,
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS codes (
    code       VARCHAR(64) PRIMARY KEY,
    plan_days  INT NOT NULL,
    created_by BIGINT REFERENCES users(tg_id),
    created_at TIMESTAMPTZ DEFAULT NOW(),
    used_by    BIGINT REFERENCES users(tg_id),
    used_at    TIMESTAMPTZ,
    is_active  BOOLEAN DEFAULT TRUE
);
CREATE INDEX IF NOT EXISTS idx_codes_creator ON codes(created_by);
CREATE INDEX IF NOT EXISTS idx_codes_user    ON codes(used_by);

CREATE TABLE IF NOT EXISTS subscriptions (
    id            SERIAL PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES users(tg_id),
    code          VARCHAR(64) REFERENCES codes(code),
    plan_days     INT NOT NULL,
    starts_at     TIMESTAMPTZ DEFAULT NOW(),
    expires_at    TIMESTAMPTZ NOT NULL,
    is_active     BOOLEAN     DEFAULT TRUE,
    notified_3day BOOLEAN     DEFAULT FALSE,
    notified_1day BOOLEAN     DEFAULT FALSE,
    xray_uuid     UUID UNIQUE,
    xray_short_id VARCHAR(16),
    xray_email    VARCHAR(64) UNIQUE,
    mtg_port      INT,
    mtg_secret    TEXT
);
CREATE INDEX IF NOT EXISTS idx_subs_user_active ON subscriptions(user_id) WHERE is_active = TRUE;
CREATE INDEX IF NOT EXISTS idx_subs_expires     ON subscriptions(expires_at) WHERE is_active = TRUE;
CREATE UNIQUE INDEX IF NOT EXISTS idx_subs_mtg_port ON subscriptions(mtg_port) WHERE mtg_port IS NOT NULL;

CREATE TABLE IF NOT EXISTS domains (
    id        SERIAL PRIMARY KEY,
    domain    VARCHAR(255) UNIQUE NOT NULL,
    is_active BOOLEAN DEFAULT TRUE,
    use_count BIGINT  DEFAULT 0
);

CREATE TABLE IF NOT EXISTS mtproto_secret (
    id INT PRIMARY KEY DEFAULT 1,
    secret_b64       TEXT NOT NULL,
    rotated_at       TIMESTAMPTZ DEFAULT NOW(),
    next_rotation_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS settings (
    key   VARCHAR(64) PRIMARY KEY,
    value TEXT
);

CREATE TABLE IF NOT EXISTS audit_log (
    id       BIGSERIAL PRIMARY KEY,
    ts       TIMESTAMPTZ DEFAULT NOW(),
    actor_id BIGINT,
    action   VARCHAR(64) NOT NULL,
    target   VARCHAR(128),
    notes    TEXT
);

-- Daily counters per subscription (no IPs stored, just aggregate counts).
CREATE TABLE IF NOT EXISTS usage_counters (
    sub_id          INT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    day             DATE NOT NULL,
    unique_ips      INT DEFAULT 0,
    bandwidth_bytes BIGINT DEFAULT 0,
    PRIMARY KEY (sub_id, day)
);
CREATE INDEX IF NOT EXISTS idx_usage_day ON usage_counters(day);

-- Anti-sharing state per subscription (warning timestamps and ban streak).
CREATE TABLE IF NOT EXISTS sharing_state (
    sub_id          INT PRIMARY KEY REFERENCES subscriptions(id) ON DELETE CASCADE,
    warn1_at        TIMESTAMPTZ,
    warn2_at        TIMESTAMPTZ,
    bad_streak_days INT DEFAULT 0,
    last_check_day  DATE
);

-- Pre-allocated MTProto port pool. Adjust the range below to match
-- MTG_PORT_START / MTG_PORT_END in your .env.
CREATE TABLE IF NOT EXISTS port_pool (
    port   INT PRIMARY KEY,
    in_use BOOLEAN DEFAULT FALSE,
    sub_id INT REFERENCES subscriptions(id) ON DELETE SET NULL
);
INSERT INTO port_pool (port)
SELECT generate_series(10001, 10100)
ON CONFLICT (port) DO NOTHING;

-- Ownership / privileges. Edit the role name if you used something other than
-- 'proxybot' for your application user.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'proxybot') THEN
        EXECUTE 'GRANT ALL PRIVILEGES ON ALL TABLES    IN SCHEMA public TO proxybot';
        EXECUTE 'GRANT ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public TO proxybot';
        EXECUTE 'ALTER TABLE users           OWNER TO proxybot';
        EXECUTE 'ALTER TABLE reseller_balance OWNER TO proxybot';
        EXECUTE 'ALTER TABLE codes           OWNER TO proxybot';
        EXECUTE 'ALTER TABLE subscriptions   OWNER TO proxybot';
        EXECUTE 'ALTER TABLE domains         OWNER TO proxybot';
        EXECUTE 'ALTER TABLE mtproto_secret  OWNER TO proxybot';
        EXECUTE 'ALTER TABLE settings        OWNER TO proxybot';
        EXECUTE 'ALTER TABLE audit_log       OWNER TO proxybot';
        EXECUTE 'ALTER TABLE usage_counters  OWNER TO proxybot';
        EXECUTE 'ALTER TABLE sharing_state   OWNER TO proxybot';
        EXECUTE 'ALTER TABLE port_pool       OWNER TO proxybot';
    END IF;
END $$;

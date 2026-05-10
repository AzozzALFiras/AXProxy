package config

import (
	"bufio"
	"log"
	"os"
	"strconv"
	"strings"
)

// Config holds every runtime knob. All fields are populated from environment
// variables; sensible defaults are provided for non-sensitive ones.
//
// Sensitive fields (token, IPs, server-side keys) MUST be supplied via env.
type Config struct {
	// Telegram
	BotToken         string
	OwnerIDs         []int64
	RequiredChannel  string
	SupportUsername  string
	ServiceName      string

	// Database
	DBDSN string

	// Server identity
	ServerIP   string
	ServerIPv6 string

	// XRay / Reality
	XRayConfigPath string
	XRayReloadFlag string
	RealityPubKey  string
	RealityPrivKey string
	RealityShortID string
	RealitySNI     string
	RealityDest    string

	// MTProto / mtg
	MTGFakeHost      string
	MTGPortStart     int
	MTGPortEnd       int
	MTProtoRotateDays int

	// Anti-sharing thresholds
	SharingWarnIPs       int
	SharingBanIPs        int
	SharingBanStreakDays int
}

// Global is set by Load(). Packages that don't take Config explicitly read it
// here. Read-only after Load().
var Global *Config

func loadDotenv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if _, exists := os.LookupEnv(k); !exists {
			os.Setenv(k, v)
		}
	}
}

func mustEnv(k string) string {
	v := os.Getenv(k)
	if v == "" {
		log.Fatalf("config: required env %q is empty", k)
	}
	return v
}

func envOr(k, def string) string {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	return v
}

func envIntOr(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("config: env %q must be int, got %q", k, v)
	}
	return n
}

func parseIDList(s string) []int64 {
	var out []int64
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			log.Fatalf("config: bad ID in OWNER_IDS: %q", p)
		}
		out = append(out, n)
	}
	return out
}

// Load reads configuration from process env, falling back to a .env file at
// /etc/proxybot/bot.env (and the legacy /etc/ruproxy/bot.env path) when present.
// Required vars panic on absence; sensible defaults cover the rest.
func Load() *Config {
	for _, path := range []string{
		os.Getenv("ENV_FILE"),
		"/etc/proxybot/bot.env",
		"/etc/ruproxy/bot.env",
	} {
		if path != "" {
			loadDotenv(path)
		}
	}

	dbpass := os.Getenv("DBPASS")
	dbDSN := os.Getenv("DB_DSN")
	if dbDSN == "" {
		if dbpass == "" {
			log.Fatal("config: either DB_DSN or DBPASS must be set")
		}
		dbHost := envOr("DB_HOST", "127.0.0.1")
		dbPort := envOr("DB_PORT", "5432")
		dbName := envOr("DB_NAME", "proxybot")
		dbUser := envOr("DB_USER", "proxybot")
		dbDSN = "postgres://" + dbUser + ":" + dbpass + "@" + dbHost + ":" + dbPort + "/" + dbName + "?sslmode=disable"
	}

	cfg := &Config{
		BotToken:        mustEnv("BOT_TOKEN"),
		OwnerIDs:        parseIDList(mustEnv("OWNER_IDS")),
		RequiredChannel: envOr("REQUIRED_CHANNEL", ""),
		SupportUsername: envOr("SUPPORT_USERNAME", ""),
		ServiceName:     envOr("SERVICE_NAME", "ProxyBot"),

		DBDSN: dbDSN,

		ServerIP:   mustEnv("SERVER_IP"),
		ServerIPv6: envOr("SERVER_IPV6", ""),

		XRayConfigPath: envOr("XRAY_CONFIG_PATH", "/etc/proxybot/xray.json"),
		XRayReloadFlag: envOr("XRAY_RELOAD_FLAG", "/etc/proxybot/.xray-needs-reload"),
		RealityPubKey:  mustEnv("REALITY_PUBKEY"),
		RealityPrivKey: envOr("REALITY_PRIVKEY", ""),
		RealityShortID: mustEnv("REALITY_SHORT_ID"),
		RealitySNI:     envOr("REALITY_SNI", "www.microsoft.com"),
		RealityDest:    envOr("REALITY_DEST", "www.microsoft.com:443"),

		MTGFakeHost:       envOr("MTG_FAKE_HOST", "www.cloudflare.com"),
		MTGPortStart:      envIntOr("MTG_PORT_START", 10001),
		MTGPortEnd:        envIntOr("MTG_PORT_END", 10100),
		MTProtoRotateDays: envIntOr("MTPROTO_ROTATE_DAYS", 7),

		SharingWarnIPs:       envIntOr("SHARING_WARN_IPS", 4),
		SharingBanIPs:        envIntOr("SHARING_BAN_IPS", 6),
		SharingBanStreakDays: envIntOr("SHARING_BAN_STREAK_DAYS", 3),
	}

	// Read Reality private key from file if not in env (compat path).
	if cfg.RealityPrivKey == "" {
		for _, p := range []string{"/etc/proxybot/xray.priv", "/etc/ruproxy/xray.priv"} {
			if b, err := os.ReadFile(p); err == nil {
				cfg.RealityPrivKey = strings.TrimSpace(string(b))
				break
			}
		}
		if cfg.RealityPrivKey == "" {
			log.Fatal("config: REALITY_PRIVKEY not set and no key file found")
		}
	}

	Global = cfg
	return cfg
}

func (c *Config) IsOwner(id int64) bool {
	for _, o := range c.OwnerIDs {
		if o == id {
			return true
		}
	}
	return false
}

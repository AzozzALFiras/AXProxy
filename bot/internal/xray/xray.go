package xray

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"proxybot/internal/db"
)

// Manager rebuilds XRay's config from active subscriptions and triggers a reload.
// Reloads are debounced so a burst of changes results in a single restart.
type Manager struct {
	configPath    string
	pubKey        string
	privKey       string
	primaryShort  string
	dest          string
	sni           string
	apiPort       int

	mu          sync.Mutex
	pendingTimer *time.Timer
}

func NewManager(configPath, privKey, pubKey, primaryShortID, dest, sni string) *Manager {
	return &Manager{
		configPath:   configPath,
		privKey:      privKey,
		pubKey:       pubKey,
		primaryShort: primaryShortID,
		dest:         dest,
		sni:          sni,
		apiPort:      10085,
	}
}

type xrayClient struct {
	ID    string `json:"id"`
	Flow  string `json:"flow"`
	Email string `json:"email"`
}

type xrayConfig struct {
	Log       map[string]any   `json:"log"`
	API       map[string]any   `json:"api"`
	Stats     map[string]any   `json:"stats"`
	Policy    map[string]any   `json:"policy"`
	Inbounds  []map[string]any `json:"inbounds"`
	Outbounds []map[string]any `json:"outbounds"`
	Routing   map[string]any   `json:"routing"`
}

// Rebuild generates a fresh config from DB state and writes it atomically.
func (m *Manager) Rebuild(ctx context.Context) error {
	clients, err := db.ActiveXrayClients(ctx)
	if err != nil {
		return fmt.Errorf("xray: load active clients: %w", err)
	}

	// Always include a bootstrap client so xray loads even with no subscribers.
	bootstrap := xrayClient{
		ID:    "00000000-0000-0000-0000-000000000000",
		Flow:  "xtls-rprx-vision",
		Email: "bootstrap@proxybot",
	}
	xclients := []xrayClient{bootstrap}
	shortIDSet := map[string]struct{}{m.primaryShort: {}}
	shortIDs := []string{m.primaryShort}
	for _, c := range clients {
		if c.UUID == "" {
			continue
		}
		xclients = append(xclients, xrayClient{
			ID:    c.UUID,
			Flow:  "xtls-rprx-vision",
			Email: c.Email,
		})
		if c.ShortID != "" {
			if _, ok := shortIDSet[c.ShortID]; !ok {
				shortIDSet[c.ShortID] = struct{}{}
				shortIDs = append(shortIDs, c.ShortID)
			}
		}
	}

	cfg := xrayConfig{
		Log: map[string]any{"loglevel": "none"},
		// Stats API for per-user bandwidth tracking (anti-sharing).
		API: map[string]any{
			"tag":      "api",
			"services": []string{"StatsService"},
		},
		Stats: map[string]any{},
		Policy: map[string]any{
			"levels": map[string]any{
				"0": map[string]any{
					"statsUserUplink":   true,
					"statsUserDownlink": true,
				},
			},
			"system": map[string]any{
				"statsInboundUplink":   false,
				"statsInboundDownlink": false,
			},
		},
		Inbounds: []map[string]any{
			// Stats API endpoint (loopback only).
			{
				"tag":      "api-in",
				"listen":   "127.0.0.1",
				"port":     m.apiPort,
				"protocol": "dokodemo-door",
				"settings": map[string]any{"address": "127.0.0.1"},
			},
			{
				"tag":      "reality-in",
				"listen":   "127.0.0.1",
				"port":     8444,
				"protocol": "vless",
				"settings": map[string]any{
					"clients":    xclients,
					"decryption": "none",
				},
				"streamSettings": map[string]any{
					"network":  "tcp",
					"security": "reality",
					"realitySettings": map[string]any{
						"show":        false,
						"dest":        m.dest,
						"xver":        0,
						"serverNames": []string{m.sni},
						"privateKey":  m.privKey,
						"shortIds":    shortIDs,
					},
				},
				"sniffing": map[string]any{
					"enabled":      true,
					"destOverride": []string{"http", "tls", "quic"},
				},
			},
		},
		Outbounds: []map[string]any{
			{"tag": "direct", "protocol": "freedom"},
			{"tag": "block", "protocol": "blackhole"},
		},
		Routing: map[string]any{
			"domainStrategy": "AsIs",
			"rules": []map[string]any{
				// Stats API requests must route to the api outbound (synthetic).
				{"type": "field", "inboundTag": []string{"api-in"}, "outboundTag": "api"},
				{"type": "field", "ip": []string{"geoip:private"}, "outboundTag": "block"},
			},
		},
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := m.configPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, m.configPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ScheduleReload triggers Rebuild + restart, debounced so bursts collapse to one.
// Safe to call from request handlers.
func (m *Manager) ScheduleReload(reason string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pendingTimer != nil {
		m.pendingTimer.Stop()
	}
	m.pendingTimer = time.AfterFunc(3*time.Second, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := m.Rebuild(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "xray: rebuild failed (%s): %v\n", reason, err)
			return
		}
		if err := exec.CommandContext(ctx, "systemctl", "restart", "proxybot-xray").Run(); err != nil {
			fmt.Fprintf(os.Stderr, "xray: restart failed (%s): %v\n", reason, err)
		}
	})
}

// ReloadNow rebuilds + restarts synchronously (used by cron).
func (m *Manager) ReloadNow(ctx context.Context) error {
	if err := m.Rebuild(ctx); err != nil {
		return err
	}
	return exec.CommandContext(ctx, "systemctl", "restart", "proxybot-xray").Run()
}

// VlessURL builds the vless:// URI a client app can import.
func VlessURL(uuid, host string, port int, sni, pubKey, shortID, email string) string {
	q := url.Values{}
	q.Set("type", "tcp")
	q.Set("security", "reality")
	q.Set("encryption", "none")
	q.Set("flow", "xtls-rprx-vision")
	q.Set("sni", sni)
	q.Set("fp", "chrome")
	q.Set("pbk", pubKey)
	q.Set("sid", shortID)
	frag := url.QueryEscape(email)
	return fmt.Sprintf("vless://%s@%s:%d?%s#%s", uuid, host, port, q.Encode(), frag)
}

func ConfigDir(p string) string { return filepath.Dir(p) }

// Stats holds per-email bandwidth counters from the XRay stats API.
type Stats struct {
	Uplink   int64
	Downlink int64
}

// QueryStats reads per-email uplink/downlink via `xray api statsquery`.
// Returns a map keyed by email tag. If reset is true, the API resets counters.
func QueryStats(ctx context.Context, reset bool) (map[string]Stats, error) {
	args := []string{"api", "statsquery", "-server=127.0.0.1:10085", "-pattern=user>>>"}
	if reset {
		args = append(args, "-reset")
	}
	out, err := exec.CommandContext(ctx, "/usr/local/bin/xray", args...).Output()
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Stat []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"stat"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return nil, err
	}
	result := make(map[string]Stats)
	for _, s := range parsed.Stat {
		// name format: user>>>{email}>>>traffic>>>{uplink|downlink}
		var email, kind string
		if _, err := fmt.Sscanf(s.Name, "user>>>%[^>]>>>traffic>>>%s", &email, &kind); err != nil {
			continue
		}
		var v int64
		fmt.Sscanf(s.Value, "%d", &v)
		entry := result[email]
		switch kind {
		case "uplink":
			entry.Uplink += v
		case "downlink":
			entry.Downlink += v
		}
		result[email] = entry
	}
	return result, nil
}

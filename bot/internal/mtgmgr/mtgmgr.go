// Package mtgmgr manages per-user mtg instances. Each subscription gets its
// own secret, port, and systemd unit (proxybot-mtg@<port>.service) so we can
// isolate usage and revoke individual users without disturbing others.
package mtgmgr

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"

	"proxybot/internal/config"
	"proxybot/internal/db"
)

// Filesystem layout. These paths are deliberately fixed because the systemd
// template references them; if you change them, update the unit file too.
const (
	configDir   = "/etc/proxybot/users"
	logsDir     = "/opt/proxybot/logs"
	systemdUnit = "proxybot-mtg"
)

var ErrNoFreePort = errors.New("mtgmgr: no free port available in pool")

// AllocatePort atomically reserves a free port from the pool. The caller
// rebinds it to the real subscription id later (inside RedeemAndActivate).
// We leave sub_id NULL here because the subscription row may not exist yet;
// a NOT NULL/FK violation otherwise leaks "no free port available" errors
// even when ports are available.
func AllocatePort(ctx context.Context, _ int) (int, error) {
	var port int
	err := db.Pool.QueryRow(ctx, `
		UPDATE port_pool
		SET in_use = TRUE
		WHERE port = (
			SELECT port FROM port_pool
			WHERE in_use = FALSE
			ORDER BY port LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING port
	`).Scan(&port)
	if err != nil {
		return 0, ErrNoFreePort
	}
	return port, nil
}

// ReleasePort returns a port to the free pool.
func ReleasePort(ctx context.Context, port int) error {
	_, err := db.Pool.Exec(ctx,
		`UPDATE port_pool SET in_use = FALSE, sub_id = NULL WHERE port = $1`, port)
	return err
}

// GenerateSecret creates a fresh MTProto FakeTLS secret in hex form.
// Layout: ee + 16 random bytes + hex(MTG_FAKE_HOST)
func GenerateSecret() string {
	var r [16]byte
	if _, err := rand.Read(r[:]); err != nil {
		panic(err)
	}
	host := config.Global.MTGFakeHost
	return "ee" + hex.EncodeToString(r[:]) + hex.EncodeToString([]byte(host))
}

// SecretToBase64 converts a hex secret to URL-safe base64 (Telegram link form).
func SecretToBase64(hexStr string) string {
	raw, err := hex.DecodeString(hexStr)
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// Provision writes a per-user mtg config file and starts its systemd unit.
func Provision(ctx context.Context, port int, secretHex string) error {
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return err
	}
	cfg := fmt.Sprintf(`secret = "%s"
bind-to = "0.0.0.0:%d"
concurrency = 256
prefer-ip = "prefer-ipv4"
debug = true

[network]
doh-ip = "1.1.1.1"

[network.timeout]
tcp = "10s"
http = "10s"
idle = "5m"

[defense.anti-replay]
enabled = false
`, secretHex, port)

	path := fmt.Sprintf("%s/%d.toml", configDir, port)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(cfg), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	unit := fmt.Sprintf("%s@%d.service", systemdUnit, port)
	if err := exec.CommandContext(ctx, "systemctl", "enable", "--now", unit).Run(); err != nil {
		return fmt.Errorf("systemctl enable %s: %w", unit, err)
	}
	return nil
}

// Deprovision stops the instance and cleans up the config and log file.
func Deprovision(ctx context.Context, port int) error {
	unit := fmt.Sprintf("%s@%d.service", systemdUnit, port)
	_ = exec.CommandContext(ctx, "systemctl", "disable", "--now", unit).Run()
	_ = os.Remove(fmt.Sprintf("%s/%d.toml", configDir, port))
	_ = os.Remove(fmt.Sprintf("%s/mtg-%d.log", logsDir, port))
	return nil
}

// LogPath returns the absolute path to the mtg log for a port.
func LogPath(port int) string {
	return fmt.Sprintf("%s/mtg-%d.log", logsDir, port)
}

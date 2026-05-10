package mtproto

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"time"

	"proxybot/internal/config"
	"proxybot/internal/db"
)

const configPath = "/etc/proxybot/mtg.toml"

// Rotate generates a fresh shared MTProto FakeTLS secret, writes the new mtg
// config, updates the DB, and restarts the shared mtg systemd unit. This
// rotation only affects the fallback shared instance — per-user instances are
// unaffected.
func Rotate(ctx context.Context) error {
	cfg := config.Global
	secretHex, secretB64, err := generateSecret(cfg.MTGFakeHost)
	if err != nil {
		return err
	}
	if err := writeConfig(secretHex); err != nil {
		return fmt.Errorf("write mtg.toml: %w", err)
	}
	rotateAfter := time.Duration(cfg.MTProtoRotateDays) * 24 * time.Hour
	if err := db.SetMTProtoSecret(ctx, secretB64, time.Now().Add(rotateAfter)); err != nil {
		return fmt.Errorf("update db: %w", err)
	}
	if err := exec.CommandContext(ctx, "systemctl", "restart", "proxybot-mtg").Run(); err != nil {
		return fmt.Errorf("restart mtg: %w", err)
	}
	return nil
}

func generateSecret(fakeHost string) (hexStr, b64Str string, err error) {
	var r [16]byte
	if _, err = rand.Read(r[:]); err != nil {
		return "", "", err
	}
	hexStr = "ee" + hex.EncodeToString(r[:]) + hex.EncodeToString([]byte(fakeHost))
	raw, err := hex.DecodeString(hexStr)
	if err != nil {
		return "", "", err
	}
	b64Str = base64.RawURLEncoding.EncodeToString(raw)
	return
}

func writeConfig(secretHex string) error {
	tpl := `secret = "%s"
bind-to = "127.0.0.1:3128"
concurrency = 8192
prefer-ip = "prefer-ipv4"

[network]
doh-ip = "1.1.1.1"

[network.timeout]
tcp = "5s"
http = "10s"
idle = "1m"

[defense.anti-replay]
enabled = false
`
	body := fmt.Sprintf(tpl, secretHex)
	tmp := configPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(body), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, configPath)
}

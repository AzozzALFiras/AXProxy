// Package tracker scans per-user mtg logs and XRay stats to enforce anti-sharing
// limits without storing user IPs.
//
// Logic per scan tick:
//  1. For each per-user mtg log (mtg-<port>.log), parse JSON lines from the
//     last 24 hours and count UNIQUE client IPs (in memory).
//  2. Pull XRay stats for per-email bandwidth.
//  3. Upsert daily counters in usage_counters (no IPs stored — only the count).
//  4. Apply anti-sharing policy:
//       4 IPs in 24h  -> 1st warning (Telegram message in 3 langs)
//       5 IPs streak  -> 2nd warning
//       6+ IPs for 3 days running -> auto-ban (deactivate sub + free port)
package tracker

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"proxybot/internal/config"
	"proxybot/internal/db"
	"proxybot/internal/i18n"
	"proxybot/internal/mtgmgr"
	"proxybot/internal/xray"

	tele "gopkg.in/telebot.v3"
)

const logsDir = "/opt/proxybot/logs"

// Tick performs one scan iteration. Should be called every ~5 minutes.
func Tick(ctx context.Context, tb *tele.Bot) {
	if err := updateMTGCounters(ctx); err != nil {
		log.Printf("tracker: mtg counters: %v", err)
	}
	if err := updateXRayCounters(ctx); err != nil {
		log.Printf("tracker: xray counters: %v", err)
	}
	if err := applyAntiSharing(ctx, tb); err != nil {
		log.Printf("tracker: anti-sharing: %v", err)
	}
}

// mtgLogLine matches the JSON shape mtg writes to its log when debug=true.
type mtgLogLine struct {
	Level     string `json:"level"`
	ClientIP  string `json:"client-ip"`
	Logger    string `json:"logger"`
	Message   string `json:"message"`
	Timestamp int64  `json:"timestamp"`
}

// updateMTGCounters scans every mtg-<port>.log and writes today's unique-IP count
// per subscription to usage_counters.
func updateMTGCounters(ctx context.Context) error {
	matches, err := filepath.Glob(filepath.Join(logsDir, "mtg-*.log"))
	if err != nil {
		return err
	}
	cutoff := time.Now().Add(-24 * time.Hour).UnixMilli()
	today := time.Now().UTC().Format("2006-01-02")

	for _, path := range matches {
		port := portFromLogPath(path)
		if port == 0 {
			continue
		}
		ips, err := uniqueIPsSince(path, cutoff)
		if err != nil {
			log.Printf("tracker: read %s: %v", path, err)
			continue
		}

		// Resolve port -> sub_id
		var subID int
		err = db.Pool.QueryRow(ctx,
			`SELECT sub_id FROM port_pool WHERE port = $1 AND in_use = TRUE`, port,
		).Scan(&subID)
		if err != nil || subID == 0 {
			continue
		}

		_, err = db.Pool.Exec(ctx,
			`INSERT INTO usage_counters (sub_id, day, unique_ips)
			 VALUES ($1, $2, $3)
			 ON CONFLICT (sub_id, day) DO UPDATE
			   SET unique_ips = EXCLUDED.unique_ips`,
			subID, today, ips)
		if err != nil {
			log.Printf("tracker: upsert counter sub=%d: %v", subID, err)
		}
	}
	return nil
}

// uniqueIPsSince counts the number of distinct client-ip values that appear in
// log entries with timestamp >= cutoff (UnixMilli). The IPs themselves are
// discarded after counting.
func uniqueIPsSince(path string, cutoffMillis int64) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	seen := make(map[string]struct{}, 16)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var entry mtgLogLine
		if err := json.Unmarshal(line, &entry); err != nil {
			continue
		}
		if entry.ClientIP == "" || entry.Timestamp < cutoffMillis {
			continue
		}
		// Drop port suffix like "1.2.3.4:1234" if present.
		ip := entry.ClientIP
		if i := strings.LastIndex(ip, ":"); i > 0 && strings.Count(ip, ":") == 1 {
			ip = ip[:i]
		}
		seen[ip] = struct{}{}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	return len(seen), nil
}

func portFromLogPath(p string) int {
	base := filepath.Base(p) // mtg-<port>.log
	base = strings.TrimPrefix(base, "mtg-")
	base = strings.TrimSuffix(base, ".log")
	n, err := strconv.Atoi(base)
	if err != nil {
		return 0
	}
	return n
}

// updateXRayCounters reads per-email bandwidth from XRay stats and accumulates
// it into today's counter. We reset the API counters each tick so values are
// deltas — adding them to bandwidth_bytes gives a 24h running total.
func updateXRayCounters(ctx context.Context) error {
	stats, err := xray.QueryStats(ctx, true)
	if err != nil {
		return err
	}
	today := time.Now().UTC().Format("2006-01-02")
	for email, s := range stats {
		var subID int
		err := db.Pool.QueryRow(ctx,
			`SELECT id FROM subscriptions WHERE xray_email = $1 AND is_active = TRUE`,
			email,
		).Scan(&subID)
		if err != nil {
			continue // unknown / bootstrap
		}
		delta := s.Uplink + s.Downlink
		if delta == 0 {
			continue
		}
		_, _ = db.Pool.Exec(ctx,
			`INSERT INTO usage_counters (sub_id, day, bandwidth_bytes)
			 VALUES ($1, $2, $3)
			 ON CONFLICT (sub_id, day) DO UPDATE
			   SET bandwidth_bytes = usage_counters.bandwidth_bytes + EXCLUDED.bandwidth_bytes`,
			subID, today, delta)
	}
	return nil
}

// applyAntiSharing reads today's counters and applies the warning/ban policy.
func applyAntiSharing(ctx context.Context, tb *tele.Bot) error {
	today := time.Now().UTC().Format("2006-01-02")

	rows, err := db.Pool.Query(ctx, `
		SELECT s.id, s.user_id, s.mtg_port, c.unique_ips,
		       COALESCE(ss.warn1_at, 'epoch'::timestamptz),
		       COALESCE(ss.warn2_at, 'epoch'::timestamptz),
		       COALESCE(ss.bad_streak_days, 0),
		       COALESCE(ss.last_check_day, 'epoch'::date)
		FROM subscriptions s
		JOIN usage_counters c ON c.sub_id = s.id AND c.day = $1
		LEFT JOIN sharing_state ss ON ss.sub_id = s.id
		WHERE s.is_active = TRUE
	`, today)
	if err != nil {
		return err
	}
	defer rows.Close()

	type row struct {
		subID, mtgPort int
		userID         int64
		ips            int
		warn1, warn2   time.Time
		streak         int
		lastDay        time.Time
	}
	var todo []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.subID, &r.userID, &r.mtgPort, &r.ips,
			&r.warn1, &r.warn2, &r.streak, &r.lastDay); err != nil {
			return err
		}
		todo = append(todo, r)
	}
	rows.Close()

	for _, r := range todo {
		applyOne(ctx, tb, r.subID, r.userID, r.mtgPort, r.ips,
			r.warn1, r.warn2, r.streak, r.lastDay)
	}
	return nil
}

func applyOne(ctx context.Context, tb *tele.Bot,
	subID int, userID int64, mtgPort, ips int,
	warn1, warn2 time.Time, streak int, lastDay time.Time,
) {
	today := time.Now().UTC().Format("2006-01-02")
	now := time.Now()

	// Streak update: only advance once per day.
	if lastDay.UTC().Format("2006-01-02") != today {
		if ips >= config.Global.SharingBanIPs {
			streak++
		} else {
			streak = 0
		}
	}

	// Resolve the user's preferred language for messaging. Fall back to "en"
	// if the row hasn't loaded yet (the user always /start'd before redeeming).
	lang := "en"
	if u, _ := db.GetUser(ctx, userID); u != nil {
		lang = u.Lang
	}

	// Auto-ban check
	if streak >= config.Global.SharingBanStreakDays {
		_, _ = db.Pool.Exec(ctx,
			`UPDATE subscriptions SET is_active = FALSE WHERE id = $1`, subID)
		if mtgPort > 0 {
			_ = mtgmgr.Deprovision(ctx, mtgPort)
			_ = mtgmgr.ReleasePort(ctx, mtgPort)
		}
		_ = db.Audit(ctx, 0, "auto_ban_sharing", fmt.Sprintf("%d", subID),
			fmt.Sprintf("ips=%d streak=%d", ips, streak))
		_, _ = tb.Send(&tele.User{ID: userID}, i18n.T(lang, "sharing_banned"), tele.ModeHTML)
		upsertSharing(ctx, subID, warn1, warn2, 0, today)
		return
	}

	switch {
	case ips >= config.Global.SharingBanIPs && warn2.Year() < 2024:
		_, _ = tb.Send(&tele.User{ID: userID}, i18n.F(lang, "sharing_warn2", ips), tele.ModeHTML)
		upsertSharing(ctx, subID, warn1, now, streak, today)
	case ips >= config.Global.SharingWarnIPs && warn1.Year() < 2024:
		_, _ = tb.Send(&tele.User{ID: userID}, i18n.F(lang, "sharing_warn1", ips), tele.ModeHTML)
		upsertSharing(ctx, subID, now, warn2, streak, today)
	default:
		// Update streak/last-checked even if no warning fired.
		upsertSharing(ctx, subID, warn1, warn2, streak, today)
	}
}

func upsertSharing(ctx context.Context, subID int,
	warn1, warn2 time.Time, streak int, day string,
) {
	var w1, w2 any
	if warn1.Year() >= 2024 {
		w1 = warn1
	}
	if warn2.Year() >= 2024 {
		w2 = warn2
	}
	_, _ = db.Pool.Exec(ctx, `
		INSERT INTO sharing_state (sub_id, warn1_at, warn2_at, bad_streak_days, last_check_day)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (sub_id) DO UPDATE
		  SET warn1_at = EXCLUDED.warn1_at,
		      warn2_at = EXCLUDED.warn2_at,
		      bad_streak_days = EXCLUDED.bad_streak_days,
		      last_check_day = EXCLUDED.last_check_day
	`, subID, w1, w2, streak, day)
}

package handlers

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"sort"
	"strings"
	"time"

	"proxybot/internal/codes"
	"proxybot/internal/db"
	"proxybot/internal/i18n"
	"proxybot/internal/mtgmgr"
	"proxybot/internal/xray"

	"github.com/google/uuid"
	qrcode "github.com/skip2/go-qrcode"
	tele "gopkg.in/telebot.v3"
)

// pickPerUserDomains groups the active subdomains by their root zone and
// deterministically picks ONE subdomain per zone, hashed with the user ID.
// The user gets the same picks every time, but different users see different
// subdomains — so blocking a single subdomain only affects a fraction of
// users.
func pickPerUserDomains(domains []string, userID int64) []string {
	zones := map[string][]string{}
	for _, d := range domains {
		i := strings.Index(d, ".")
		if i < 0 {
			continue
		}
		zone := d[i+1:]
		zones[zone] = append(zones[zone], d)
	}

	zoneNames := make([]string, 0, len(zones))
	for z := range zones {
		zoneNames = append(zoneNames, z)
	}
	sort.Strings(zoneNames)

	out := make([]string, 0, len(zoneNames))
	var idBuf [8]byte
	binary.BigEndian.PutUint64(idBuf[:], uint64(userID))
	for _, z := range zoneNames {
		list := zones[z]
		sort.Strings(list)
		h := fnv.New64a()
		h.Write([]byte(z))
		h.Write(idBuf[:])
		idx := int(h.Sum64() % uint64(len(list)))
		out = append(out, list[idx])
	}
	return out
}

// handleRedeem processes a code submitted by the user. The caller normally
// passes a code already extracted by codes.ExtractCode, but we run it through
// ExtractCode again to be safe. Validating the code, marking it used, and
// activating the subscription happen in a single transaction so a partial
// failure can't leave a code "used" without an active subscription.
func (b *Bot) handleRedeem(ctx context.Context, c tele.Context, u *db.User, raw string) error {
	code := codes.ExtractCode(raw)
	if code == "" {
		return c.Send(i18n.T(u.Lang, "code_invalid"), mainMenu(u.Lang, u.Role))
	}

	xUUID := uuid.New().String()
	xShort := codes.RandomShortID()
	xEmail := fmt.Sprintf("%s@proxybot", codes.RandomEmailTag())

	// Reuse the existing port+secret if this is an extension; otherwise allocate
	// a new port and generate a fresh secret. We allocate BEFORE the DB write so
	// we can roll the allocation back cleanly on any failure.
	existing, _ := db.GetActiveSub(ctx, u.TgID)
	var port int
	var secretHex string
	var newPortAllocated bool

	if existing != nil && existing.MTGPort > 0 {
		port = existing.MTGPort
		secretHex = existing.MTGSecret
	} else {
		var allocErr error
		port, allocErr = mtgmgr.AllocatePort(ctx, 0)
		if allocErr != nil {
			log.Printf("redeem: port allocation failed for %d: %v", u.TgID, allocErr)
			return c.Send(i18n.T(u.Lang, "err_server_full"), mainMenu(u.Lang, u.Role))
		}
		secretHex = mtgmgr.GenerateSecret()
		newPortAllocated = true
	}

	sub, extended, err := db.RedeemAndActivate(ctx, code, u.TgID, xUUID, xShort, xEmail, port, secretHex)
	if err != nil {
		if newPortAllocated {
			_ = mtgmgr.ReleasePort(ctx, port)
		}
		switch {
		case errors.Is(err, db.ErrCodeInvalid):
			return c.Send(i18n.T(u.Lang, "code_invalid"), mainMenu(u.Lang, u.Role))
		case errors.Is(err, db.ErrCodeUsed):
			return c.Send(i18n.T(u.Lang, "code_used"), mainMenu(u.Lang, u.Role))
		case errors.Is(err, db.ErrCodeInactive):
			return c.Send(i18n.T(u.Lang, "code_inactive"), mainMenu(u.Lang, u.Role))
		}
		log.Printf("redeem: unexpected error for user %d: %v", u.TgID, err)
		return c.Send(i18n.T(u.Lang, "err_internal"), mainMenu(u.Lang, u.Role))
	}

	// New sub: launch the per-user mtg instance now.
	if !extended {
		if err := mtgmgr.Provision(ctx, port, secretHex); err != nil {
			log.Printf("redeem: provision mtg port=%d: %v", port, err)
		}
	}

	// Live-add to XRay (debounced restart).
	b.xray.ScheduleReload("redeem")

	planLabel := i18n.PlanLabel(u.Lang, sub.PlanDays)
	expiry := formatExpiry(sub.ExpiresAt)

	var msg string
	if extended {
		msg = i18n.F(u.Lang, "code_ok_extend", planLabel, expiry)
	} else {
		msg = i18n.F(u.Lang, "code_ok_new", planLabel, expiry)
	}
	if err := c.Send(msg, mainMenu(u.Lang, u.Role), tele.ModeHTML); err != nil {
		return err
	}

	// Send the MTProto link inline — that's what 90% of users actually need.
	// We also append a small inline button so they can grab the Reality (full
	// VPN) config if they want voice/video calls.
	return b.sendActivatedLinks(ctx, c, u, sub)
}

// sendActivatedLinks emits one ready-to-tap MTProto link plus an inline button
// that points to the Reality config. Designed so newly-activated users don't
// have to navigate menus to find their proxy.
func (b *Bot) sendActivatedLinks(ctx context.Context, c tele.Context, u *db.User, sub *db.Subscription) error {
	secretB64 := mtgmgr.SecretToBase64(sub.MTGSecret)
	if sub.MTGPort == 0 || secretB64 == "" {
		return c.Send(i18n.T(u.Lang, "err_not_provisioned"), mainMenu(u.Lang, u.Role))
	}

	allDomains, err := db.ListActiveDomains(ctx)
	if err != nil {
		return err
	}
	chosen := pickPerUserDomains(allDomains, u.TgID)

	var lines []string
	for _, d := range chosen {
		link := fmt.Sprintf("https://t.me/proxy?server=%s&port=%d&secret=%s",
			d, sub.MTGPort, secretB64)
		lines = append(lines, fmt.Sprintf("• <a href=\"%s\">%s</a>", link, d))
	}
	ipLink := fmt.Sprintf("https://t.me/proxy?server=%s&port=%d&secret=%s",
		b.cfg.ServerIP, sub.MTGPort, secretB64)
	lines = append(lines, fmt.Sprintf("\n🌐 <a href=\"%s\">IP: %s</a>", ipLink, b.cfg.ServerIP))

	body := i18n.F(u.Lang, "mtproto_explain", strings.Join(lines, "\n"))

	// Add a Reality button alongside the MTProto links.
	rm := &tele.ReplyMarkup{}
	rm.Inline(rm.Row(rm.Data(i18n.T(u.Lang, "config_reality"), "cfg_reality")))

	return c.Send(body, rm, tele.ModeHTML, tele.NoPreview)
}

func (b *Bot) showStatus(ctx context.Context, c tele.Context, u *db.User) error {
	sub, err := db.GetActiveSub(ctx, u.TgID)
	if err != nil {
		return err
	}
	if sub == nil || time.Now().After(sub.ExpiresAt) {
		return c.Send(i18n.T(u.Lang, "no_sub"), mainMenu(u.Lang, u.Role))
	}
	daysLeft := int(time.Until(sub.ExpiresAt).Hours() / 24)
	if daysLeft < 0 {
		daysLeft = 0
	}
	return c.Send(
		i18n.F(u.Lang, "sub_status",
			i18n.PlanLabel(u.Lang, sub.PlanDays),
			formatExpiry(sub.ExpiresAt),
			daysLeft,
		),
		mainMenu(u.Lang, u.Role),
		tele.ModeHTML,
	)
}

func (b *Bot) showConfigsPicker(ctx context.Context, c tele.Context, u *db.User) error {
	sub, err := db.GetActiveSub(ctx, u.TgID)
	if err != nil {
		return err
	}
	if sub == nil || time.Now().After(sub.ExpiresAt) {
		return c.Send(i18n.T(u.Lang, "no_sub"), mainMenu(u.Lang, u.Role))
	}
	return c.Send(i18n.T(u.Lang, "configs_header"), configsPicker(u.Lang), tele.ModeHTML)
}

func (b *Bot) cbConfigMTProto(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	sub, err := db.GetActiveSub(ctx, u.TgID)
	if err != nil {
		return err
	}
	if sub == nil || time.Now().After(sub.ExpiresAt) {
		return c.Send(i18n.T(u.Lang, "no_sub"), mainMenu(u.Lang, u.Role))
	}

	if sub.MTGPort == 0 || sub.MTGSecret == "" {
		return c.Send(i18n.T(u.Lang, "err_not_provisioned"), mainMenu(u.Lang, u.Role))
	}
	secretB64 := mtgmgr.SecretToBase64(sub.MTGSecret)
	if secretB64 == "" {
		return c.Send(i18n.T(u.Lang, "err_bad_secret"), mainMenu(u.Lang, u.Role))
	}

	allDomains, err := db.ListActiveDomains(ctx)
	if err != nil {
		return err
	}
	chosen := pickPerUserDomains(allDomains, u.TgID)

	var lines []string
	for _, d := range chosen {
		link := fmt.Sprintf("https://t.me/proxy?server=%s&port=%d&secret=%s",
			d, sub.MTGPort, secretB64)
		lines = append(lines, fmt.Sprintf("• <a href=\"%s\">%s</a>", link, d))
	}
	ipLink := fmt.Sprintf("https://t.me/proxy?server=%s&port=%d&secret=%s",
		b.cfg.ServerIP, sub.MTGPort, secretB64)
	lines = append(lines, fmt.Sprintf("\n🌐 <a href=\"%s\">IP: %s</a>", ipLink, b.cfg.ServerIP))

	body := i18n.F(u.Lang, "mtproto_explain", strings.Join(lines, "\n"))
	return c.Send(body, mainMenu(u.Lang, u.Role), tele.ModeHTML, tele.NoPreview)
}

func (b *Bot) cbConfigReality(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	sub, err := db.GetActiveSub(ctx, u.TgID)
	if err != nil {
		return err
	}
	if sub == nil || time.Now().After(sub.ExpiresAt) {
		return c.Send(i18n.T(u.Lang, "no_sub"), mainMenu(u.Lang, u.Role))
	}

	// Use the user's own deterministic subdomain (first from their zone picks).
	allDomains, err := db.ListActiveDomains(ctx)
	if err != nil {
		return err
	}
	host := b.cfg.ServerIP
	if chosen := pickPerUserDomains(allDomains, u.TgID); len(chosen) > 0 {
		host = chosen[0]
	}

	url := xray.VlessURL(
		sub.XrayUUID, host, 443,
		b.cfg.RealitySNI, b.cfg.RealityPubKey, sub.XrayShortID, sub.XrayEmail,
	)

	body := i18n.F(u.Lang, "reality_explain", url)
	if err := c.Send(body, mainMenu(u.Lang, u.Role), tele.ModeHTML); err != nil {
		return err
	}

	// QR
	png, err := qrcode.Encode(url, qrcode.Medium, 512)
	if err == nil {
		photo := &tele.Photo{File: tele.FromReader(bytes.NewReader(png))}
		_ = c.Send(photo)
	}
	return nil
}

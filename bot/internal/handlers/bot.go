package handlers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"proxybot/internal/codes"
	"proxybot/internal/config"
	"proxybot/internal/db"
	"proxybot/internal/i18n"
	"proxybot/internal/xray"

	tele "gopkg.in/telebot.v3"
)

type Bot struct {
	tb       *tele.Bot
	cfg      *config.Config
	state    *stateStore
	xray     *xray.Manager
	subCache *subCache
}

func New(tb *tele.Bot, cfg *config.Config, xm *xray.Manager) *Bot {
	return &Bot{
		tb:       tb,
		cfg:      cfg,
		state:    newStateStore(),
		xray:     xm,
		subCache: newSubCache(5 * time.Minute),
	}
}

// Register wires up all bot handlers.
func (b *Bot) Register() {
	tb := b.tb

	// Force-subscribe middleware: every update goes through the check.
	tb.Use(b.requireSubscription)

	// "I joined the channel" callback (handled even when not subscribed).
	tb.Handle(&tele.Btn{Unique: "check_sub"}, b.cbCheckSubscription)

	tb.Handle("/start", b.cmdStart)
	tb.Handle("/help", b.cmdStart)
	tb.Handle("/cancel", b.cmdCancel)

	// Language inline callbacks
	tb.Handle(&tele.Btn{Unique: "lang_ru"}, b.cbLang("ru"))
	tb.Handle(&tele.Btn{Unique: "lang_en"}, b.cbLang("en"))
	tb.Handle(&tele.Btn{Unique: "lang_ar"}, b.cbLang("ar"))

	// Generic cancel button
	tb.Handle(&tele.Btn{Unique: "cancel"}, b.cbCancel)

	// Configs picker
	tb.Handle(&tele.Btn{Unique: "cfg_mtproto"}, b.cbConfigMTProto)
	tb.Handle(&tele.Btn{Unique: "cfg_reality"}, b.cbConfigReality)

	// Reseller
	tb.Handle(&tele.Btn{Unique: "rs_gen"}, b.cbResellerGen)
	tb.Handle(&tele.Btn{Unique: "rs_codes"}, b.cbResellerCodes)
	tb.Handle(&tele.Btn{Unique: "rs_balance"}, b.cbResellerBalance)

	// Plan picks (reseller and owner)
	tb.Handle(&tele.Btn{Unique: "rs_plan"}, b.cbResellerPlan)
	tb.Handle(&tele.Btn{Unique: "ow_planc"}, b.cbOwnerCreditPlan)
	tb.Handle(&tele.Btn{Unique: "ow_plang"}, b.cbOwnerGenPlan)

	// Owner
	tb.Handle(&tele.Btn{Unique: "ow_credit"}, b.cbOwnerCredit)
	tb.Handle(&tele.Btn{Unique: "ow_role"}, b.cbOwnerRole)
	tb.Handle(&tele.Btn{Unique: "ow_gen"}, b.cbOwnerGen)
	tb.Handle(&tele.Btn{Unique: "ow_stats"}, b.cbOwnerStats)
	tb.Handle(&tele.Btn{Unique: "ow_ban"}, b.cbOwnerBan)
	tb.Handle(&tele.Btn{Unique: "ow_rotate"}, b.cbOwnerRotate)

	// Plain text fallback (also handles button presses on reply keyboards)
	tb.Handle(tele.OnText, b.onText)
}

// ----- helpers -----

// resolveUser fetches the user, ensuring it exists in DB. Returns nil if banned.
func (b *Bot) resolveUser(ctx context.Context, c tele.Context) (*db.User, error) {
	from := c.Sender()
	lang := i18n.NormalizeLang(from.LanguageCode)
	u, _, err := db.UpsertUser(ctx, from.ID, from.Username, lang, b.cfg.OwnerIDs)
	if err != nil {
		return nil, err
	}
	if u.IsBanned {
		_ = c.Send(i18n.T(u.Lang, "banned"))
		return nil, nil
	}
	return u, nil
}

func (b *Bot) sendMain(c tele.Context, u *db.User, text string) error {
	return c.Send(text, mainMenu(u.Lang, u.Role), tele.ModeHTML)
}

// matchesAny returns true if `text` equals any localized version of the key.
func matchesAny(text, key string) bool {
	for lang := range []string{"ru", "en", "ar"} {
		_ = lang
	}
	for _, lang := range i18n.AvailableLangs {
		if text == i18n.T(lang, key) {
			return true
		}
	}
	return false
}

func (b *Bot) cmdStart(c tele.Context) error {
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	greeting := i18n.F(u.Lang, "welcome", b.cfg.ServiceName)
	return c.Send(greeting, mainMenu(u.Lang, u.Role), tele.ModeHTML)
}

func (b *Bot) cmdCancel(c tele.Context) error {
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	b.state.clear(u.TgID)
	return c.Send(i18n.T(u.Lang, "cancelled"), mainMenu(u.Lang, u.Role))
}

func (b *Bot) cbCancel(c tele.Context) error {
	_ = c.Respond()
	return b.cmdCancel(c)
}

func (b *Bot) cbLang(lang string) tele.HandlerFunc {
	return func(c tele.Context) error {
		_ = c.Respond()
		ctx := context.Background()
		from := c.Sender()
		if err := db.SetLang(ctx, from.ID, lang); err != nil {
			return err
		}
		u, err := db.GetUser(ctx, from.ID)
		if err != nil || u == nil {
			return err
		}
		_ = c.Delete()
		return c.Send(i18n.F(u.Lang, "welcome", b.cfg.ServiceName), mainMenu(u.Lang, u.Role), tele.ModeHTML)
	}
}

// onText routes plain text — either a state-machine input or a reply-keyboard button.
func (b *Bot) onText(c tele.Context) error {
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}

	text := strings.TrimSpace(c.Text())

	// Auto-redeem: if the message contains a 16-char activation code (in any
	// surrounding text), try to redeem it directly. This skips the "tap button →
	// paste code" two-step flow. We only do this when the bot isn't waiting for
	// numeric input (UID / quantity).
	st := b.state.get(u.TgID)
	if st.Kind == stateNone || st.Kind == stateAwaitCode {
		if code := codes.ExtractCode(text); code != "" {
			b.state.clear(u.TgID)
			return b.handleRedeem(ctx, c, u, code)
		}
	}

	// State-machine takes precedence after the auto-redeem check.
	if st.Kind != stateNone {
		return b.handleStateInput(ctx, c, u, st, text)
	}

	switch {
	case matchesAny(text, "btn_redeem"):
		b.state.set(u.TgID, userState{Kind: stateAwaitCode})
		return c.Send(i18n.T(u.Lang, "ask_code"), cancelOnly(u.Lang))
	case matchesAny(text, "btn_status"):
		return b.showStatus(ctx, c, u)
	case matchesAny(text, "btn_configs"):
		return b.showConfigsPicker(ctx, c, u)
	case matchesAny(text, "btn_lang"):
		return c.Send(i18n.T(u.Lang, "choose_lang"), langPicker())
	case matchesAny(text, "btn_support"):
		return c.Send(i18n.F(u.Lang, "support_msg", b.cfg.SupportUsername))
	case matchesAny(text, "btn_reseller"):
		if u.Role != "reseller" && u.Role != "owner" {
			return c.Send(i18n.T(u.Lang, "unknown_command"))
		}
		return b.showResellerMenu(ctx, c, u)
	case matchesAny(text, "btn_owner"):
		if u.Role != "owner" {
			return c.Send(i18n.T(u.Lang, "unknown_command"))
		}
		return c.Send(i18n.T(u.Lang, "owner_menu"), ownerMenu(u.Lang), tele.ModeHTML)
	}
	return c.Send(i18n.T(u.Lang, "unknown_command"))
}

// handleStateInput dispatches text input that the bot is waiting for.
func (b *Bot) handleStateInput(ctx context.Context, c tele.Context, u *db.User, st userState, text string) error {
	switch st.Kind {
	case stateAwaitCode:
		b.state.clear(u.TgID)
		return b.handleRedeem(ctx, c, u, text)
	case stateAwaitOwnerCreditUID:
		uid, ok := parseInt64(text)
		if !ok {
			return c.Send(i18n.T(u.Lang, "ask_invalid_int"))
		}
		target, err := db.GetUser(ctx, uid)
		if err != nil {
			return err
		}
		if target == nil {
			b.state.clear(u.TgID)
			return c.Send(i18n.T(u.Lang, "user_not_found"), mainMenu(u.Lang, u.Role))
		}
		// Promote target to reseller if not already, then ask plan.
		if target.Role != "reseller" && target.Role != "owner" {
			if err := db.SetRole(ctx, uid, "reseller", u.TgID); err != nil {
				return err
			}
		}
		b.state.set(u.TgID, userState{Kind: stateAwaitOwnerCreditQty, UID: uid})
		return c.Send(i18n.T(u.Lang, "pick_plan"), b.creditPlanPicker(u.Lang))
	case stateAwaitOwnerCreditQty:
		qty, ok := parseInt64(text)
		if !ok || qty <= 0 || qty > 10000 {
			return c.Send(i18n.T(u.Lang, "ask_invalid_int"))
		}
		if err := db.CreditReseller(ctx, st.UID, st.PlanDays, int(qty), u.TgID); err != nil {
			return err
		}
		b.state.clear(u.TgID)
		msg := i18n.F(u.Lang, "credit_ok", int(qty), i18n.PlanLabel(u.Lang, st.PlanDays), st.UID)
		return c.Send(msg, mainMenu(u.Lang, u.Role), tele.ModeHTML)
	case stateAwaitOwnerRoleUID:
		uid, ok := parseInt64(text)
		if !ok {
			return c.Send(i18n.T(u.Lang, "ask_invalid_int"))
		}
		target, err := db.GetUser(ctx, uid)
		if err != nil {
			return err
		}
		if target == nil {
			b.state.clear(u.TgID)
			return c.Send(i18n.T(u.Lang, "user_not_found"), mainMenu(u.Lang, u.Role))
		}
		newRole := "reseller"
		if target.Role == "reseller" {
			newRole = "user"
		}
		if err := db.SetRole(ctx, uid, newRole, u.TgID); err != nil {
			return err
		}
		b.state.clear(u.TgID)
		return c.Send(i18n.F(u.Lang, "role_set", newRole), mainMenu(u.Lang, u.Role), tele.ModeHTML)
	case stateAwaitOwnerBanUID:
		uid, ok := parseInt64(text)
		if !ok {
			return c.Send(i18n.T(u.Lang, "ask_invalid_int"))
		}
		target, err := db.GetUser(ctx, uid)
		if err != nil {
			return err
		}
		if target == nil {
			b.state.clear(u.TgID)
			return c.Send(i18n.T(u.Lang, "user_not_found"), mainMenu(u.Lang, u.Role))
		}
		newBan := !target.IsBanned
		if err := db.SetBanned(ctx, uid, newBan, u.TgID); err != nil {
			return err
		}
		b.state.clear(u.TgID)
		key := "ban_ok"
		if !newBan {
			key = "unban_ok"
		}
		return c.Send(i18n.F(u.Lang, key, uid), mainMenu(u.Lang, u.Role), tele.ModeHTML)
	}
	return nil
}

func parseInt64(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	var n int64
	for i, ch := range s {
		if i == 0 && ch == '-' {
			continue
		}
		if ch < '0' || ch > '9' {
			return 0, false
		}
	}
	_, err := fmt.Sscanf(s, "%d", &n)
	if err != nil {
		return 0, false
	}
	return n, true
}

// formatExpiry returns "YYYY-MM-DD HH:MM UTC".
func formatExpiry(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04 UTC")
}

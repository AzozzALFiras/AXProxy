package handlers

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"proxybot/internal/codes"
	"proxybot/internal/db"
	"proxybot/internal/i18n"

	tele "gopkg.in/telebot.v3"
)

func (b *Bot) showResellerMenu(ctx context.Context, c tele.Context, u *db.User) error {
	bal, err := db.GetBalance(ctx, u.TgID)
	if err != nil {
		return err
	}
	header := i18n.F(u.Lang, "reseller_menu",
		bal.Plan30, bal.Sold30,
		bal.Plan90, bal.Sold90,
		bal.Plan180, bal.Sold180,
		bal.Plan365, bal.Sold365,
	)
	return c.Send(header, resellerMenu(u.Lang), tele.ModeHTML)
}

func (b *Bot) cbResellerBalance(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "reseller" && u.Role != "owner" {
		return nil
	}
	return b.showResellerMenu(ctx, c, u)
}

// cbResellerGen prompts the reseller to pick a plan; we then deduct from balance and emit a code.
func (b *Bot) cbResellerGen(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "reseller" && u.Role != "owner" {
		return nil
	}
	rm := &tele.ReplyMarkup{}
	rm.Inline(
		rm.Row(rm.Data(i18n.T(u.Lang, "plan_30"), "rs_plan", "30")),
		rm.Row(rm.Data(i18n.T(u.Lang, "plan_90"), "rs_plan", "90")),
		rm.Row(rm.Data(i18n.T(u.Lang, "plan_180"), "rs_plan", "180")),
		rm.Row(rm.Data(i18n.T(u.Lang, "plan_365"), "rs_plan", "365")),
		rm.Row(rm.Data(i18n.T(u.Lang, "btn_cancel"), "cancel")),
	)
	return c.Send(i18n.T(u.Lang, "pick_plan"), rm)
}

func (b *Bot) cbResellerPlan(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "reseller" && u.Role != "owner" {
		return nil
	}
	planDays, err := strconv.Atoi(c.Data())
	if err != nil {
		return err
	}

	// Owner gets free codes (no balance check).
	if u.Role != "owner" {
		ok, err := db.DebitReseller(ctx, u.TgID, planDays)
		if err != nil {
			return err
		}
		if !ok {
			return c.Send(i18n.T(u.Lang, "no_balance"), mainMenu(u.Lang, u.Role))
		}
	}

	code := codes.Generate()
	if err := db.CreateCode(ctx, code, planDays, u.TgID); err != nil {
		return err
	}

	msg := i18n.F(u.Lang, "code_generated", code, i18n.PlanLabel(u.Lang, planDays))
	return c.Send(msg, mainMenu(u.Lang, u.Role), tele.ModeHTML)
}

func (b *Bot) cbResellerCodes(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "reseller" && u.Role != "owner" {
		return nil
	}
	rows, err := db.ListMyCodes(ctx, u.TgID, 20)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return c.Send(i18n.T(u.Lang, "my_codes_empty"), mainMenu(u.Lang, u.Role))
	}
	var b2 strings.Builder
	for _, r := range rows {
		status := "🟢"
		if r.UsedBy != nil {
			status = "🔴"
		}
		fmt.Fprintf(&b2, "%s <code>%s</code> · %s · %s\n",
			status, r.Code, i18n.PlanLabel(u.Lang, r.PlanDays),
			r.CreatedAt.UTC().Format("2006-01-02"))
		_ = time.Now
	}
	body := i18n.F(u.Lang, "my_codes_header", len(rows), b2.String())
	return c.Send(body, mainMenu(u.Lang, u.Role), tele.ModeHTML)
}

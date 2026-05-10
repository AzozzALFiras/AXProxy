package handlers

import (
	"context"
	"strconv"

	"proxybot/internal/codes"
	"proxybot/internal/db"
	"proxybot/internal/i18n"
	"proxybot/internal/mtproto"

	tele "gopkg.in/telebot.v3"
)

func (b *Bot) creditPlanPicker(lang string) *tele.ReplyMarkup {
	rm := &tele.ReplyMarkup{}
	rm.Inline(
		rm.Row(rm.Data(i18n.T(lang, "plan_30"), "ow_planc", "30")),
		rm.Row(rm.Data(i18n.T(lang, "plan_90"), "ow_planc", "90")),
		rm.Row(rm.Data(i18n.T(lang, "plan_180"), "ow_planc", "180")),
		rm.Row(rm.Data(i18n.T(lang, "plan_365"), "ow_planc", "365")),
		rm.Row(rm.Data(i18n.T(lang, "btn_cancel"), "cancel")),
	)
	return rm
}

func (b *Bot) cbOwnerCredit(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "owner" {
		return nil
	}
	b.state.set(u.TgID, userState{Kind: stateAwaitOwnerCreditUID})
	return c.Send(i18n.T(u.Lang, "ask_user_id"), cancelOnly(u.Lang))
}

func (b *Bot) cbOwnerCreditPlan(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "owner" {
		return nil
	}
	st := b.state.get(u.TgID)
	if st.Kind != stateAwaitOwnerCreditQty {
		return nil
	}
	planDays, err := strconv.Atoi(c.Data())
	if err != nil {
		return err
	}
	st.PlanDays = planDays
	b.state.set(u.TgID, st)
	return c.Send(i18n.T(u.Lang, "ask_qty"), cancelOnly(u.Lang))
}

func (b *Bot) cbOwnerRole(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "owner" {
		return nil
	}
	b.state.set(u.TgID, userState{Kind: stateAwaitOwnerRoleUID})
	return c.Send(i18n.T(u.Lang, "ask_user_id"), cancelOnly(u.Lang))
}

func (b *Bot) cbOwnerBan(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "owner" {
		return nil
	}
	b.state.set(u.TgID, userState{Kind: stateAwaitOwnerBanUID})
	return c.Send(i18n.T(u.Lang, "ask_ban_id"), cancelOnly(u.Lang))
}

func (b *Bot) cbOwnerStats(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "owner" {
		return nil
	}
	s, err := db.GetStats(ctx)
	if err != nil {
		return err
	}
	return c.Send(
		i18n.F(u.Lang, "stats_msg",
			s.Users, s.Resellers, s.ActiveSubs, s.TotalSubs, s.CodesTotal, s.CodesUsed,
		),
		mainMenu(u.Lang, u.Role),
	)
}

func (b *Bot) cbOwnerGen(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "owner" {
		return nil
	}
	rm := &tele.ReplyMarkup{}
	rm.Inline(
		rm.Row(rm.Data(i18n.T(u.Lang, "plan_30"), "ow_plang", "30")),
		rm.Row(rm.Data(i18n.T(u.Lang, "plan_90"), "ow_plang", "90")),
		rm.Row(rm.Data(i18n.T(u.Lang, "plan_180"), "ow_plang", "180")),
		rm.Row(rm.Data(i18n.T(u.Lang, "plan_365"), "ow_plang", "365")),
		rm.Row(rm.Data(i18n.T(u.Lang, "btn_cancel"), "cancel")),
	)
	return c.Send(i18n.T(u.Lang, "pick_plan"), rm)
}

func (b *Bot) cbOwnerGenPlan(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "owner" {
		return nil
	}
	planDays, err := strconv.Atoi(c.Data())
	if err != nil {
		return err
	}
	code := codes.Generate()
	if err := db.CreateCode(ctx, code, planDays, u.TgID); err != nil {
		return err
	}
	msg := i18n.F(u.Lang, "code_generated", code, i18n.PlanLabel(u.Lang, planDays))
	return c.Send(msg, mainMenu(u.Lang, u.Role), tele.ModeHTML)
}

func (b *Bot) cbOwnerRotate(c tele.Context) error {
	_ = c.Respond()
	ctx := context.Background()
	u, err := b.resolveUser(ctx, c)
	if err != nil || u == nil {
		return err
	}
	if u.Role != "owner" {
		return nil
	}
	if err := mtproto.Rotate(ctx); err != nil {
		return c.Send("rotate failed: " + err.Error())
	}
	return c.Send(i18n.T(u.Lang, "secret_rotated"), mainMenu(u.Lang, u.Role))
}

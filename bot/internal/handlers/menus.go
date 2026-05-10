package handlers

import (
	"proxybot/internal/i18n"

	tele "gopkg.in/telebot.v3"
)

// mainMenu returns the main reply keyboard for a user.
func mainMenu(lang, role string) *tele.ReplyMarkup {
	rm := &tele.ReplyMarkup{ResizeKeyboard: true}
	rows := []tele.Row{
		rm.Row(rm.Text(i18n.T(lang, "btn_redeem")), rm.Text(i18n.T(lang, "btn_status"))),
		rm.Row(rm.Text(i18n.T(lang, "btn_configs")), rm.Text(i18n.T(lang, "btn_support"))),
	}
	if role == "reseller" || role == "owner" {
		rows = append(rows, rm.Row(rm.Text(i18n.T(lang, "btn_reseller"))))
	}
	if role == "owner" {
		rows = append(rows, rm.Row(rm.Text(i18n.T(lang, "btn_owner"))))
	}
	rows = append(rows, rm.Row(rm.Text(i18n.T(lang, "btn_lang"))))
	rm.Reply(rows...)
	return rm
}

// langPicker returns inline buttons for choosing a language.
func langPicker() *tele.ReplyMarkup {
	rm := &tele.ReplyMarkup{}
	var btns []tele.Btn
	for _, l := range i18n.AvailableLangs {
		btns = append(btns, rm.Data(i18n.LangName(l), "lang_"+l))
	}
	rm.Inline(rm.Row(btns...))
	return rm
}

// planPicker returns inline buttons for choosing a plan, with given callback prefix.
// The data format is "<prefix>:<days>".
func planPicker(lang, prefix string) *tele.ReplyMarkup {
	rm := &tele.ReplyMarkup{}
	rm.Inline(
		rm.Row(rm.Data(i18n.T(lang, "plan_30"), prefix+":30")),
		rm.Row(rm.Data(i18n.T(lang, "plan_90"), prefix+":90")),
		rm.Row(rm.Data(i18n.T(lang, "plan_180"), prefix+":180")),
		rm.Row(rm.Data(i18n.T(lang, "plan_365"), prefix+":365")),
		rm.Row(rm.Data(i18n.T(lang, "btn_cancel"), "cancel")),
	)
	return rm
}

// configsPicker returns inline buttons for picking which connection method to view.
func configsPicker(lang string) *tele.ReplyMarkup {
	rm := &tele.ReplyMarkup{}
	rm.Inline(
		rm.Row(rm.Data(i18n.T(lang, "config_mtproto"), "cfg_mtproto")),
		rm.Row(rm.Data(i18n.T(lang, "config_reality"), "cfg_reality")),
	)
	return rm
}

// resellerMenu returns inline buttons inside the reseller panel.
func resellerMenu(lang string) *tele.ReplyMarkup {
	rm := &tele.ReplyMarkup{}
	rm.Inline(
		rm.Row(rm.Data(i18n.T(lang, "btn_gen_code"), "rs_gen")),
		rm.Row(rm.Data(i18n.T(lang, "btn_my_codes"), "rs_codes"), rm.Data(i18n.T(lang, "btn_balance"), "rs_balance")),
	)
	return rm
}

// ownerMenu returns inline buttons inside the owner panel.
func ownerMenu(lang string) *tele.ReplyMarkup {
	rm := &tele.ReplyMarkup{}
	rm.Inline(
		rm.Row(rm.Data(i18n.T(lang, "btn_credit"), "ow_credit")),
		rm.Row(rm.Data(i18n.T(lang, "btn_set_role"), "ow_role")),
		rm.Row(rm.Data(i18n.T(lang, "btn_owner_gen"), "ow_gen")),
		rm.Row(rm.Data(i18n.T(lang, "btn_stats"), "ow_stats"), rm.Data(i18n.T(lang, "btn_ban"), "ow_ban")),
		rm.Row(rm.Data(i18n.T(lang, "btn_rotate"), "ow_rotate")),
	)
	return rm
}

// cancelOnly returns a single-row inline keyboard with a Cancel button.
func cancelOnly(lang string) *tele.ReplyMarkup {
	rm := &tele.ReplyMarkup{}
	rm.Inline(rm.Row(rm.Data(i18n.T(lang, "btn_cancel"), "cancel")))
	return rm
}

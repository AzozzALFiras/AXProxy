package cron

import (
	"context"
	"log"
	"time"

	"proxybot/internal/db"
	"proxybot/internal/i18n"
	"proxybot/internal/mtgmgr"
	"proxybot/internal/mtproto"
	"proxybot/internal/tracker"
	"proxybot/internal/xray"

	tele "gopkg.in/telebot.v3"
)

func Run(ctx context.Context, tb *tele.Bot, xm *xray.Manager) {
	t := time.NewTicker(60 * time.Second)
	defer t.Stop()
	log.Println("cron: started")
	tick(ctx, tb, xm)
	for {
		select {
		case <-ctx.Done():
			log.Println("cron: stopping")
			return
		case <-t.C:
			tick(ctx, tb, xm)
		}
	}
}

func tick(ctx context.Context, tb *tele.Bot, xm *xray.Manager) {
	expireSubs(ctx, tb, xm)
	notifyExpiring(ctx, tb)
	maybeRotateSecret(ctx)
	tracker.Tick(ctx, tb)
}

func expireSubs(ctx context.Context, tb *tele.Bot, xm *xray.Manager) {
	expired, err := db.ExpireDue(ctx)
	if err != nil {
		log.Printf("cron: expire due: %v", err)
		return
	}
	if len(expired) == 0 {
		return
	}
	log.Printf("cron: expired %d subs", len(expired))
	xm.ScheduleReload("expire")
	for _, e := range expired {
		// Tear down per-user mtg instance and free its port.
		if e.MTGPort > 0 {
			if err := mtgmgr.Deprovision(ctx, e.MTGPort); err != nil {
				log.Printf("cron: deprovision port %d: %v", e.MTGPort, err)
			}
			if err := mtgmgr.ReleasePort(ctx, e.MTGPort); err != nil {
				log.Printf("cron: release port %d: %v", e.MTGPort, err)
			}
		}
		u, err := db.GetUser(ctx, e.UserID)
		if err != nil || u == nil {
			continue
		}
		_, _ = tb.Send(&tele.User{ID: e.UserID}, i18n.T(u.Lang, "expired"))
	}
}

func notifyExpiring(ctx context.Context, tb *tele.Bot) {
	soon3, soon1, err := db.DueNotifications(ctx)
	if err != nil {
		log.Printf("cron: due notifications: %v", err)
		return
	}
	for _, t := range soon3 {
		u, _ := db.GetUser(ctx, t.UserID)
		if u == nil {
			continue
		}
		if _, err := tb.Send(&tele.User{ID: t.UserID}, i18n.T(u.Lang, "expire_3day")); err == nil {
			_ = db.MarkNotified(ctx, t.SubID, "3day")
		}
	}
	for _, t := range soon1 {
		u, _ := db.GetUser(ctx, t.UserID)
		if u == nil {
			continue
		}
		if _, err := tb.Send(&tele.User{ID: t.UserID}, i18n.T(u.Lang, "expire_1day")); err == nil {
			_ = db.MarkNotified(ctx, t.SubID, "1day")
		}
	}
}

func maybeRotateSecret(ctx context.Context) {
	var nextRotation time.Time
	var s string
	err := db.Pool.QueryRow(ctx,
		"SELECT secret_b64, COALESCE(next_rotation_at, NOW()+INTERVAL '7 days') FROM mtproto_secret WHERE id=1",
	).Scan(&s, &nextRotation)
	if err != nil {
		log.Printf("cron: read mtproto_secret: %v", err)
		return
	}
	if time.Now().Before(nextRotation) {
		return
	}
	log.Println("cron: rotating MTProto secret")
	if err := mtproto.Rotate(ctx); err != nil {
		log.Printf("cron: rotate failed: %v", err)
		return
	}
	log.Println("cron: rotation OK")
}

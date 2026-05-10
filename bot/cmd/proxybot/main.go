package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"proxybot/internal/config"
	"proxybot/internal/cron"
	"proxybot/internal/db"
	"proxybot/internal/handlers"
	"proxybot/internal/xray"

	tele "gopkg.in/telebot.v3"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	cfg := config.Load()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := db.Init(ctx, cfg.DBDSN); err != nil {
		log.Fatalf("db init: %v", err)
	}
	defer db.Close()

	xm := xray.NewManager(
		cfg.XRayConfigPath,
		cfg.RealityPrivKey,
		cfg.RealityPubKey,
		cfg.RealityShortID,
		cfg.RealityDest,
		cfg.RealitySNI,
	)

	pref := tele.Settings{
		Token:     cfg.BotToken,
		Poller:    &tele.LongPoller{Timeout: 10 * time.Second},
		ParseMode: tele.ModeHTML,
	}
	tb, err := tele.NewBot(pref)
	if err != nil {
		log.Fatalf("new bot: %v", err)
	}

	h := handlers.New(tb, cfg, xm)
	h.Register()

	// Cron in background.
	go cron.Run(ctx, tb, xm)

	// Initial xray rebuild (in case DB has subscribers from previous runs).
	if err := xm.Rebuild(ctx); err == nil {
		_ = exec.Command("systemctl", "restart", "proxybot-xray").Run()
	}

	// Graceful shutdown.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		log.Println("main: shutting down")
		tb.Stop()
		cancel()
	}()

	log.Println("bot: starting long-poll")
	tb.Start()
}

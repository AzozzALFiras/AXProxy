package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"proxybot/internal/db"
	"proxybot/internal/i18n"

	tele "gopkg.in/telebot.v3"
)

// subCacheEntry caches whether a user is subscribed to the required channel.
// We re-check on a TTL because Telegram rate-limits `getChatMember` and we
// don't want to call it on every single message.
type subCacheEntry struct {
	subscribed bool
	expiry     time.Time
}

// subCache is the per-bot subscription cache.
type subCache struct {
	mu   sync.RWMutex
	data map[int64]subCacheEntry
	ttl  time.Duration
}

func newSubCache(ttl time.Duration) *subCache {
	return &subCache{data: make(map[int64]subCacheEntry), ttl: ttl}
}

func (c *subCache) get(uid int64) (subscribed, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, exists := c.data[uid]
	if !exists || time.Now().After(e.expiry) {
		return false, false
	}
	return e.subscribed, true
}

func (c *subCache) set(uid int64, subscribed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[uid] = subCacheEntry{subscribed: subscribed, expiry: time.Now().Add(c.ttl)}
}

func (c *subCache) invalidate(uid int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.data, uid)
}

// requireSubscription enforces channel membership for every update. Owner is
// NOT exempt — they're the channel's creator anyway, so the membership check
// passes naturally for them. If the membership API call errors out (e.g. bot
// not yet admin in the channel), we fail open so users aren't locked out.
func (b *Bot) requireSubscription(next tele.HandlerFunc) tele.HandlerFunc {
	return func(c tele.Context) error {
		if b.cfg.RequiredChannel == "" {
			return next(c)
		}
		from := c.Sender()
		if from == nil {
			return next(c)
		}
		// Always allow the "I joined" check to come through (it does its own
		// fresh check and invalidates the cache).
		if cb := c.Callback(); cb != nil && cb.Unique == "check_sub" {
			return next(c)
		}

		if subscribed, hit := b.subCache.get(from.ID); hit {
			if subscribed {
				return next(c)
			}
			return b.sendJoinPrompt(c)
		}

		ok, err := b.isSubscribed(from.ID)
		if err != nil {
			log.Printf("middleware: cannot verify channel membership for %d: %v", from.ID, err)
			return next(c) // fail open
		}
		b.subCache.set(from.ID, ok)
		if ok {
			return next(c)
		}
		return b.sendJoinPrompt(c)
	}
}

// isSubscribed checks whether userID is a member of the required channel.
// We call the Bot API directly because telebot.v3's ChatMemberOf strips the
// "@" from public-channel usernames and the API rejects that with
// "chat not found".
func (b *Bot) isSubscribed(userID int64) (bool, error) {
	chatRef := b.cfg.RequiredChannel
	if !strings.HasPrefix(chatRef, "@") && !strings.HasPrefix(chatRef, "-") {
		chatRef = "@" + chatRef
	}
	api := fmt.Sprintf(
		"https://api.telegram.org/bot%s/getChatMember?chat_id=%s&user_id=%d",
		b.cfg.BotToken, url.QueryEscape(chatRef), userID,
	)
	resp, err := http.Get(api)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}
	var out struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      struct {
			Status string `json:"status"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return false, err
	}
	if !out.OK {
		return false, fmt.Errorf("api: %s", out.Description)
	}
	switch out.Result.Status {
	case "creator", "administrator", "member":
		return true, nil
	}
	return false, nil
}

// sendJoinPrompt sends a trilingual (ru/en/ar) "please subscribe" prompt.
// New users haven't picked a language yet, and we don't want to guess wrong,
// so the prompt itself is multilingual; buttons too.
func (b *Bot) sendJoinPrompt(c tele.Context) error {
	ctx := context.Background()
	from := c.Sender()
	_, _, _ = db.UpsertUser(ctx, from.ID, from.Username, i18n.NormalizeLang(from.LanguageCode), b.cfg.OwnerIDs)

	channelHandle := strings.TrimPrefix(b.cfg.RequiredChannel, "@")
	channelTag := "@" + channelHandle

	body := fmt.Sprintf(
		"🔒 <b>%s</b>\n\n"+
			"🇷🇺 Чтобы пользоваться ботом, подпишитесь на канал %s, затем нажмите «✅».\n\n"+
			"🇬🇧 To use this bot, please join %s, then tap «✅».\n\n"+
			"🇸🇦 لاستخدام البوت، اشترك في القناة %s ثم اضغط «✅».",
		channelTag, channelTag, channelTag, channelTag,
	)

	rm := &tele.ReplyMarkup{}
	rm.Inline(
		rm.Row(rm.URL("📢 Subscribe / Подписаться / اشتراك", "https://t.me/"+channelHandle)),
		rm.Row(rm.Data("✅ Joined / Подписался / تم", "check_sub")),
	)
	return c.Send(body, rm, tele.ModeHTML)
}

// cbCheckSubscription re-runs the membership check (bypassing cache) and
// either lets the user in or repeats the join prompt.
func (b *Bot) cbCheckSubscription(c tele.Context) error {
	_ = c.Respond()
	from := c.Sender()
	if b.cfg.RequiredChannel == "" {
		_ = c.Delete()
		return b.cmdStart(c)
	}
	b.subCache.invalidate(from.ID)
	ok, err := b.isSubscribed(from.ID)
	if err != nil {
		log.Printf("check_sub: %v", err)
		_ = c.Delete()
		return b.cmdStart(c)
	}
	b.subCache.set(from.ID, ok)
	if !ok {
		return c.Respond(&tele.CallbackResponse{
			Text:      "❌ Not subscribed yet / Вы не подписались / لم تشترك بعد",
			ShowAlert: true,
		})
	}
	_ = c.Delete()
	return b.cmdStart(c)
}

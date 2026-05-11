package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var Pool *pgxpool.Pool

func Init(ctx context.Context, dsn string) error {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return err
	}
	cfg.MaxConns = 10
	cfg.MinConns = 2
	cfg.HealthCheckPeriod = 30 * time.Second
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	if err := p.Ping(ctx); err != nil {
		p.Close()
		return err
	}
	Pool = p
	return nil
}

func Close() {
	if Pool != nil {
		Pool.Close()
	}
}

// ---------- Users ----------

type User struct {
	TgID     int64
	Username string
	Role     string
	Lang     string
	IsBanned bool
}

// UpsertUser ensures the user exists. ownerIDs contains hardcoded admins; if tg_id is in
// that list and the user is new, role=owner.
func UpsertUser(ctx context.Context, tgID int64, username, lang string, ownerIDs []int64) (*User, bool, error) {
	row := Pool.QueryRow(ctx, "SELECT role, lang, is_banned FROM users WHERE tg_id=$1", tgID)
	var u User
	u.TgID = tgID
	u.Username = username
	err := row.Scan(&u.Role, &u.Lang, &u.IsBanned)
	if errors.Is(err, pgx.ErrNoRows) {
		role := "user"
		for _, o := range ownerIDs {
			if o == tgID {
				role = "owner"
				break
			}
		}
		u.Role = role
		u.Lang = lang
		_, err = Pool.Exec(ctx,
			"INSERT INTO users (tg_id, username, role, lang) VALUES ($1,$2,$3,$4)",
			tgID, username, role, lang)
		if err != nil {
			return nil, false, err
		}
		return &u, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	if username != "" {
		_, _ = Pool.Exec(ctx, "UPDATE users SET username=$1 WHERE tg_id=$2", username, tgID)
		u.Username = username
	}
	return &u, false, nil
}

func GetUser(ctx context.Context, tgID int64) (*User, error) {
	var u User
	err := Pool.QueryRow(ctx,
		"SELECT tg_id, COALESCE(username,''), role, lang, is_banned FROM users WHERE tg_id=$1",
		tgID,
	).Scan(&u.TgID, &u.Username, &u.Role, &u.Lang, &u.IsBanned)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func SetLang(ctx context.Context, tgID int64, lang string) error {
	_, err := Pool.Exec(ctx, "UPDATE users SET lang=$1 WHERE tg_id=$2", lang, tgID)
	return err
}

func SetRole(ctx context.Context, tgID int64, role string, actorID int64) error {
	_, err := Pool.Exec(ctx, "UPDATE users SET role=$1 WHERE tg_id=$2", role, tgID)
	if err != nil {
		return err
	}
	if role == "reseller" {
		_, _ = Pool.Exec(ctx,
			"INSERT INTO reseller_balance (reseller_id) VALUES ($1) ON CONFLICT DO NOTHING", tgID)
	}
	_ = Audit(ctx, actorID, "set_role", fmt.Sprintf("%d", tgID), role)
	return nil
}

func SetBanned(ctx context.Context, tgID int64, banned bool, actorID int64) error {
	_, err := Pool.Exec(ctx, "UPDATE users SET is_banned=$1 WHERE tg_id=$2", banned, tgID)
	if err != nil {
		return err
	}
	action := "ban"
	if !banned {
		action = "unban"
	}
	_ = Audit(ctx, actorID, action, fmt.Sprintf("%d", tgID), "")
	return nil
}

// ---------- Settings ----------

func GetSetting(ctx context.Context, key string) (string, error) {
	var v string
	err := Pool.QueryRow(ctx, "SELECT value FROM settings WHERE key=$1", key).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func SetSetting(ctx context.Context, key, value string) error {
	_, err := Pool.Exec(ctx,
		"INSERT INTO settings (key, value) VALUES ($1,$2) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value",
		key, value,
	)
	return err
}

// ---------- Domains ----------

func ListActiveDomains(ctx context.Context) ([]string, error) {
	rows, err := Pool.Query(ctx, "SELECT domain FROM domains WHERE is_active=TRUE ORDER BY use_count ASC, id ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func BumpDomain(ctx context.Context, domain string) {
	_, _ = Pool.Exec(ctx, "UPDATE domains SET use_count = use_count + 1 WHERE domain=$1", domain)
}

// ---------- MTProto secret ----------

func GetMTProtoSecret(ctx context.Context) (string, error) {
	var s string
	err := Pool.QueryRow(ctx, "SELECT secret_b64 FROM mtproto_secret WHERE id=1").Scan(&s)
	return s, err
}

func SetMTProtoSecret(ctx context.Context, b64 string, nextRotation time.Time) error {
	_, err := Pool.Exec(ctx,
		"UPDATE mtproto_secret SET secret_b64=$1, rotated_at=NOW(), next_rotation_at=$2 WHERE id=1",
		b64, nextRotation,
	)
	return err
}

// ---------- Reseller Balance ----------

type Balance struct {
	Plan30, Plan90, Plan180, Plan365 int
	Sold30, Sold90, Sold180, Sold365 int
}

func GetBalance(ctx context.Context, resellerID int64) (*Balance, error) {
	b := &Balance{}
	err := Pool.QueryRow(ctx,
		`SELECT plan_30, plan_90, plan_180, plan_365,
		        sold_30, sold_90, sold_180, sold_365
		 FROM reseller_balance WHERE reseller_id=$1`, resellerID,
	).Scan(&b.Plan30, &b.Plan90, &b.Plan180, &b.Plan365,
		&b.Sold30, &b.Sold90, &b.Sold180, &b.Sold365)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = Pool.Exec(ctx,
			"INSERT INTO reseller_balance (reseller_id) VALUES ($1) ON CONFLICT DO NOTHING", resellerID)
		return b, nil
	}
	return b, err
}

func CreditReseller(ctx context.Context, resellerID int64, planDays, qty int, actorID int64) error {
	col := fmt.Sprintf("plan_%d", planDays)
	_, _ = Pool.Exec(ctx,
		"INSERT INTO reseller_balance (reseller_id) VALUES ($1) ON CONFLICT DO NOTHING", resellerID)
	q := fmt.Sprintf(
		"UPDATE reseller_balance SET %s = %s + $1, updated_at=NOW() WHERE reseller_id=$2",
		col, col,
	)
	_, err := Pool.Exec(ctx, q, qty, resellerID)
	if err == nil {
		_ = Audit(ctx, actorID, "credit_reseller",
			fmt.Sprintf("%d", resellerID), fmt.Sprintf("%dd x%d", planDays, qty))
	}
	return err
}

// DebitReseller atomically deducts one unit. Returns true on success, false if no balance.
func DebitReseller(ctx context.Context, resellerID int64, planDays int) (bool, error) {
	tx, err := Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	colPlan := fmt.Sprintf("plan_%d", planDays)
	colSold := fmt.Sprintf("sold_%d", planDays)
	var bal int
	err = tx.QueryRow(ctx,
		fmt.Sprintf("SELECT %s FROM reseller_balance WHERE reseller_id=$1 FOR UPDATE", colPlan),
		resellerID).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if bal <= 0 {
		return false, nil
	}
	q := fmt.Sprintf(
		"UPDATE reseller_balance SET %s = %s - 1, %s = %s + 1, updated_at=NOW() WHERE reseller_id=$1",
		colPlan, colPlan, colSold, colSold,
	)
	_, err = tx.Exec(ctx, q, resellerID)
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// ---------- Codes ----------

func CreateCode(ctx context.Context, code string, planDays int, createdBy int64) error {
	_, err := Pool.Exec(ctx,
		"INSERT INTO codes (code, plan_days, created_by) VALUES ($1,$2,$3)",
		code, planDays, createdBy)
	return err
}

// RedeemAtomic atomically marks a code as used. Returns plan_days on success, or
// one of the sentinel errors below.
var (
	ErrCodeInvalid  = errors.New("code: invalid")
	ErrCodeUsed     = errors.New("code: already used")
	ErrCodeInactive = errors.New("code: inactive")
)

func RedeemAtomic(ctx context.Context, code string, userID int64) (int, error) {
	tx, err := Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var planDays int
	var usedBy *int64
	var isActive bool
	err = tx.QueryRow(ctx,
		"SELECT plan_days, used_by, is_active FROM codes WHERE code=$1 FOR UPDATE",
		code).Scan(&planDays, &usedBy, &isActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrCodeInvalid
	}
	if err != nil {
		return 0, err
	}
	if !isActive {
		return 0, ErrCodeInactive
	}
	if usedBy != nil {
		return 0, ErrCodeUsed
	}
	_, err = tx.Exec(ctx,
		"UPDATE codes SET used_by=$1, used_at=NOW() WHERE code=$2",
		userID, code)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return planDays, nil
}

type CodeRow struct {
	Code      string
	PlanDays  int
	CreatedAt time.Time
	UsedBy    *int64
	UsedAt    *time.Time
}

func ListMyCodes(ctx context.Context, resellerID int64, limit int) ([]CodeRow, error) {
	rows, err := Pool.Query(ctx,
		`SELECT code, plan_days, created_at, used_by, used_at
		 FROM codes WHERE created_by=$1 ORDER BY created_at DESC LIMIT $2`,
		resellerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CodeRow
	for rows.Next() {
		var c CodeRow
		if err := rows.Scan(&c.Code, &c.PlanDays, &c.CreatedAt, &c.UsedBy, &c.UsedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// ---------- Subscriptions ----------

type Subscription struct {
	ID          int
	UserID      int64
	Code        string
	PlanDays    int
	StartsAt    time.Time
	ExpiresAt   time.Time
	IsActive    bool
	XrayUUID    string
	XrayShortID string
	XrayEmail   string
	MTGPort     int
	MTGSecret   string
}

// RedeemAndActivate validates the code, marks it used, and creates or extends
// the user's subscription — all in a single transaction. If anything fails the
// code is NOT consumed. Returns (subscription, extended, err) where extended is
// true when an existing active sub was extended rather than a new one created.
func RedeemAndActivate(ctx context.Context, code string, userID int64,
	xrayUUID, xrayShortID, xrayEmail string,
	mtgPort int, mtgSecret string,
) (*Subscription, bool, error) {
	tx, err := Pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)

	// 1. Lock + validate the code.
	var planDays int
	var usedBy *int64
	var isActive bool
	err = tx.QueryRow(ctx,
		"SELECT plan_days, used_by, is_active FROM codes WHERE code=$1 FOR UPDATE",
		code).Scan(&planDays, &usedBy, &isActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, ErrCodeInvalid
	}
	if err != nil {
		return nil, false, err
	}
	if !isActive {
		return nil, false, ErrCodeInactive
	}
	if usedBy != nil {
		return nil, false, ErrCodeUsed
	}

	// 2. Mark code used.
	if _, err := tx.Exec(ctx,
		"UPDATE codes SET used_by=$1, used_at=NOW() WHERE code=$2",
		userID, code); err != nil {
		return nil, false, err
	}

	// 3. Either extend the user's active sub or create a new one.
	var existingID int
	err = tx.QueryRow(ctx,
		`SELECT id FROM subscriptions
		 WHERE user_id=$1 AND is_active=TRUE
		 ORDER BY expires_at DESC LIMIT 1`, userID,
	).Scan(&existingID)

	var sub Subscription
	if err == nil {
		// Extend existing sub. Use make_interval so we can pass days as int.
		if _, err := tx.Exec(ctx,
			`UPDATE subscriptions
			 SET expires_at = expires_at + make_interval(days => $1),
			     notified_3day=FALSE, notified_1day=FALSE
			 WHERE id=$2`, planDays, existingID); err != nil {
			return nil, false, err
		}
		err = tx.QueryRow(ctx,
			`SELECT id, user_id, COALESCE(code,''), plan_days, starts_at, expires_at, is_active,
			        COALESCE(xray_uuid::text,''), COALESCE(xray_short_id,''), COALESCE(xray_email,''),
			        COALESCE(mtg_port,0), COALESCE(mtg_secret,'')
			 FROM subscriptions WHERE id=$1`, existingID,
		).Scan(&sub.ID, &sub.UserID, &sub.Code, &sub.PlanDays, &sub.StartsAt, &sub.ExpiresAt,
			&sub.IsActive, &sub.XrayUUID, &sub.XrayShortID, &sub.XrayEmail,
			&sub.MTGPort, &sub.MTGSecret)
		if err != nil {
			return nil, false, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, false, err
		}
		return &sub, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}

	// Create new sub with both XRay and per-user MTProto credentials.
	err = tx.QueryRow(ctx,
		`INSERT INTO subscriptions
		   (user_id, code, plan_days, expires_at,
		    xray_uuid, xray_short_id, xray_email,
		    mtg_port, mtg_secret)
		 VALUES ($1, $2, $3, NOW() + make_interval(days => $3),
		         $4, $5, $6, $7, $8)
		 RETURNING id, user_id, COALESCE(code,''), plan_days, starts_at, expires_at, is_active,
		           xray_uuid::text, xray_short_id, xray_email,
		           COALESCE(mtg_port,0), COALESCE(mtg_secret,'')`,
		userID, code, planDays,
		xrayUUID, xrayShortID, xrayEmail,
		mtgPort, mtgSecret,
	).Scan(&sub.ID, &sub.UserID, &sub.Code, &sub.PlanDays, &sub.StartsAt, &sub.ExpiresAt,
		&sub.IsActive, &sub.XrayUUID, &sub.XrayShortID, &sub.XrayEmail, &sub.MTGPort, &sub.MTGSecret)
	if err != nil {
		return nil, false, err
	}
	// Bind the allocated port to this subscription in the pool.
	if _, err := tx.Exec(ctx,
		`UPDATE port_pool SET in_use = TRUE, sub_id = $1 WHERE port = $2`,
		sub.ID, mtgPort); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return &sub, false, nil
}

func GetActiveSub(ctx context.Context, userID int64) (*Subscription, error) {
	var s Subscription
	err := Pool.QueryRow(ctx,
		`SELECT id, user_id, COALESCE(code,''), plan_days, starts_at, expires_at, is_active,
		        COALESCE(xray_uuid::text,''), COALESCE(xray_short_id,''), COALESCE(xray_email,''),
		        COALESCE(mtg_port,0), COALESCE(mtg_secret,'')
		 FROM subscriptions
		 WHERE user_id=$1 AND is_active=TRUE
		 ORDER BY expires_at DESC LIMIT 1`, userID,
	).Scan(&s.ID, &s.UserID, &s.Code, &s.PlanDays, &s.StartsAt, &s.ExpiresAt, &s.IsActive,
		&s.XrayUUID, &s.XrayShortID, &s.XrayEmail, &s.MTGPort, &s.MTGSecret)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &s, err
}

type ActiveClient struct {
	UUID    string
	ShortID string
	Email   string
}

func ActiveXrayClients(ctx context.Context) ([]ActiveClient, error) {
	rows, err := Pool.Query(ctx,
		`SELECT xray_uuid::text, xray_short_id, xray_email FROM subscriptions
		 WHERE is_active=TRUE AND xray_uuid IS NOT NULL AND expires_at > NOW()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ActiveClient
	for rows.Next() {
		var c ActiveClient
		if err := rows.Scan(&c.UUID, &c.ShortID, &c.Email); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

type ExpiredSub struct {
	ID      int
	UserID  int64
	Email   string
	MTGPort int
}

func ExpireDue(ctx context.Context) ([]ExpiredSub, error) {
	rows, err := Pool.Query(ctx,
		`UPDATE subscriptions SET is_active=FALSE
		 WHERE is_active=TRUE AND expires_at <= NOW()
		 RETURNING id, user_id, COALESCE(xray_email,''), COALESCE(mtg_port,0)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExpiredSub
	for rows.Next() {
		var s ExpiredSub
		if err := rows.Scan(&s.ID, &s.UserID, &s.Email, &s.MTGPort); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

type NotifyTarget struct {
	SubID  int
	UserID int64
}

func DueNotifications(ctx context.Context) (soon3, soon1 []NotifyTarget, err error) {
	q := func(field, lo, hi string) ([]NotifyTarget, error) {
		rows, err := Pool.Query(ctx,
			`SELECT id, user_id FROM subscriptions
			 WHERE is_active=TRUE AND `+field+`=FALSE
			 AND expires_at > NOW() + INTERVAL '`+lo+`'
			 AND expires_at <= NOW() + INTERVAL '`+hi+`'`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []NotifyTarget
		for rows.Next() {
			var t NotifyTarget
			if err := rows.Scan(&t.SubID, &t.UserID); err != nil {
				return nil, err
			}
			out = append(out, t)
		}
		return out, nil
	}
	soon3, err = q("notified_3day", "1 day", "3 days")
	if err != nil {
		return nil, nil, err
	}
	soon1, err = q("notified_1day", "0 seconds", "1 day")
	return
}

func MarkNotified(ctx context.Context, subID int, kind string) error {
	col := "notified_" + kind
	_, err := Pool.Exec(ctx, "UPDATE subscriptions SET "+col+"=TRUE WHERE id=$1", subID)
	return err
}

// ---------- Stats ----------

type Stats struct {
	Users, Resellers, ActiveSubs, TotalSubs, CodesTotal, CodesUsed int64
}

func GetStats(ctx context.Context) (*Stats, error) {
	s := &Stats{}
	q := func(query string, dest *int64) error {
		return Pool.QueryRow(ctx, query).Scan(dest)
	}
	if err := q("SELECT count(*) FROM users", &s.Users); err != nil {
		return nil, err
	}
	if err := q("SELECT count(*) FROM users WHERE role='reseller'", &s.Resellers); err != nil {
		return nil, err
	}
	if err := q("SELECT count(*) FROM subscriptions WHERE is_active=TRUE AND expires_at>NOW()", &s.ActiveSubs); err != nil {
		return nil, err
	}
	if err := q("SELECT count(*) FROM subscriptions", &s.TotalSubs); err != nil {
		return nil, err
	}
	if err := q("SELECT count(*) FROM codes", &s.CodesTotal); err != nil {
		return nil, err
	}
	if err := q("SELECT count(*) FROM codes WHERE used_by IS NOT NULL", &s.CodesUsed); err != nil {
		return nil, err
	}
	return s, nil
}

// ---------- Audit ----------

func Audit(ctx context.Context, actor int64, action, target, notes string) error {
	_, err := Pool.Exec(ctx,
		"INSERT INTO audit_log (actor_id, action, target, notes) VALUES ($1,$2,$3,$4)",
		actor, action, target, notes)
	return err
}

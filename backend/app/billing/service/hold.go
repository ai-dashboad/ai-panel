package service

// Prepaid hold ("预扣再结算").
//
//	HoldBalance   before the upstream call: reserve the worst-case charge, reject when it does not fit.
//	SettleHold    after the call: release the hold and deduct the actual charge in ONE transaction.
//	ReleaseHold   the request ended without usage (failure, abort before first byte).
//	ExpireStaleHolds / StartHoldJanitor  free holds orphaned by a crash.
//
// Available balance = Balance - SUM(open holds). All three operations are idempotent per requestID.
//
// Concurrency model (identical on SQLite and PostgreSQL, MySQL best effort):
//   - every writer of one user's balance first takes the account row lock (SELECT ... FOR UPDATE),
//     so hold/settle/charge for one user are serialised across processes and nodes;
//   - the shared pool row is only ever changed with an atomic `col = col + ?` UPDATE AFTER the
//     account lock (lock order: account -> pool everywhere), so concurrent users neither lose
//     updates nor deadlock;
//   - a transaction that still loses a race (serialization failure / deadlock / SQLITE_BUSY) is
//     re-run as a whole (data.RetryTx).
// ChargeUsage (post-paid) is untouched and still used by delivery, the generic proxy and tests.

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Environment variables for holds.
const (
	EnvHoldMaxAge          = "AI_PANEL_HOLD_MAX_AGE"          // orphan threshold, default 10m
	EnvHoldJanitorInterval = "AI_PANEL_HOLD_JANITOR_INTERVAL" // sweep period, default 1m
)

const (
	DefaultHoldMaxAge          = 10 * time.Minute
	DefaultHoldJanitorInterval = time.Minute
	minHold                    = 0.000001 // same floor settle() uses for priced-at-zero usage
	eps                        = 1e-9
)

var (
	// ErrHoldNotFound: SettleHold was called for a request that never placed a hold.
	ErrHoldNotFound = errors.New("balance hold not found")
)

// IsInsufficient reports whether err is the "cannot cover this hold" rejection.
func IsInsufficient(err error) bool {
	var be *bizerr.BizError
	return errors.As(err, &be) && be.Code == bizerr.InsufficientQuota
}

// ---- counters (in-memory, exposed on the admin stats endpoint) ----

// HoldStats are cumulative counters since process start.
type HoldStats struct {
	Placed        int64   `json:"placed"`
	RejectedFunds int64   `json:"rejectedInsufficientFunds"`
	Settled       int64   `json:"settled"`
	Released      int64   `json:"released"`
	Expired       int64   `json:"expiredByJanitor"`
	ExceededHold  int64   `json:"settledAboveHold"` // actual cost was larger than the hold
	Overage       int64   `json:"overageEvents"`    // balance could not cover the full cost
	OverageAmount float64 `json:"overageAmount"`    // total uncollected cost
	OpenInProcess int64   `json:"openInProcess"`    // holds currently tracked by this process
}

var (
	cntPlaced, cntRejected, cntSettled, cntReleased, cntExpired atomic.Int64
	cntAbove, cntOverage, cntOverageMicro                       atomic.Int64
	activeHolds                                                 sync.Map // requestID -> struct{}
	activeCount                                                 atomic.Int64
)

// GetHoldStats snapshots the counters.
func GetHoldStats() HoldStats {
	return HoldStats{
		Placed: cntPlaced.Load(), RejectedFunds: cntRejected.Load(), Settled: cntSettled.Load(),
		Released: cntReleased.Load(), Expired: cntExpired.Load(), ExceededHold: cntAbove.Load(),
		Overage: cntOverage.Load(), OverageAmount: float64(cntOverageMicro.Load()) / 1e6,
		OpenInProcess: activeCount.Load(),
	}
}

func markActive(id string) {
	if _, loaded := activeHolds.LoadOrStore(id, struct{}{}); !loaded {
		activeCount.Add(1)
	}
}

func markDone(id string) {
	if _, loaded := activeHolds.LoadAndDelete(id); loaded {
		activeCount.Add(-1)
	}
}

// ---- per-user serialisation ----
//
// The account row lock (SELECT ... FOR UPDATE) serialises writers on PostgreSQL and MySQL. SQLite
// ignores it and fails concurrent write transactions with "database is locked", so in-process
// writers of the same user are additionally serialised by a striped mutex, and retryable errors
// are retried (data.RetryTx).

var userLocks [64]sync.Mutex

func lockUser(uid int64) func() {
	m := &userLocks[uint64(uid)%uint64(len(userLocks))]
	m.Lock()
	return m.Unlock
}

// isBusy reports whether err is worth re-running the transaction for (see data.IsRetryableTxError).
func isBusy(err error) bool { return data.IsRetryableTxError(err) }

func txRetry(db *gorm.DB, fn func(tx *gorm.DB) error) error { return data.RetryTx(db, fn) }

// readRetry re-runs a plain read that lost a race with a writer (SQLite shared-cache readers fail
// with "table is locked" while another connection writes the table).
func readRetry(fn func() error) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = fn(); !data.IsRetryableTxError(err) {
			return err
		}
		time.Sleep(time.Duration(2*(i+1)) * time.Millisecond)
	}
	return err
}

// lockAccount takes the row lock of a user's billing account. found=false means no account row.
// Only a real "no rows" result maps to found=false; any other error (deadlock, serialization
// failure, connection loss) is returned so the caller can retry instead of reporting "no quota".
func lockAccount(tx *gorm.DB, userID int64) (acc data.BillingAccount, found bool, err error) {
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&acc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return acc, false, nil
	}
	return acc, err == nil, err
}

// addPoolConsumed atomically adds raw model cost to the shared pool row (no read-modify-write:
// concurrent settlements of different users must not overwrite each other). A missing pool row is
// a no-op, as before.
func addPoolConsumed(tx *gorm.DB, cost float64, now time.Time) error {
	return tx.Model(&data.PoolAccount{}).Where("id = ?", 1).
		Updates(map[string]interface{}{"consumed": gorm.Expr("consumed + ?", cost), "updated_at": now}).Error
}

// ---- estimation ----

// HoldAmount computes the worst-case charge of a request, mirroring ChargeUsage:
//
//	charge = cost x groupMultiplier x userBillingRate
//
// The prompt is priced at the most expensive of input/cache-read/cache-write (a cached prompt
// can only be billed at one of them), and at the dearer of peak and off-peak prices, because
// the peak window can change while a long stream runs.
func HoldAmount(db *gorm.DB, m data.Model, userID int64, promptTokens, maxOutTokens int64) float64 {
	w := m
	w.PeakEnabled = false
	w.InputPrice = maxf(m.InputPrice, m.CacheReadPrice, m.CacheWritePrice)
	w.OutputPrice = m.OutputPrice
	if m.PeakEnabled {
		w.InputPrice = maxf(w.InputPrice, m.OffPeakInputPrice)
		w.OutputPrice = maxf(w.OutputPrice, m.OffPeakOutputPrice)
	}
	w.CacheReadPrice, w.CacheWritePrice = 0, 0
	cost := EstimateCostDetailed(w, promptTokens, maxOutTokens, 0, 0, time.Now())
	amount := cost * ModelGroupMultiplier(db, m.ModelID) * UserBillingRate(db, userID)
	if amount < minHold {
		amount = minHold
	}
	return amount
}

func maxf(v ...float64) float64 {
	m := math.Inf(-1)
	for _, x := range v {
		if x > m {
			m = x
		}
	}
	return m
}

// ---- API ----

// HoldRequest describes a reservation.
type HoldRequest struct {
	RequestID string
	UserID    int64
	APIKeyID  string
	ModelID   string
	Amount    float64
}

// Held is the outcome of HoldBalance.
type Held struct {
	Amount    float64
	Available float64 // available balance after this hold
	Existing  bool    // idempotent replay: the hold already existed
}

func sumOpenHolds(tx *gorm.DB, userID int64, exceptRequestID string) (float64, error) {
	var held float64
	q := tx.Model(&data.BalanceHold{}).Where("user_id = ? AND status = ?", userID, data.HoldOpen)
	if exceptRequestID != "" {
		q = q.Where("request_id <> ?", exceptRequestID)
	}
	if err := q.Select("COALESCE(SUM(amount),0)").Scan(&held).Error; err != nil {
		return 0, err
	}
	return held, nil
}

// HoldBalance reserves req.Amount of the user's balance. It returns an InsufficientQuota
// error (see IsInsufficient) when balance - openHolds < amount. Calling it again with the same
// RequestID never holds twice.
func HoldBalance(db *gorm.DB, req HoldRequest) (Held, error) {
	if req.UserID <= 0 || req.RequestID == "" {
		return Held{}, bizerr.New(bizerr.APIKeyInvalid, "valid API key required")
	}
	if req.Amount < minHold {
		req.Amount = minHold
	}
	defer lockUser(req.UserID)()
	var out Held
	err := txRetry(db, func(tx *gorm.DB) error {
		out = Held{}
		acc, found, err := lockAccount(tx, req.UserID)
		if err != nil {
			return err
		}
		if !found {
			return bizerr.New(bizerr.InsufficientQuota, "no quota allocated")
		}
		var existing data.BalanceHold
		if err := tx.Where("request_id = ?", req.RequestID).First(&existing).Error; err == nil {
			openSum, err := sumOpenHolds(tx, req.UserID, "")
			if err != nil {
				return err
			}
			out = Held{Amount: existing.Amount, Available: acc.Balance - openSum, Existing: true}
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		held, err := sumOpenHolds(tx, req.UserID, "")
		if err != nil {
			return err
		}
		avail := acc.Balance - held
		if avail+eps < req.Amount {
			return bizerr.New(bizerr.InsufficientQuota,
				fmt.Sprintf("insufficient available balance: need %.6f, available %.6f (balance %.6f, %.6f held by in-flight requests)",
					req.Amount, math.Max(avail, 0), acc.Balance, held))
		}
		if err := tx.Create(&data.BalanceHold{
			RequestID: req.RequestID, UserID: req.UserID, APIKeyID: req.APIKeyID, ModelID: req.ModelID,
			Amount: req.Amount, Status: data.HoldOpen, CreatedAt: time.Now(),
		}).Error; err != nil {
			return err
		}
		out = Held{Amount: req.Amount, Available: avail - req.Amount}
		return nil
	})
	switch {
	case err == nil:
		if !out.Existing {
			cntPlaced.Add(1)
			markActive(req.RequestID)
		}
	case IsInsufficient(err):
		cntRejected.Add(1)
	}
	return out, err
}

// SettleInput is the final usage of a held request.
type SettleInput struct {
	RequestID    string
	APIKeyID     string
	ModelID      string
	Provider     string
	InputTokens  int64
	OutputTokens int64
	Cost         float64 // raw model cost (EstimateCost*), before group multiplier and billing rate
}

// Settled is the outcome of SettleHold.
type Settled struct {
	Held    float64
	Target  float64 // what the request should cost the user
	Charged float64 // what was actually deducted
	Overage float64 // Target - Charged: usage the balance could not pay for
	Applied bool    // false when the hold was already settled/released (idempotent replay)
}

// SettleHold converts the hold of in.RequestID into the real charge in one transaction:
// the hold is closed and min(target, balance - otherHolds) is deducted. A shortfall is recorded
// as `overage` (hold row + QuotaLedger + log) instead of failing, and the balance never goes
// negative. A hold the janitor already expired is settled as if it were still open.
func SettleHold(db *gorm.DB, in SettleInput) (Settled, error) {
	var hold data.BalanceHold
	if err := readRetry(func() error { return db.Where("request_id = ?", in.RequestID).First(&hold).Error }); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Settled{}, ErrHoldNotFound
		}
		return Settled{}, err
	}
	if in.Cost < 0 {
		in.Cost = 0
	}
	defer lockUser(hold.UserID)()
	var out Settled
	err := txRetry(db, func(tx *gorm.DB) error {
		out = Settled{}
		acc, found, err := lockAccount(tx, hold.UserID)
		if err != nil {
			return err
		}
		if !found {
			return gorm.ErrRecordNotFound
		}
		var h data.BalanceHold
		if err := tx.Where("request_id = ?", in.RequestID).First(&h).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrHoldNotFound
			}
			return err
		}
		if h.Status == data.HoldSettled || h.Status == data.HoldReleased {
			out = Settled{Held: h.Amount, Charged: h.Charged, Overage: h.Overage}
			return nil
		}
		groupMult := ModelGroupMultiplier(tx, in.ModelID)
		rate := NormalizeBillingRate(acc.BillingRate)
		target := in.Cost * groupMult * rate
		otherHolds, err := sumOpenHolds(tx, h.UserID, in.RequestID)
		if err != nil {
			return err
		}
		spendable := math.Max(acc.Balance-otherHolds, 0)
		charged := math.Min(target, spendable)
		overage := target - charged
		if overage < eps {
			overage = 0
		}
		now := time.Now()
		acc.Balance -= charged
		acc.TotalSpent += charged
		acc.UpdatedAt = now
		if err := tx.Save(&acc).Error; err != nil {
			return err
		}
		// the upstream was really paid, whether or not we collected
		if err := addPoolConsumed(tx, in.Cost, now); err != nil {
			return err
		}
		if err := tx.Create(&data.BillingRecord{
			UserID: h.UserID, APIKeyID: in.APIKeyID, ModelID: in.ModelID, ProviderCode: in.Provider,
			InputTokens: in.InputTokens, OutputTokens: in.OutputTokens,
			Cost: charged, CostBasis: in.Cost, BillingRate: rate,
			RequestID: in.RequestID, CreatedAt: now,
		}).Error; err != nil {
			return err
		}
		if overage > 0 {
			if err := tx.Create(&data.QuotaLedger{
				Kind: "overage", UserID: h.UserID, Amount: overage, BalanceAfter: acc.Balance,
				Note:      truncateNote(fmt.Sprintf("uncollected usage request=%s model=%s cost=%.6f charged=%.6f held=%.6f", in.RequestID, in.ModelID, target, charged, h.Amount)),
				CreatedAt: now,
			}).Error; err != nil {
				return err
			}
		}
		res := tx.Model(&data.BalanceHold{}).Where("id = ? AND status IN ?", h.ID, []string{data.HoldOpen, data.HoldExpired}).
			Updates(map[string]interface{}{"status": data.HoldSettled, "charged": charged, "overage": overage, "settled_at": now})
		if res.Error != nil {
			return res.Error
		}
		out = Settled{Held: h.Amount, Target: target, Charged: charged, Overage: overage, Applied: true}
		return nil
	})
	if err != nil {
		return Settled{}, err
	}
	markDone(in.RequestID)
	if out.Applied {
		cntSettled.Add(1)
		if out.Target > out.Held+eps {
			cntAbove.Add(1)
		}
		if out.Overage > 0 {
			cntOverage.Add(1)
			cntOverageMicro.Add(int64(math.Round(out.Overage * 1e6)))
			slog.Warn("billing_overage", "event", "billing_overage", "request_id", in.RequestID, "model", in.ModelID,
				"target", out.Target, "charged", out.Charged, "overage", out.Overage, "held", out.Held)
		}
	}
	return out, nil
}

func truncateNote(s string) string { return data.ClipString(s, 500) }

// ReleaseHold returns an open hold without charging. It reports whether this call released it.
func ReleaseHold(db *gorm.DB, requestID string) (bool, error) {
	if requestID == "" {
		return false, nil
	}
	var res *gorm.DB
	err := txRetry(db, func(tx *gorm.DB) error {
		res = tx.Model(&data.BalanceHold{}).
			Where("request_id = ? AND status IN ?", requestID, []string{data.HoldOpen, data.HoldExpired}).
			Updates(map[string]interface{}{"status": data.HoldReleased, "settled_at": time.Now()})
		return res.Error
	})
	markDone(requestID)
	if err != nil {
		return false, err
	}
	if res.RowsAffected > 0 {
		cntReleased.Add(1)
		return true, nil
	}
	return false, nil
}

// HoldTotals reports a user's balance, funds held by in-flight requests and the available remainder.
func HoldTotals(db *gorm.DB, userID int64) (balance, held, available float64) {
	var acc data.BillingAccount
	if err := db.Where("user_id = ?", userID).First(&acc).Error; err != nil {
		return 0, 0, 0
	}
	held, _ = sumOpenHolds(db, userID, "")
	available = math.Max(acc.Balance-held, 0)
	return acc.Balance, held, available
}

// ExpireStaleHolds marks open holds older than maxAge as expired (funds become available again).
// Holds whose request is still running in this process are never touched, so a long stream is
// safe; in a multi-instance deployment another instance's long request may be expired, which
// SettleHold tolerates (it charges what the balance can pay and records any overage).
func ExpireStaleHolds(db *gorm.DB, maxAge time.Duration) (int, error) {
	if maxAge <= 0 {
		maxAge = DefaultHoldMaxAge
	}
	var stale []data.BalanceHold
	if err := db.Where("status = ? AND created_at < ?", data.HoldOpen, time.Now().Add(-maxAge)).Limit(1000).Find(&stale).Error; err != nil {
		return 0, err
	}
	n := 0
	for _, h := range stale {
		if _, live := activeHolds.Load(h.RequestID); live {
			continue
		}
		res := db.Model(&data.BalanceHold{}).Where("id = ? AND status = ?", h.ID, data.HoldOpen).
			Updates(map[string]interface{}{"status": data.HoldExpired, "settled_at": time.Now()})
		if res.Error != nil {
			return n, res.Error
		}
		if res.RowsAffected > 0 {
			n++
			cntExpired.Add(1)
			slog.Warn("billing_hold_expired", "event", "billing_hold_expired", "request_id", h.RequestID, "user_id", h.UserID, "amount", h.Amount)
		}
	}
	return n, nil
}

// HoldMaxAgeFromEnv / HoldJanitorIntervalFromEnv parse "10m" style durations (or bare seconds).
func HoldMaxAgeFromEnv() time.Duration {
	return envDuration(EnvHoldMaxAge, DefaultHoldMaxAge)
}

func HoldJanitorIntervalFromEnv() time.Duration {
	return envDuration(EnvHoldJanitorInterval, DefaultHoldJanitorInterval)
}

func envDuration(name string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(name))
	if v == "" {
		return def
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d
	}
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return def
}

// HoldTiming resolves janitor interval and orphan max-age (tests pass fixed values).
type HoldTiming func() (interval, maxAge time.Duration)

// StartHoldJanitor periodically expires orphaned holds. The returned func stops it.
// When timing is nil, interval/maxAge arguments are used as fixed values (legacy).
// Prefer StartHoldJanitorDynamic so console system-settings changes apply without restart.
func StartHoldJanitor(db *gorm.DB, interval, maxAge time.Duration) (stop func()) {
	return StartHoldJanitorDynamic(db, func() (time.Duration, time.Duration) {
		iv, age := interval, maxAge
		if iv <= 0 {
			iv = DefaultHoldJanitorInterval
		}
		if age <= 0 {
			age = DefaultHoldMaxAge
		}
		return iv, age
	})
}

// StartHoldJanitorDynamic re-reads interval/maxAge every tick so operator settings can change live.
func StartHoldJanitorDynamic(db *gorm.DB, timing HoldTiming) (stop func()) {
	if timing == nil {
		timing = func() (time.Duration, time.Duration) {
			return DefaultHoldJanitorInterval, DefaultHoldMaxAge
		}
	}
	done := make(chan struct{})
	var once sync.Once
	go func() {
		interval, _ := timing()
		if interval <= 0 {
			interval = DefaultHoldJanitorInterval
		}
		t := time.NewTicker(interval)
		defer t.Stop()
		cur := interval
		for {
			select {
			case <-done:
				return
			case <-t.C:
				iv, maxAge := timing()
				if iv <= 0 {
					iv = DefaultHoldJanitorInterval
				}
				if maxAge <= 0 {
					maxAge = DefaultHoldMaxAge
				}
				if iv != cur {
					t.Stop()
					t = time.NewTicker(iv)
					cur = iv
				}
				if _, err := ExpireStaleHolds(db, maxAge); err != nil {
					slog.Error("billing_hold_janitor", "event", "billing_hold_janitor", "err", err)
				}
			}
		}
	}()
	return func() { once.Do(func() { close(done) }) }
}

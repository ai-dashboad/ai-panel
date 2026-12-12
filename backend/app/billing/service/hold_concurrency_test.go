package service

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"gorm.io/gorm"
)

// runAll runs fn(i) for i in [0,n) concurrently and fails the test if they do not all finish in
// time (a deadlock/livelock shows up as a timeout instead of hanging the suite).
func runAll(t *testing.T, n int, timeout time.Duration, fn func(i int)) {
	t.Helper()
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			fn(i)
		}(i)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	close(start)
	select {
	case <-done:
	case <-time.After(timeout):
		t.Fatalf("%d goroutines did not finish within %s: deadlock or livelock", n, timeout)
	}
}

func seedUsers(t *testing.T, db *gorm.DB, balances map[int64]float64) {
	t.Helper()
	if err := db.Create(&data.PoolAccount{ID: 1, TotalBudget: 1e6, Currency: "USD", UpdatedAt: time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	for uid, b := range balances {
		if err := db.Create(&data.BillingAccount{UserID: uid, Balance: b, TotalGranted: b, BillingRate: 1, Currency: "USD", UpdatedAt: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func sumF(t *testing.T, db *gorm.DB, model interface{}, col string, where string, args ...interface{}) float64 {
	t.Helper()
	var v float64
	q := db.Model(model)
	if where != "" {
		q = q.Where(where, args...)
	}
	if err := q.Select("COALESCE(SUM(" + col + "),0)").Scan(&v).Error; err != nil {
		t.Fatal(err)
	}
	return v
}

// One user, finite balance, many concurrent reservations: the total reserved may never exceed
// the balance, on SQLite and on PostgreSQL.
func TestHoldConcurrencyNeverExceedsBalance(t *testing.T) {
	eachDB(t, 8, func(t *testing.T, db *gorm.DB, driver string) {
		seedUsers(t, db, map[int64]float64{1: 1.0})
		var won, rejected, failed atomic.Int64
		runAll(t, 80, 60*time.Second, func(i int) {
			_, err := HoldBalance(db, HoldRequest{RequestID: fmt.Sprintf("c%d", i), UserID: 1, Amount: 0.1})
			switch {
			case err == nil:
				won.Add(1)
			case IsInsufficient(err):
				rejected.Add(1)
			default:
				failed.Add(1)
				t.Errorf("unexpected error: %v", err)
			}
		})
		if won.Load() != 10 || rejected.Load() != 70 || failed.Load() != 0 {
			t.Fatalf("won=%d rejected=%d failed=%d, want 10/70/0", won.Load(), rejected.Load(), failed.Load())
		}
		held := sumF(t, db, &data.BalanceHold{}, "amount", "status = ?", data.HoldOpen)
		if held > 1.0+1e-9 {
			t.Fatalf("held %v exceeds balance 1.0", held)
		}
		var n int64
		db.Model(&data.BalanceHold{}).Count(&n)
		if n != 10 {
			t.Fatalf("%d hold rows, want 10 (rejected holds must leave nothing)", n)
		}
	})
}

// Full lifecycle under load, several users sharing the pool row: every request reserves, then
// settles (cheaper / exact / pricier than reserved, sometimes beyond the balance) or is
// released. Afterwards money must be conserved per user and for the pool, nothing negative,
// no open hold left, and no goroutine stuck.
func TestHoldLifecycleConcurrencyConservesMoney(t *testing.T) {
	eachDB(t, 8, func(t *testing.T, db *gorm.DB, driver string) {
		const (
			users    = 4
			perUser  = 40
			initial  = 2.0
			holdAmt  = 0.1
			deadline = 90 * time.Second
		)
		bal := map[int64]float64{}
		for u := int64(1); u <= users; u++ {
			bal[u] = initial
		}
		seedUsers(t, db, bal)

		var settled, released, rejected atomic.Int64
		var costBasis atomic.Int64 // micro-units
		var mu sync.Mutex
		var hardErrs []error
		runAll(t, users*perUser, deadline, func(i int) {
			uid := int64(i%users) + 1
			rng := rand.New(rand.NewSource(int64(i) + 7))
			id := fmt.Sprintf("life-%d", i)
			if _, err := HoldBalance(db, HoldRequest{RequestID: id, UserID: uid, ModelID: "m", Amount: holdAmt}); err != nil {
				if IsInsufficient(err) {
					rejected.Add(1)
					return
				}
				mu.Lock()
				hardErrs = append(hardErrs, fmt.Errorf("hold %s: %w", id, err))
				mu.Unlock()
				return
			}
			if rng.Intn(5) == 0 {
				if ok, err := ReleaseHold(db, id); err != nil || !ok {
					mu.Lock()
					hardErrs = append(hardErrs, fmt.Errorf("release %s: ok=%v err=%v", id, ok, err))
					mu.Unlock()
				} else {
					released.Add(1)
				}
				return
			}
			cost := []float64{0.02, 0.1, 0.25}[rng.Intn(3)] // below / equal / above the hold
			if _, err := SettleHold(db, SettleInput{RequestID: id, ModelID: "m", Cost: cost}); err != nil {
				mu.Lock()
				hardErrs = append(hardErrs, fmt.Errorf("settle %s: %w", id, err))
				mu.Unlock()
				return
			}
			settled.Add(1)
			costBasis.Add(int64(math.Round(cost * 1e6)))
		})
		for _, e := range hardErrs {
			t.Error(e)
		}
		if t.Failed() {
			return
		}
		if settled.Load() == 0 {
			t.Fatal("nothing settled")
		}
		if open := sumF(t, db, &data.BalanceHold{}, "amount", "status = ?", data.HoldOpen); open != 0 {
			t.Fatalf("open holds leaked: %v", open)
		}
		var totalCharged float64
		for u := int64(1); u <= users; u++ {
			var acc data.BillingAccount
			if err := db.Where("user_id = ?", u).First(&acc).Error; err != nil {
				t.Fatal(err)
			}
			if acc.Balance < -1e-9 {
				t.Fatalf("user %d negative balance %v", u, acc.Balance)
			}
			charged := sumF(t, db, &data.BillingRecord{}, "cost", "user_id = ?", u)
			totalCharged += charged
			if math.Abs(initial-charged-acc.Balance) > 1e-6 {
				t.Fatalf("user %d: initial %v - charged %v != balance %v", u, initial, charged, acc.Balance)
			}
			if math.Abs(acc.TotalSpent-charged) > 1e-6 {
				t.Fatalf("user %d: total_spent %v != sum(records) %v", u, acc.TotalSpent, charged)
			}
		}
		// pool.consumed accumulates the RAW upstream cost of every settlement. With the old
		// read-modify-write it silently lost updates under concurrency on PostgreSQL.
		var pool data.PoolAccount
		db.First(&pool, 1)
		if want := float64(costBasis.Load()) / 1e6; math.Abs(pool.Consumed-want) > 1e-6 {
			t.Fatalf("pool.consumed %v, want %v (lost update)", pool.Consumed, want)
		}
		basis := sumF(t, db, &data.BillingRecord{}, "cost_basis", "")
		if math.Abs(basis-pool.Consumed) > 1e-6 {
			t.Fatalf("sum(cost_basis) %v != pool.consumed %v", basis, pool.Consumed)
		}
		overage := sumF(t, db, &data.QuotaLedger{}, "amount", "kind = ?", "overage")
		if math.Abs((basis-totalCharged)-overage) > 1e-6 {
			t.Fatalf("basis %v - charged %v != ledgered overage %v", basis, totalCharged, overage)
		}
		var recs int64
		db.Model(&data.BillingRecord{}).Count(&recs)
		if recs != settled.Load() {
			t.Fatalf("%d billing records for %d settlements", recs, settled.Load())
		}
		t.Logf("%s: settled=%d released=%d rejected=%d charged=%.4f overage=%.4f", driver, settled.Load(), released.Load(), rejected.Load(), totalCharged, overage)
	})
}

// Settlement, post-paid ChargeUsage and holds of the SAME user interleaved: all take the account
// lock first, so there is no lock-order inversion (no deadlock) and money still balances.
func TestHoldSettleChargeInterleavingNoDeadlock(t *testing.T) {
	eachDB(t, 8, func(t *testing.T, db *gorm.DB, driver string) {
		seedUsers(t, db, map[int64]float64{1: 3.0, 2: 3.0})
		var errCount atomic.Int64
		runAll(t, 90, 90*time.Second, func(i int) {
			uid := int64(i%2) + 1
			switch i % 3 {
			case 0:
				id := fmt.Sprintf("x%d", i)
				if _, err := HoldBalance(db, HoldRequest{RequestID: id, UserID: uid, Amount: 0.05}); err == nil {
					if _, err := SettleHold(db, SettleInput{RequestID: id, ModelID: "m", Cost: 0.04}); err != nil {
						t.Errorf("settle: %v", err)
						errCount.Add(1)
					}
				} else if !IsInsufficient(err) {
					t.Errorf("hold: %v", err)
					errCount.Add(1)
				}
			case 1:
				if err := ChargeUsage(db, uid, "k", "m", "p", 1, 1, 0.03, fmt.Sprintf("cu%d", i)); err != nil && !IsInsufficient(err) {
					t.Errorf("charge: %v", err)
					errCount.Add(1)
				}
			default:
				if _, err := HoldBalance(db, HoldRequest{RequestID: fmt.Sprintf("y%d", i), UserID: uid, Amount: 0.05}); err == nil {
					_, _ = ReleaseHold(db, fmt.Sprintf("y%d", i))
				}
			}
		})
		if errCount.Load() > 0 {
			t.FailNow()
		}
		for u := int64(1); u <= 2; u++ {
			var acc data.BillingAccount
			db.Where("user_id = ?", u).First(&acc)
			charged := sumF(t, db, &data.BillingRecord{}, "cost", "user_id = ?", u)
			if math.Abs(3.0-charged-acc.Balance) > 1e-6 || acc.Balance < 0 {
				t.Fatalf("user %d: balance %v charged %v", u, acc.Balance, charged)
			}
		}
		var pool data.PoolAccount
		db.First(&pool, 1)
		if basis := sumF(t, db, &data.BillingRecord{}, "cost_basis", ""); math.Abs(basis-pool.Consumed) > 1e-6 {
			t.Fatalf("pool.consumed %v != sum(cost_basis) %v", pool.Consumed, basis)
		}
	})
}

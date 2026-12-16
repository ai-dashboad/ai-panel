package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func holdDB(t *testing.T, balance float64) *gorm.DB {
	t.Helper()
	db := testDB(t)
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&data.BalanceHold{}, &data.QuotaLedger{}); err != nil {
		t.Fatal(err)
	}
	db.Create(&data.PoolAccount{ID: 1, TotalBudget: 1000, Currency: "USD", UpdatedAt: time.Now()})
	db.Create(&data.BillingAccount{UserID: 1, Balance: balance, BillingRate: 1, Currency: "USD", UpdatedAt: time.Now()})
	return db
}

func bal(db *gorm.DB) float64 {
	var a data.BillingAccount
	db.Where("user_id = 1").First(&a)
	return a.Balance
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func hold(t *testing.T, db *gorm.DB, id string, amount float64) {
	t.Helper()
	if _, err := HoldBalance(db, HoldRequest{RequestID: id, UserID: 1, ModelID: "m", Amount: amount}); err != nil {
		t.Fatalf("hold %s: %v", id, err)
	}
}

func TestHoldAvailableBalanceAndReject(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		hold(t, db, "r1", 0.6)
		b, h, a := HoldTotals(db, 1)
		if !approx(b, 1) || !approx(h, 0.6) || !approx(a, 0.4) {
			t.Fatalf("totals %v %v %v", b, h, a)
		}
		_, err := HoldBalance(db, HoldRequest{RequestID: "r2", UserID: 1, Amount: 0.5})
		if err == nil || !IsInsufficient(err) {
			t.Fatalf("want insufficient, got %v", err)
		}
		var n int64
		db.Model(&data.BalanceHold{}).Where("request_id = ?", "r2").Count(&n)
		if n != 0 {
			t.Fatal("rejected hold must not leave a row")
		}
		hold(t, db, "r3", 0.4) // exactly the remainder fits
	})
}

func TestHoldIdempotent(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		hold(t, db, "r1", 0.6)
		h, err := HoldBalance(db, HoldRequest{RequestID: "r1", UserID: 1, Amount: 0.6})
		if err != nil || !h.Existing {
			t.Fatalf("replay: %+v %v", h, err)
		}
		if _, held, _ := HoldTotals(db, 1); !approx(held, 0.6) {
			t.Fatalf("double hold: %v", held)
		}
	})
}

func TestSettleCharsActualAndReleasesHold(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		hold(t, db, "r1", 0.6)
		got, err := SettleHold(db, SettleInput{RequestID: "r1", APIKeyID: "k", ModelID: "m", Provider: "p", InputTokens: 10, OutputTokens: 20, Cost: 0.1})
		if err != nil || !got.Applied || !approx(got.Charged, 0.1) || got.Overage != 0 {
			t.Fatalf("%+v %v", got, err)
		}
		b, h, a := HoldTotals(db, 1)
		if !approx(b, 0.9) || h != 0 || !approx(a, 0.9) {
			t.Fatalf("totals %v %v %v", b, h, a)
		}
		var recs []data.BillingRecord
		db.Find(&recs)
		if len(recs) != 1 || !approx(recs[0].Cost, 0.1) || recs[0].RequestID != "r1" {
			t.Fatalf("records %+v", recs)
		}
	})
}

func TestSettleIdempotentNoDoubleCharge(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		hold(t, db, "r1", 0.5)
		in := SettleInput{RequestID: "r1", ModelID: "m", Cost: 0.2}
		first, _ := SettleHold(db, in)
		second, err := SettleHold(db, in)
		if err != nil || second.Applied || !approx(second.Charged, first.Charged) {
			t.Fatalf("replay %+v %v", second, err)
		}
		if !approx(bal(db), 0.8) {
			t.Fatalf("balance %v", bal(db))
		}
		var n int64
		db.Model(&data.BillingRecord{}).Count(&n)
		if n != 1 {
			t.Fatalf("%d billing records", n)
		}
		// release after settle must not give anything back
		if ok, _ := ReleaseHold(db, "r1"); ok {
			t.Fatal("released a settled hold")
		}
	})
}

func TestReleaseIdempotentAndBlocksLateSettle(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		hold(t, db, "r1", 0.5)
		if ok, _ := ReleaseHold(db, "r1"); !ok {
			t.Fatal("first release must report true")
		}
		if ok, _ := ReleaseHold(db, "r1"); ok {
			t.Fatal("second release must be a no-op")
		}
		if _, held, _ := HoldTotals(db, 1); held != 0 {
			t.Fatalf("held %v", held)
		}
		got, _ := SettleHold(db, SettleInput{RequestID: "r1", ModelID: "m", Cost: 0.2})
		if got.Applied || !approx(bal(db), 1) {
			t.Fatalf("settle after release charged: %+v bal=%v", got, bal(db))
		}
		if _, err := SettleHold(db, SettleInput{RequestID: "never", Cost: 1}); err != ErrHoldNotFound {
			t.Fatalf("want ErrHoldNotFound, got %v", err)
		}
	})
}

func TestOverageCappedAtAvailableAndLedgered(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		hold(t, db, "r1", 0.3)
		hold(t, db, "r2", 0.5) // another in-flight request: its 0.5 must stay protected
		got, err := SettleHold(db, SettleInput{RequestID: "r1", ModelID: "m", Cost: 0.9, InputTokens: 5})
		if err != nil {
			t.Fatal(err)
		}
		// balance 1.0 - other hold 0.5 = 0.5 spendable; target 0.9
		if !approx(got.Charged, 0.5) || !approx(got.Overage, 0.4) {
			t.Fatalf("%+v", got)
		}
		if !approx(bal(db), 0.5) || bal(db) < 0 {
			t.Fatalf("balance %v", bal(db))
		}
		if _, h, a := HoldTotals(db, 1); !approx(h, 0.5) || a != 0 {
			t.Fatalf("other hold must stay intact: held=%v avail=%v", h, a)
		}
		var led []data.QuotaLedger
		db.Where("kind = ?", "overage").Find(&led)
		if len(led) != 1 || !approx(led[0].Amount, 0.4) || led[0].UserID != 1 {
			t.Fatalf("ledger %+v", led)
		}
		var hr data.BalanceHold
		db.Where("request_id = ?", "r1").First(&hr)
		if hr.Status != data.HoldSettled || !approx(hr.Overage, 0.4) || !approx(hr.Charged, 0.5) {
			t.Fatalf("hold row %+v", hr)
		}
		// pool consumed tracks what the upstream really cost
		var pool data.PoolAccount
		db.First(&pool, 1)
		if !approx(pool.Consumed, 0.9) {
			t.Fatalf("pool consumed %v", pool.Consumed)
		}
		if st := GetHoldStats(); st.Overage < 1 || st.OverageAmount < 0.4-1e-6 {
			t.Fatalf("stats %+v", st)
		}
	})
}

func TestSettleAboveHoldButWithinBalance(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		hold(t, db, "r1", 0.1)
		got, _ := SettleHold(db, SettleInput{RequestID: "r1", ModelID: "m", Cost: 0.3})
		if !approx(got.Charged, 0.3) || got.Overage != 0 {
			t.Fatalf("%+v", got)
		}
	})
}

func TestHoldRespectsRateAndGroupMultiplier(t *testing.T) {
	eachHoldDB(t, 100, func(t *testing.T, db *gorm.DB) {
		db.Model(&data.BillingAccount{}).Where("user_id = 1").Update("billing_rate", 2)
		g := data.ModelGroup{GroupCode: "g", GroupName: "g", PriceMultiplier: 3, Enabled: true}
		db.Create(&g)
		db.Create(&data.ModelGroupMember{GroupID: g.ID, ModelID: "m"})
		m := data.Model{ModelID: "m", InputPrice: 1, OutputPrice: 2, CacheWritePrice: 1.25}
		// worst-case prompt price is the cache-write price: (1000*1.25 + 1000*2)/1000 = 3.25 x3 x2
		if got := HoldAmount(db, m, 1, 1000, 1000); !approx(got, 3.25*6) {
			t.Fatalf("hold amount %v", got)
		}
		// and it covers what settlement would really charge for the same tokens
		actual := EstimateCostDetailed(m, 0, 1000, 0, 1000, time.Now()) * 6
		if HoldAmount(db, m, 1, 1000, 1000) < actual-1e-9 {
			t.Fatal("hold must not be below the worst-case charge")
		}
	})
}

func TestExpireStaleHoldsAndLateSettle(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		hold(t, db, "orphan", 0.4)
		markDone("orphan") // simulate a crashed process: not tracked in memory any more
		hold(t, db, "live", 0.3)
		db.Model(&data.BalanceHold{}).Where("request_id IN ?", []string{"orphan", "live"}).
			Update("created_at", time.Now().Add(-time.Hour))

		n, err := ExpireStaleHolds(db, 10*time.Minute)
		if err != nil || n != 1 {
			t.Fatalf("expired %d err %v (the in-process live request must be spared)", n, err)
		}
		if _, h, _ := HoldTotals(db, 1); !approx(h, 0.3) {
			t.Fatalf("held %v want 0.3", h)
		}
		var o data.BalanceHold
		db.Where("request_id = ?", "orphan").First(&o)
		if o.Status != data.HoldExpired {
			t.Fatalf("status %s", o.Status)
		}
		// a request outliving the janitor can still be settled
		got, err := SettleHold(db, SettleInput{RequestID: "orphan", ModelID: "m", Cost: 0.1})
		if err != nil || !got.Applied || !approx(got.Charged, 0.1) {
			t.Fatalf("late settle %+v %v", got, err)
		}
		// fresh holds are never expired
		hold(t, db, "fresh", 0.1)
		markDone("fresh")
		if n, _ := ExpireStaleHolds(db, 10*time.Minute); n != 0 {
			t.Fatalf("expired fresh hold: %d", n)
		}
	})
}

func TestJanitorLoop(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		hold(t, db, "orphan", 0.4)
		markDone("orphan")
		db.Model(&data.BalanceHold{}).Where("request_id = ?", "orphan").Update("created_at", time.Now().Add(-time.Hour))
		stop := StartHoldJanitor(db, 10*time.Millisecond, time.Minute)
		defer stop()
		deadline := time.Now().Add(3 * time.Second)
		for {
			if _, h, _ := HoldTotals(db, 1); h == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("janitor did not release the orphaned hold")
			}
			time.Sleep(10 * time.Millisecond)
		}
		stop()
		stop() // idempotent
	})
}

// N goroutines race for a balance that covers only K holds: exactly K may win.
func raceHolds(t *testing.T, db *gorm.DB, n int, amount float64) (ok int) {
	t.Helper()
	var wg sync.WaitGroup
	var won atomic.Int64
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := HoldBalance(db, HoldRequest{RequestID: fmt.Sprintf("race-%d", i), UserID: 1, Amount: amount})
			if err == nil {
				won.Add(1)
			} else if !IsInsufficient(err) {
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	return int(won.Load())
}

func TestConcurrentHoldsCannotOverdraw(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		won := raceHolds(t, db, 40, 0.1)
		if won != 10 {
			t.Fatalf("%d holds won, want exactly 10 (balance 1.0 / 0.1)", won)
		}
		if _, h, a := HoldTotals(db, 1); !approx(h, 1.0) || !approx(a, 0) {
			t.Fatalf("held %v avail %v", h, a)
		}
	})
}

// Same race on a real file database with several connections (exercises the busy/locked retry).
func TestConcurrentHoldsCannotOverdrawMultiConn(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "h.db") + "?_busy_timeout=5000&_journal_mode=WAL"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(8)
	if err := db.AutoMigrate(&data.BillingAccount{}, &data.BillingRecord{}, &data.PoolAccount{}, &data.ModelGroup{},
		&data.ModelGroupMember{}, &data.BalanceHold{}, &data.QuotaLedger{}); err != nil {
		t.Fatal(err)
	}
	db.Create(&data.PoolAccount{ID: 1, TotalBudget: 1000})
	db.Create(&data.BillingAccount{UserID: 1, Balance: 1.0, BillingRate: 1})
	if won := raceHolds(t, db, 30, 0.1); won != 10 {
		t.Fatalf("%d holds won, want 10", won)
	}
}

func TestConcurrentSettleAndHoldNeverNegative(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		var wg sync.WaitGroup
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				id := fmt.Sprintf("r%d", i)
				if _, err := HoldBalance(db, HoldRequest{RequestID: id, UserID: 1, Amount: 0.1}); err != nil {
					return
				}
				// every request turns out 3x pricier than held
				_, _ = SettleHold(db, SettleInput{RequestID: id, ModelID: "m", Cost: 0.3})
			}(i)
		}
		wg.Wait()
		if b := bal(db); b < -1e-9 {
			t.Fatalf("negative balance %v", b)
		}
		var held float64
		db.Model(&data.BalanceHold{}).Where("status = ?", data.HoldOpen).Select("COALESCE(SUM(amount),0)").Row().Scan(&held)
		if held != 0 {
			t.Fatalf("holds leaked: %v", held)
		}
	})
}

func TestChargeUsageUnchangedByHolds(t *testing.T) {
	eachHoldDB(t, 1.0, func(t *testing.T, db *gorm.DB) {
		if err := ChargeUsage(db, 1, "k", "m", "p", 1, 1, 0.25, "legacy"); err != nil {
			t.Fatal(err)
		}
		if !approx(bal(db), 0.75) {
			t.Fatalf("%v", bal(db))
		}
		if err := ChargeUsage(db, 1, "k", "m", "p", 1, 1, 5, "toomuch"); err == nil {
			t.Fatal("post-paid charge must still reject when over balance")
		}
	})
}

func TestBalanceEndpointsExposeHeldAndAvailable(t *testing.T) {
	eachHoldDB(t, 2.0, func(t *testing.T, db *gorm.DB) {
		hold(t, db, "r1", 0.5)
		s := &BillingService{DB: db}
		for name, h := range map[string]http.HandlerFunc{"balance": s.balance, "me": s.me} {
			req := httptest.NewRequest("GET", "/x", nil)
			req = req.WithContext(context.WithValue(req.Context(), mw.CtxUserID, int64(1)))
			rec := httptest.NewRecorder()
			h(rec, req)
			var out struct {
				Data map[string]float64 `json:"data"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &out)
			if !approx(out.Data["balance"], 2) || !approx(out.Data["held"], 0.5) || !approx(out.Data["availableBalance"], 1.5) {
				t.Fatalf("%s: %s", name, rec.Body.String())
			}
		}
	})
}

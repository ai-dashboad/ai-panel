package service

import (
	"context"
	"math"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	billing "github.com/ai-dashboad/ai-panel/backend/app/billing/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"gorm.io/gorm"
)

func TestMain(m *testing.M) { os.Exit(testpg.Main(m)) }

// Pool allocations (admin), top-ups and post-paid charges hit the same pool row and the same
// account rows concurrently. The pool budget must never be overspent, counters must not lose
// updates, and (PostgreSQL) the shared lock order must not deadlock.
func TestAllocateTopupChargeConcurrency(t *testing.T) {
	testpg.EachDB(t, func(t *testing.T, db *gorm.DB, driver, dsn string) {
		if _, err := data.MigrateUp(context.Background(), db, data.MigrateOptions{Logf: func(string, ...any) {}}); err != nil {
			t.Fatal(err)
		}
		const users = 5
		if err := db.Create(&data.PoolAccount{ID: 1, TotalBudget: 10, Currency: "USD", UpdatedAt: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
		for u := int64(1); u <= users; u++ {
			if err := db.Create(&data.BillingAccount{UserID: u, Balance: 1, TotalGranted: 1, BillingRate: 1, Currency: "USD", UpdatedAt: time.Now()}).Error; err != nil {
				t.Fatal(err)
			}
		}
		// the 5 starting balances count as allocated
		db.Model(&data.PoolAccount{}).Where("id = 1").Update("allocated", users)
		svc := &AdminService{DB: db}

		var okAlloc, rejected, bad, topups atomic.Int64
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < 90; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				uid := int64(i%users) + 1
				switch i % 3 {
				case 0: // allocate 0.5 (pool has 10 - 5 = 5 left => exactly 10 may win)
					err := svc.doAllocate(1, uid, 0.5, "n")
					switch {
					case err == nil:
						okAlloc.Add(1)
					case err.Error() == "model pool remaining budget insufficient":
						rejected.Add(1)
					default:
						bad.Add(1)
						t.Errorf("allocate: %v", err)
					}
				case 1: // charge (raw cost 0.01, rate 1)
					if err := billing.ChargeUsage(db, uid, "k", "m", "p", 1, 1, 0.01, ""); err != nil && !billing.IsInsufficient(err) {
						bad.Add(1)
						t.Errorf("charge: %v", err)
					}
				default: // pool top-up through the real handler (admin context)
					req := httptest.NewRequest("POST", "/api/v1/admin/pool/topup", strings.NewReader(`{"amount":0.25,"note":"t"}`))
					ctx := context.WithValue(req.Context(), mw.CtxUserID, int64(1))
					ctx = context.WithValue(ctx, mw.CtxRole, "admin")
					rec := httptest.NewRecorder()
					svc.poolTopup(rec, req.WithContext(ctx))
					if !strings.Contains(rec.Body.String(), `"code":200`) {
						bad.Add(1)
						t.Errorf("topup: %s", rec.Body.String())
					} else {
						topups.Add(1)
					}
				}
			}(i)
		}
		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()
		close(start)
		select {
		case <-done:
		case <-time.After(90 * time.Second):
			t.Fatal("deadlock: operations did not finish")
		}
		if bad.Load() > 0 {
			t.FailNow()
		}
		var pool data.PoolAccount
		db.First(&pool, 1)
		// 30 allocations compete for (5 initial + 0.25*30 top-ups = 12.5 budget) - 5 allocated already;
		// the exact winner count depends on interleaving with top-ups, so check the invariants instead.
		if want := 10 + 0.25*float64(topups.Load()); math.Abs(pool.TotalBudget-want) > 1e-6 {
			t.Fatalf("pool.total_budget %v, want %v (lost top-up)", pool.TotalBudget, want)
		}
		if okAlloc.Load()+rejected.Load() != 30 {
			t.Fatalf("allocations won=%d rejected=%d, want 30 total", okAlloc.Load(), rejected.Load())
		}
		if pool.Allocated > pool.TotalBudget+1e-9 {
			t.Fatalf("pool overspent: allocated %v > budget %v", pool.Allocated, pool.TotalBudget)
		}
		var granted, spent, balance, basis float64
		db.Model(&data.BillingAccount{}).Select("SUM(total_granted)").Scan(&granted)
		db.Model(&data.BillingAccount{}).Select("SUM(total_spent)").Scan(&spent)
		db.Model(&data.BillingAccount{}).Select("SUM(balance)").Scan(&balance)
		db.Model(&data.BillingRecord{}).Select("COALESCE(SUM(cost_basis),0)").Scan(&basis)
		if math.Abs(granted-pool.Allocated) > 1e-6 {
			t.Fatalf("sum(granted) %v != pool.allocated %v (lost update)", granted, pool.Allocated)
		}
		if math.Abs(granted-spent-balance) > 1e-6 {
			t.Fatalf("granted %v - spent %v != balance %v", granted, spent, balance)
		}
		if math.Abs(pool.Consumed-basis) > 1e-6 || basis <= 0 {
			t.Fatalf("pool.consumed %v != sum(cost_basis) %v", pool.Consumed, basis)
		}
	})
}

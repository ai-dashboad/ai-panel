package service

import (
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/eventbus"
)

// A settled balance top-up tells the customer exactly once (docs/SUPPORT.md); repeats stay silent.
func TestSettlePublishesTopupEventOnce(t *testing.T) {
	s, _ := newTestService(t)
	eventbus.Reset()
	defer eventbus.Reset()
	got := make(chan eventbus.Event, 4)
	eventbus.Subscribe(func(e eventbus.Event) { got <- e })

	o := data.PaymentOrder{OrderNo: "EVT1", UserID: 1, Provider: "epay", Purpose: data.PaymentPurposeBalance,
		AmountCNY: 72, AmountUSD: 10, CreditUSD: 10, Status: data.PaymentStatusPending, ExpiresAt: time.Now().Add(time.Hour)}
	if err := s.DB.Create(&o).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ { // webhook retries
		if _, err := s.Settle("EVT1", "T1", ""); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case e := <-got:
		if e.Name != eventbus.TopupSuccess || e.UserID != 1 || e.Vars["amount"] != "10.00" || e.Vars["orderNo"] != "EVT1" {
			t.Fatalf("event: %+v", e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no event published")
	}
	select {
	case e := <-got:
		t.Fatalf("duplicate event for a repeated settle: %+v", e)
	case <-time.After(300 * time.Millisecond):
	}
}

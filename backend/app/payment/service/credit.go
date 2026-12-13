package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/eventbus"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SettleResult describes the outcome of Settle.
type SettleResult struct {
	// Credited is true only for the call that performed the pending->paid transition.
	Credited bool
	Order    data.PaymentOrder
}

// settleableStatuses can transition to paid. "expired"/"failed" are included because money may
// arrive after our local timeout (webhook retries, late crypto transfers).
var settleableStatuses = []string{data.PaymentStatusPending, data.PaymentStatusExpired, data.PaymentStatusFailed}

// Settle marks an order paid and applies its credit exactly once.
// The guarded UPDATE (status IN pending/expired/failed) runs inside the same transaction as the
// credit; concurrent or repeated calls see RowsAffected==0 and become no-ops.
func (s *PaymentService) Settle(orderNo, tradeNo, raw string) (*SettleResult, error) {
	res := &SettleResult{}
	err := data.RetryTx(s.DB, func(tx *gorm.DB) error {
		*res = SettleResult{} // the transaction may be re-run after a deadlock/serialization failure
		now := time.Now()
		updates := map[string]interface{}{
			"status":      data.PaymentStatusPaid,
			"paid_at":     now,
			"updated_at":  now,
			"fail_reason": "",
		}
		if tradeNo != "" {
			updates["provider_trade_no"] = tradeNo
		}
		if raw != "" {
			updates["raw_notify"] = raw
		}
		r := tx.Model(&data.PaymentOrder{}).
			Where("order_no = ? AND status IN ?", orderNo, settleableStatuses).
			Updates(updates)
		if r.Error != nil {
			return r.Error
		}
		var order data.PaymentOrder
		if err := tx.Where("order_no = ?", orderNo).First(&order).Error; err != nil {
			return err
		}
		res.Order = order
		if r.RowsAffected == 0 {
			return nil // already settled (or refunded): idempotent no-op
		}
		switch order.Purpose {
		case data.PaymentPurposeBalance:
			if err := creditBalance(tx, &order); err != nil {
				return err
			}
		case data.PaymentPurposeSKU:
			if err := createSKUOrder(tx, &order); err != nil {
				return err
			}
		default:
			return errors.New("unknown payment purpose")
		}
		res.Credited = true
		res.Order = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	if res.Credited && res.Order.Purpose == data.PaymentPurposeBalance {
		// tell the customer (docs/SUPPORT.md); asynchronous and best effort, never affects the settlement
		eventbus.Publish(eventbus.Event{
			Name: eventbus.TopupSuccess, UserID: res.Order.UserID,
			Vars: map[string]string{
				"amount":  fmt.Sprintf("%.2f", res.Order.CreditUSD),
				"orderNo": res.Order.OrderNo,
			},
		})
	}
	return res, nil
}

// creditBalance adds order.CreditUSD to the user's quota balance, grows the model pool by the same
// amount (real money entered the system) and writes a QuotaLedger row.
func creditBalance(tx *gorm.DB, o *data.PaymentOrder) error {
	if o.CreditUSD <= 0 {
		return errors.New("non-positive credit")
	}
	now := time.Now()

	// Lock order account -> pool (same as billing/admin); the pool is changed atomically.
	if err := ensurePoolRow(tx, now); err != nil {
		return err
	}
	var acc data.BillingAccount
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", o.UserID).First(&acc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		acc = data.BillingAccount{UserID: o.UserID, Currency: "USD", BillingRate: 1, UpdatedAt: now}
		err = tx.Create(&acc).Error
	}
	if err != nil {
		return err
	}
	acc.Balance += o.CreditUSD
	acc.TotalGranted += o.CreditUSD
	acc.UpdatedAt = now
	if err := tx.Save(&acc).Error; err != nil {
		return err
	}

	if err := tx.Model(&data.PoolAccount{}).Where("id = ?", 1).Updates(map[string]interface{}{
		"total_budget": gorm.Expr("total_budget + ?", o.CreditUSD),
		"allocated":    gorm.Expr("allocated + ?", o.CreditUSD),
		"updated_at":   now,
	}).Error; err != nil {
		return err
	}

	return tx.Create(&data.QuotaLedger{
		Kind: "payment_topup", UserID: o.UserID, AdminID: 0, Amount: o.CreditUSD,
		BalanceAfter: acc.Balance,
		Note:         fmt.Sprintf("Online payment %s via %s", o.OrderNo, o.Provider),
		CreatedAt:    now,
	}).Error
}

// ensurePoolRow creates the singleton pool row when missing (the seed normally has).
func ensurePoolRow(tx *gorm.DB, now time.Time) error {
	var n int64
	if err := tx.Model(&data.PoolAccount{}).Where("id = ?", 1).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	return tx.Create(&data.PoolAccount{ID: 1, Currency: "USD", UpdatedAt: now}).Error
}

// createSKUOrder creates the fulfilment-ready ExternalOrder for a paid SKU purchase.
func createSKUOrder(tx *gorm.DB, o *data.PaymentOrder) error {
	var sku data.ProductSKU
	if err := tx.Where("sku = ? AND platform = ?", o.SKU, data.RechargePlatform).First(&sku).Error; err != nil {
		return fmt.Errorf("sku %q missing: %w", o.SKU, err)
	}
	var user data.User
	_ = tx.First(&user, o.UserID).Error
	now := time.Now()
	uid := o.UserID
	ext := data.ExternalOrder{
		Platform:        data.RechargePlatform,
		ExternalOrderID: "RC-" + strings.ToUpper(uuid.NewString()[:8]),
		SKU:             o.SKU,
		BuyerNick:       user.Username,
		BuyerPhone:      o.BuyerPhone,
		BuyerEmail:      user.Email,
		BuyerMessage:    o.BuyerMessage,
		Quantity:        o.Quantity,
		Amount:          o.AmountCNY,
		UserID:          &uid,
		Status:          "pending", // paid; ready for admin fulfilment via Delivery
		CreatedAt:       now,
		UpdatedAt:       now,
		RawJSON: fmt.Sprintf(`{"skuName":%q,"category":%q,"badge":%q,"paymentOrderNo":%q,"paymentProvider":%q,"paid":true}`,
			sku.Name, sku.Category, sku.Badge, o.OrderNo, o.Provider),
	}
	if err := tx.Create(&ext).Error; err != nil {
		return err
	}
	if err := tx.Create(&data.DeliveryLog{
		OrderID: ext.ID, Action: "payment", Status: "success",
		Message:   fmt.Sprintf("Paid online (%s, %s); awaiting fulfilment", o.Provider, o.OrderNo),
		CreatedAt: now,
	}).Error; err != nil {
		return err
	}
	o.SKUOrderID = &ext.ID
	return tx.Model(&data.PaymentOrder{}).Where("id = ?", o.ID).Update("sku_order_id", ext.ID).Error
}

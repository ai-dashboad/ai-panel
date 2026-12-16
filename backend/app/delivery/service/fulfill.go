package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/eventbus"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FulfillResult is returned by fulfillOrder for tests and admin responses.
type FulfillResult struct {
	Order   data.ExternalOrder
	APIKey  string // plaintext once; empty when already delivered / no key issued
	Created bool   // true when this call performed delivery
}

// fulfillOrder creates/binds a user, issues a Panel API key, credits quota from the SKU,
// renders the delivery template, and marks the order delivered. Idempotent when already delivered.
func (s *DeliveryService) fulfillOrder(orderID int64) (*FulfillResult, error) {
	var out FulfillResult
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		var order data.ExternalOrder
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, orderID).Error; err != nil {
			return err
		}
		if order.Status == "delivered" && order.DeliveryContent != "" {
			out.Order = order
			return nil
		}
		if order.Status == "cancelled" {
			return errors.New("order cancelled")
		}

		var plat data.PlatformConfig
		_ = tx.Where("platform = ?", order.Platform).First(&plat).Error

		var sku data.ProductSKU
		if order.SKU != "" {
			_ = tx.Where("sku = ? AND enabled = ?", order.SKU, true).First(&sku).Error
		}

		userID, err := ensureDeliveryUser(tx, &order, plat.AutoCreateUser)
		if err != nil {
			return err
		}
		order.UserID = &userID

		var allowed []string
		if sku.AllowedModels != "" {
			_ = json.Unmarshal([]byte(sku.AllowedModels), &allowed)
			if len(allowed) == 0 {
				for _, p := range strings.Split(sku.AllowedModels, ",") {
					p = strings.TrimSpace(p)
					if p != "" {
						allowed = append(allowed, p)
					}
				}
			}
		}
		keyRow, full, err := issueDeliveryKey(tx, userID, fmt.Sprintf("delivery-%s", order.ExternalOrderID), allowed)
		if err != nil {
			return err
		}
		order.APIKeyID = keyRow.KeyID
		out.APIKey = full

		credit := sku.OfficialUSD
		if credit <= 0 && sku.PriceCNY > 0 {
			credit = sku.PriceCNY / 7.2
		}
		if credit > 0 {
			if err := creditDeliveryBalance(tx, userID, credit, order.ExternalOrderID); err != nil {
				return err
			}
		}

		tmpl := plat.DeliveryTemplate
		if tmpl == "" {
			tmpl = "Your API key: {{api_key}}\nBase URL: {{base_url}}\nOrder: {{order_id}}"
		}
		content := renderDeliveryTemplate(tmpl, map[string]string{
			"api_key":  full,
			"base_url": "https://ai.dtok.io/v1",
			"order_id": order.ExternalOrderID,
			"sku":      order.SKU,
			"buyer":    order.BuyerNick,
		})
		now := time.Now()
		order.Status = "delivered"
		order.DeliveryMethod = "api_key"
		order.DeliveryContent = content
		order.DeliveryTime = &now
		order.FailReason = ""
		order.UpdatedAt = now
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		if err := tx.Create(&data.DeliveryLog{
			OrderID: order.ID, Action: "fulfill", Status: "success",
			Message: "Auto-delivered API key + quota", CreatedAt: now,
		}).Error; err != nil {
			return err
		}
		out.Order = order
		out.Created = true
		return nil
	})
	if err != nil {
		_ = s.DB.Model(&data.ExternalOrder{}).Where("id = ?", orderID).Updates(map[string]interface{}{
			"status": "failed", "fail_reason": err.Error(), "updated_at": time.Now(),
		})
		_ = s.DB.Create(&data.DeliveryLog{
			OrderID: orderID, Action: "fulfill", Status: "failed",
			Message: err.Error(), CreatedAt: time.Now(),
		}).Error
		s.publishDelivery(orderID, false, err.Error())
		return nil, err
	}
	s.publishDelivery(out.Order.ID, true, "")
	return &out, nil
}

func (s *DeliveryService) publishDelivery(orderID int64, ok bool, reason string) {
	var order data.ExternalOrder
	if err := s.DB.First(&order, orderID).Error; err != nil {
		return
	}
	uid := int64(0)
	if order.UserID != nil {
		uid = *order.UserID
	}
	if uid <= 0 {
		return
	}
	vars := map[string]string{
		"orderNo": order.ExternalOrderID,
		"sku":     order.SKU,
	}
	if ok {
		// Never include DeliveryContent (may embed the plaintext API key).
		vars["content"] = "Your API access is ready. Open Connect to configure Claude / Cursor."
		base := strings.TrimRight(system.PublicBaseURL(s.DB), "/")
		if base != "" {
			vars["connectUrl"] = base + "/connect"
		} else {
			vars["connectUrl"] = "/connect"
		}
		eventbus.Publish(eventbus.Event{
			Name: eventbus.DeliveryFulfilled, UserID: uid, Vars: vars,
			DedupKey: "delivery_ok:" + strconv.FormatInt(order.ID, 10), DedupWindow: 24 * time.Hour,
		})
		return
	}
	vars["reason"] = reason
	eventbus.Publish(eventbus.Event{
		Name: eventbus.DeliveryFailed, UserID: uid, Vars: vars,
		DedupKey: "delivery_fail:" + strconv.FormatInt(order.ID, 10), DedupWindow: time.Hour,
	})
}

func ensureDeliveryUser(tx *gorm.DB, order *data.ExternalOrder, autoCreate bool) (int64, error) {
	if order.UserID != nil && *order.UserID > 0 {
		return *order.UserID, nil
	}
	email := strings.TrimSpace(order.BuyerEmail)
	nick := strings.TrimSpace(order.BuyerNick)
	if email != "" {
		var u data.User
		if err := tx.Where("email = ?", email).First(&u).Error; err == nil {
			return u.ID, nil
		}
	}
	if !autoCreate {
		return 0, errors.New("no user bound and autoCreateUser is off")
	}
	uname := nick
	if uname == "" {
		uname = "buyer_" + order.ExternalOrderID
	}
	uname = sanitizeUsername(uname)
	// ensure uniqueness
	base := uname
	for i := 0; i < 20; i++ {
		var n int64
		tx.Model(&data.User{}).Where("username = ?", uname).Count(&n)
		if n == 0 {
			break
		}
		uname = fmt.Sprintf("%s_%d", base, i+1)
	}
	if email == "" {
		email = uname + "@delivery.local"
	}
	pw := randomSecret(16)
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}
	now := time.Now()
	u := data.User{
		Username: uname, Email: email, PasswordHash: string(hash),
		DisplayName: nick, Role: "employee", Status: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := tx.Create(&u).Error; err != nil {
		return 0, err
	}
	_ = tx.Create(&data.BillingAccount{
		UserID: u.ID, Balance: 0, Currency: "USD", BillingRate: 1, UpdatedAt: now,
	}).Error
	return u.ID, nil
}

func sanitizeUsername(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		out = "buyer"
	}
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

func issueDeliveryKey(tx *gorm.DB, userID int64, name string, allowed []string) (data.APIKey, string, error) {
	full, keyID, prefix := genPanelKey()
	var allowedJSON string
	if len(allowed) > 0 {
		b, _ := json.Marshal(allowed)
		allowedJSON = string(b)
	}
	now := time.Now()
	sum := sha256.Sum256([]byte(full))
	row := data.APIKey{
		UserID: userID, KeyID: keyID, KeyHash: hex.EncodeToString(sum[:]), KeyPrefix: prefix,
		Name: name, Status: 1, AllowedModelsJSON: allowedJSON,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := tx.Create(&row).Error; err != nil {
		return row, "", err
	}
	return row, full, nil
}

func genPanelKey() (full, keyID, prefix string) {
	var b [24]byte
	_, _ = rand.Read(b[:])
	full = "sk-" + hex.EncodeToString(b[:])
	keyID = hex.EncodeToString(b[:6])
	prefix = full[:8] + "..." + full[len(full)-4:]
	return
}

func randomSecret(n int) string {
	var b []byte
	if n < 8 {
		n = 8
	}
	b = make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func creditDeliveryBalance(tx *gorm.DB, userID int64, credit float64, orderRef string) error {
	now := time.Now()
	var pool data.PoolAccount
	if err := tx.First(&pool, 1).Error; err != nil {
		pool = data.PoolAccount{ID: 1, TotalBudget: 0, Allocated: 0, UpdatedAt: now}
		if err := tx.Create(&pool).Error; err != nil {
			return err
		}
	}
	var acc data.BillingAccount
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&acc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		acc = data.BillingAccount{UserID: userID, Currency: "USD", BillingRate: 1, UpdatedAt: now}
		err = tx.Create(&acc).Error
	}
	if err != nil {
		return err
	}
	acc.Balance += credit
	acc.TotalGranted += credit
	acc.UpdatedAt = now
	if err := tx.Save(&acc).Error; err != nil {
		return err
	}
	if err := tx.Model(&data.PoolAccount{}).Where("id = ?", 1).Updates(map[string]interface{}{
		"total_budget": gorm.Expr("total_budget + ?", credit),
		"allocated":    gorm.Expr("allocated + ?", credit),
		"updated_at":   now,
	}).Error; err != nil {
		return err
	}
	return tx.Create(&data.QuotaLedger{
		UserID: userID, Kind: "delivery_fulfill", Amount: credit,
		BalanceAfter: acc.Balance, Note: "delivery " + orderRef, CreatedAt: now,
	}).Error
}

func renderDeliveryTemplate(tmpl string, vars map[string]string) string {
	out := tmpl
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}

package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

type webhookOrderBody struct {
	ExternalOrderID string  `json:"externalOrderId"`
	ExternalItemID  string  `json:"externalItemId"`
	SKU             string  `json:"sku"`
	BuyerNick       string  `json:"buyerNick"`
	BuyerPhone      string  `json:"buyerPhone"`
	BuyerEmail      string  `json:"buyerEmail"`
	BuyerMessage    string  `json:"buyerMessage"`
	Quantity        int     `json:"quantity"`
	Amount          float64 `json:"amount"`
}

func (s *DeliveryService) registerFulfillRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/webhooks/{platform}", s.platformWebhook)
	mux.HandleFunc("POST /api/v1/admin/orders/{id}/fulfill", s.adminFulfill)
}

func (s *DeliveryService) platformWebhook(w http.ResponseWriter, r *http.Request) {
	platform := strings.ToLower(strings.TrimSpace(r.PathValue("platform")))
	if platform == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "platform required")
		return
	}
	var plat data.PlatformConfig
	if err := s.DB.Where("platform = ? AND enabled = ?", platform, true).First(&plat).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "platform not found or disabled")
		return
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if secret := strings.TrimSpace(plat.WebhookSecret); secret != "" {
		sig := r.Header.Get("X-Webhook-Signature")
		if sig == "" {
			sig = r.Header.Get("X-Signature")
		}
		if !validWebhookHMAC(secret, raw, sig) {
			response.WriteFail(w, 200, bizerr.Unauthorized, "invalid webhook signature")
			return
		}
	}
	var body webhookOrderBody
	if err := json.Unmarshal(raw, &body); err != nil || strings.TrimSpace(body.ExternalOrderID) == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "externalOrderId required")
		return
	}
	if body.Quantity < 1 {
		body.Quantity = 1
	}
	now := time.Now()
	var existing data.ExternalOrder
	err := s.DB.Where("platform = ? AND external_order_id = ?", platform, body.ExternalOrderID).First(&existing).Error
	if err == nil {
		// idempotent: if already delivered, return success; else try fulfill again
		if existing.Status != "delivered" && plat.AutoDelivery {
			res, ferr := s.fulfillOrder(existing.ID)
			if ferr != nil {
				response.WriteFail(w, 200, bizerr.InternalError, ferr.Error())
				return
			}
			response.WriteOK(w, map[string]interface{}{"order": orderDTO(res.Order), "idempotent": true, "fulfilled": res.Created})
			return
		}
		response.WriteOK(w, map[string]interface{}{"order": orderDTO(existing), "idempotent": true})
		return
	}
	order := data.ExternalOrder{
		Platform: platform, ExternalOrderID: body.ExternalOrderID, ExternalItemID: body.ExternalItemID,
		SKU: body.SKU, BuyerNick: body.BuyerNick, BuyerPhone: body.BuyerPhone, BuyerEmail: body.BuyerEmail,
		BuyerMessage: body.BuyerMessage, Quantity: body.Quantity, Amount: body.Amount,
		Status: "pending", RawJSON: string(raw), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&order).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	_ = s.DB.Create(&data.DeliveryLog{
		OrderID: order.ID, Action: "webhook", Status: "success",
		Message: "Order accepted", CreatedAt: now,
	}).Error
	if plat.AutoDelivery {
		res, ferr := s.fulfillOrder(order.ID)
		if ferr != nil {
			response.WriteFail(w, 200, bizerr.InternalError, ferr.Error())
			return
		}
		response.WriteOK(w, map[string]interface{}{"order": orderDTO(res.Order), "fulfilled": true})
		return
	}
	response.WriteOK(w, map[string]interface{}{"order": orderDTO(order), "fulfilled": false})
}

func (s *DeliveryService) adminFulfill(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	res, err := s.fulfillOrder(id)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	out := orderDTO(res.Order)
	if res.APIKey != "" {
		out["fullKey"] = res.APIKey // shown once to admin
	}
	response.WriteOK(w, out)
}

func validWebhookHMAC(secret string, body []byte, header string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	// accept raw hex or sha256=<hex>
	header = strings.TrimPrefix(strings.ToLower(header), "sha256=")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(header))
}

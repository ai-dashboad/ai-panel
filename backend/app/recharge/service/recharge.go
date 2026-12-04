package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type RechargeService struct{ DB *gorm.DB }

func (s *RechargeService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/recharge/skus", s.listSKUs)
	mux.HandleFunc("POST /api/v1/recharge/orders", s.createOrder)
	mux.HandleFunc("GET /api/v1/recharge/orders/mine", s.myOrders)
	mux.HandleFunc("GET /api/v1/recharge/orders/{id}", s.getMyOrder)
}

func (s *RechargeService) listSKUs(w http.ResponseWriter, r *http.Request) {
	q := s.DB.Where("enabled = ? AND platform = ?", true, data.RechargePlatform)
	if cat := r.URL.Query().Get("category"); cat != "" {
		q = q.Where("category = ?", cat)
	}
	var rows []data.ProductSKU
	q.Order("sort_order asc, id asc").Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]interface{}{
			"id": row.ID, "platform": row.Platform, "sku": row.SKU, "name": row.Name,
			"description": row.Description, "category": row.Category,
			"priceCny": row.PriceCNY, "officialUsd": row.OfficialUSD, "badge": row.Badge,
			"sortOrder": row.SortOrder, "validityDays": row.ValidityDays, "quotaType": row.QuotaType,
		})
	}
	response.WriteOK(w, out)
}

type createOrderReq struct {
	SKU          string `json:"sku"`
	Quantity     int    `json:"quantity"`
	BuyerNick    string `json:"buyerNick"`
	BuyerPhone   string `json:"buyerPhone"`
	BuyerEmail   string `json:"buyerEmail"`
	BuyerMessage string `json:"buyerMessage"`
}

func (s *RechargeService) createOrder(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var req createOrderReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.SKU) == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "sku required")
		return
	}
	if req.Quantity <= 0 {
		req.Quantity = 1
	}
	var sku data.ProductSKU
	if err := s.DB.Where("sku = ? AND platform = ? AND enabled = ?", req.SKU, data.RechargePlatform, true).First(&sku).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "sku not found")
		return
	}
	var user data.User
	_ = s.DB.First(&user, uid).Error
	now := time.Now()
	orderID := fmt.Sprintf("RC-%s", strings.ToUpper(uuid.NewString()[:8]))
	nick := req.BuyerNick
	if nick == "" {
		nick = user.Username
	}
	email := req.BuyerEmail
	if email == "" {
		email = user.Email
	}
	uidCopy := uid
	row := data.ExternalOrder{
		Platform: data.RechargePlatform, ExternalOrderID: orderID, SKU: sku.SKU,
		BuyerNick: nick, BuyerPhone: req.BuyerPhone, BuyerEmail: email, BuyerMessage: req.BuyerMessage,
		Quantity: req.Quantity, Amount: sku.PriceCNY * float64(req.Quantity),
		UserID: &uidCopy, Status: "pending", CreatedAt: now, UpdatedAt: now,
		RawJSON: fmt.Sprintf(`{"skuName":%q,"category":%q,"badge":%q}`, sku.Name, sku.Category, sku.Badge),
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	_ = s.DB.Create(&data.DeliveryLog{
		OrderID: row.ID, Action: "create", Status: "pending",
		Message: "User applied for recharge fulfillment", CreatedAt: now,
	}).Error
	response.WriteOK(w, orderDTO(row, &sku))
}

func (s *RechargeService) myOrders(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	var rows []data.ExternalOrder
	s.DB.Where("platform = ? AND user_id = ?", data.RechargePlatform, uid).
		Order("id desc").Limit(100).Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, orderDTO(row, nil))
	}
	response.WriteOK(w, out)
}

func (s *RechargeService) getMyOrder(w http.ResponseWriter, r *http.Request) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.ExternalOrder
	if err := s.DB.Where("id = ? AND platform = ? AND user_id = ?", id, data.RechargePlatform, uid).First(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "order not found")
		return
	}
	response.WriteOK(w, orderDTO(row, nil))
}

func orderDTO(row data.ExternalOrder, sku *data.ProductSKU) map[string]interface{} {
	m := map[string]interface{}{
		"id": row.ID, "platform": row.Platform, "externalOrderId": row.ExternalOrderID,
		"sku": row.SKU, "buyerNick": row.BuyerNick, "buyerPhone": row.BuyerPhone,
		"buyerEmail": row.BuyerEmail, "buyerMessage": row.BuyerMessage,
		"quantity": row.Quantity, "amount": row.Amount, "currency": "CNY",
		"status": row.Status, "deliveryContent": row.DeliveryContent, "deliveryTime": row.DeliveryTime,
		"failReason": row.FailReason, "createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
	}
	if sku != nil {
		m["skuName"] = sku.Name
		m["category"] = sku.Category
		m["badge"] = sku.Badge
	}
	return m
}

package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	connectsvc "github.com/ai-dashboad/ai-panel/backend/app/connect/service"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

// DeliveryService ports the old Java external-order delivery admin APIs.
type DeliveryService struct{ DB *gorm.DB }

func (s *DeliveryService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/platforms", s.listPlatforms)
	mux.HandleFunc("POST /api/v1/admin/platforms", s.createPlatform)
	mux.HandleFunc("GET /api/v1/admin/platforms/{id}", s.getPlatform)
	mux.HandleFunc("PUT /api/v1/admin/platforms/{id}", s.updatePlatform)
	mux.HandleFunc("DELETE /api/v1/admin/platforms/{id}", s.deletePlatform)
	mux.HandleFunc("GET /api/v1/admin/platforms/webhook-url/{platform}", s.webhookURL)

	mux.HandleFunc("GET /api/v1/admin/skus", s.listSKUs)
	mux.HandleFunc("POST /api/v1/admin/skus", s.createSKU)
	mux.HandleFunc("GET /api/v1/admin/skus/{id}", s.getSKU)
	mux.HandleFunc("PUT /api/v1/admin/skus/{id}", s.updateSKU)
	mux.HandleFunc("DELETE /api/v1/admin/skus/{id}", s.deleteSKU)

	mux.HandleFunc("GET /api/v1/admin/orders", s.listOrders)
	mux.HandleFunc("GET /api/v1/admin/orders/{id}", s.getOrder)
	mux.HandleFunc("GET /api/v1/admin/orders/{id}/logs", s.orderLogs)
	mux.HandleFunc("POST /api/v1/admin/orders/{id}/retry", s.retryOrder)
	mux.HandleFunc("POST /api/v1/admin/orders/{id}/cancel", s.cancelOrder)
	mux.HandleFunc("POST /api/v1/admin/orders/retry-failed", s.retryFailed)
	s.registerFulfillRoutes(mux)
}

func (s *DeliveryService) listPlatforms(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	base, _ := connectsvc.ResolvePublicBaseURL(s.DB, r)
	var rows []data.PlatformConfig
	s.DB.Order("id asc").Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, platformDTO(row, base))
	}
	response.WriteOK(w, out)
}

func (s *DeliveryService) getPlatform(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.PlatformConfig
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "platform not found")
		return
	}
	base, _ := connectsvc.ResolvePublicBaseURL(s.DB, r)
	response.WriteOK(w, platformDTO(row, base))
}

type platformReq struct {
	Platform         string `json:"platform"`
	Name             string `json:"name"`
	AppKey           string `json:"appKey"`
	AppSecret        string `json:"appSecret"`
	WebhookSecret    string `json:"webhookSecret"`
	DeliveryTemplate string `json:"deliveryTemplate"`
	AutoCreateUser   *bool  `json:"autoCreateUser"`
	AutoDelivery     *bool  `json:"autoDelivery"`
	Enabled          *bool  `json:"enabled"`
	Config           string `json:"config"`
}

func (s *DeliveryService) createPlatform(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var req platformReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Platform) == "" || strings.TrimSpace(req.Name) == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "platform and name required")
		return
	}
	now := time.Now()
	code := strings.ToLower(strings.TrimSpace(req.Platform))
	base, _ := connectsvc.ResolvePublicBaseURL(s.DB, r)
	row := data.PlatformConfig{
		Platform: code,
		Name:     req.Name, AppKey: req.AppKey, AppSecret: req.AppSecret, WebhookSecret: req.WebhookSecret,
		DeliveryTemplate: req.DeliveryTemplate, ConfigJSON: req.Config,
		AutoCreateUser: true, AutoDelivery: true, Enabled: true,
		WebhookURL: liveWebhookURL(base, code),
		CreatedAt:  now, UpdatedAt: now,
	}
	if req.AutoCreateUser != nil {
		row.AutoCreateUser = *req.AutoCreateUser
	}
	if req.AutoDelivery != nil {
		row.AutoDelivery = *req.AutoDelivery
	}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "create failed: "+err.Error())
		return
	}
	response.WriteOK(w, platformDTO(row, base))
}

func (s *DeliveryService) updatePlatform(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.PlatformConfig
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "platform not found")
		return
	}
	var req platformReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Name != "" {
		row.Name = req.Name
	}
	if req.AppKey != "" {
		row.AppKey = req.AppKey
	}
	if req.AppSecret != "" {
		row.AppSecret = req.AppSecret
	}
	if req.WebhookSecret != "" {
		row.WebhookSecret = req.WebhookSecret
	}
	if req.DeliveryTemplate != "" {
		row.DeliveryTemplate = req.DeliveryTemplate
	}
	if req.Config != "" {
		row.ConfigJSON = req.Config
	}
	if req.AutoCreateUser != nil {
		row.AutoCreateUser = *req.AutoCreateUser
	}
	if req.AutoDelivery != nil {
		row.AutoDelivery = *req.AutoDelivery
	}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	base, _ := connectsvc.ResolvePublicBaseURL(s.DB, r)
	response.WriteOK(w, platformDTO(row, base))
}

func (s *DeliveryService) deletePlatform(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = s.DB.Delete(&data.PlatformConfig{}, id).Error
	response.WriteOK(w, map[string]bool{"deleted": true})
}

func (s *DeliveryService) webhookURL(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	base, _ := connectsvc.ResolvePublicBaseURL(s.DB, r)
	response.WriteOK(w, liveWebhookURL(base, r.PathValue("platform")))
}

func (s *DeliveryService) listSKUs(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	q := s.DB.Model(&data.ProductSKU{})
	if p := r.URL.Query().Get("platform"); p != "" {
		q = q.Where("platform = ?", p)
	}
	var rows []data.ProductSKU
	q.Order("id asc").Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, skuDTO(row))
	}
	response.WriteOK(w, out)
}

func (s *DeliveryService) getSKU(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.ProductSKU
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "sku not found")
		return
	}
	response.WriteOK(w, skuDTO(row))
}

type skuReq struct {
	Platform      string `json:"platform"`
	SKU           string `json:"sku"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	QuotaType     string `json:"quotaType"`
	QuotaTokens   *int64 `json:"quotaTokens"`
	QuotaRequests *int64 `json:"quotaRequests"`
	ValidityDays  *int   `json:"validityDays"`
	AllowedModels string `json:"allowedModels"`
	RateLimit     *int   `json:"rateLimit"`
	Enabled       *bool  `json:"enabled"`
}

func (s *DeliveryService) createSKU(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	var req skuReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.SKU) == "" || strings.TrimSpace(req.Name) == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "sku and name required")
		return
	}
	now := time.Now()
	row := data.ProductSKU{
		Platform: req.Platform, SKU: req.SKU, Name: req.Name, Description: req.Description,
		QuotaType: "tokens", ValidityDays: 30, AllowedModels: req.AllowedModels, Enabled: true,
		CreatedAt: now, UpdatedAt: now,
	}
	if req.QuotaType != "" {
		row.QuotaType = req.QuotaType
	}
	if req.QuotaTokens != nil {
		row.QuotaTokens = *req.QuotaTokens
	}
	if req.QuotaRequests != nil {
		row.QuotaRequests = *req.QuotaRequests
	}
	if req.ValidityDays != nil {
		row.ValidityDays = *req.ValidityDays
	}
	row.RateLimit = req.RateLimit
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	if err := s.DB.Create(&row).Error; err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, err.Error())
		return
	}
	response.WriteOK(w, skuDTO(row))
}

func (s *DeliveryService) updateSKU(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.ProductSKU
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "sku not found")
		return
	}
	var req skuReq
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Name != "" {
		row.Name = req.Name
	}
	if req.Description != "" {
		row.Description = req.Description
	}
	if req.QuotaType != "" {
		row.QuotaType = req.QuotaType
	}
	if req.QuotaTokens != nil {
		row.QuotaTokens = *req.QuotaTokens
	}
	if req.QuotaRequests != nil {
		row.QuotaRequests = *req.QuotaRequests
	}
	if req.ValidityDays != nil {
		row.ValidityDays = *req.ValidityDays
	}
	if req.AllowedModels != "" {
		row.AllowedModels = req.AllowedModels
	}
	if req.RateLimit != nil {
		row.RateLimit = req.RateLimit
	}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	if req.Platform != "" {
		row.Platform = req.Platform
	}
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	response.WriteOK(w, skuDTO(row))
}

func (s *DeliveryService) deleteSKU(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	_ = s.DB.Delete(&data.ProductSKU{}, id).Error
	response.WriteOK(w, map[string]bool{"deleted": true})
}

func (s *DeliveryService) listOrders(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("pageNum"))
	size, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	q := s.DB.Model(&data.ExternalOrder{})
	if p := r.URL.Query().Get("platform"); p != "" {
		q = q.Where("platform = ?", p)
	}
	if st := r.URL.Query().Get("status"); st != "" {
		q = q.Where("status = ?", st)
	}
	if kw := strings.TrimSpace(r.URL.Query().Get("keyword")); kw != "" {
		q = data.WhereContains(q, kw, "external_order_id", "buyer_nick", "sku")
	}
	var total int64
	q.Count(&total)
	var rows []data.ExternalOrder
	q.Order("id desc").Limit(size).Offset((page - 1) * size).Find(&rows)
	list := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		list = append(list, orderDTO(row))
	}
	totalPages := int((total + int64(size) - 1) / int64(size))
	response.WriteOK(w, map[string]interface{}{
		"total": total, "pageNum": page, "pageSize": size, "totalPages": totalPages,
		"list": list, "hasNext": page < totalPages, "hasPrevious": page > 1,
	})
}

func (s *DeliveryService) getOrder(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.ExternalOrder
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "order not found")
		return
	}
	response.WriteOK(w, orderDTO(row))
}

func (s *DeliveryService) orderLogs(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var rows []data.DeliveryLog
	s.DB.Where("order_id = ?", id).Order("id asc").Find(&rows)
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]interface{}{
			"id": row.ID, "orderId": row.OrderID, "action": row.Action,
			"status": row.Status, "message": row.Message, "createdAt": row.CreatedAt,
		})
	}
	response.WriteOK(w, out)
}

func (s *DeliveryService) retryOrder(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.ExternalOrder
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "order not found")
		return
	}
	row.RetryCount++
	row.FailReason = ""
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	_ = s.DB.Create(&data.DeliveryLog{
		OrderID: row.ID, Action: "retry", Status: "success",
		Message: "Manual retry → fulfill", CreatedAt: time.Now(),
	}).Error
	res, err := s.fulfillOrder(id)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	response.WriteOK(w, orderDTO(res.Order))
}

func (s *DeliveryService) cancelOrder(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var row data.ExternalOrder
	if err := s.DB.First(&row, id).Error; err != nil {
		response.WriteFail(w, 200, bizerr.NotFound, "order not found")
		return
	}
	row.Status = "cancelled"
	row.UpdatedAt = time.Now()
	_ = s.DB.Save(&row).Error
	_ = s.DB.Create(&data.DeliveryLog{
		OrderID: row.ID, Action: "cancel", Status: "success",
		Message: "Order cancelled", CreatedAt: time.Now(),
	}).Error
	response.WriteOK(w, orderDTO(row))
}

func (s *DeliveryService) retryFailed(w http.ResponseWriter, r *http.Request) {
	if _, ok := mw.RequireAdmin(s.DB, w, r); !ok {
		return
	}
	maxRetry, _ := strconv.Atoi(r.URL.Query().Get("maxRetryCount"))
	if maxRetry < 1 {
		maxRetry = 3
	}
	res := s.DB.Model(&data.ExternalOrder{}).
		Where("status = ? AND retry_count < ?", "failed", maxRetry).
		Updates(map[string]interface{}{
			"status": "processing", "retry_count": gorm.Expr("retry_count + 1"), "updated_at": time.Now(),
		})
	response.WriteOK(w, res.RowsAffected)
}

func liveWebhookURL(base, platform string) string {
	code := strings.ToLower(strings.TrimSpace(platform))
	if base == "" {
		base = "http://localhost"
	}
	return fmt.Sprintf("%s/api/v1/webhooks/%s", strings.TrimRight(base, "/"), code)
}

func platformDTO(row data.PlatformConfig, publicBase string) map[string]interface{} {
	// Always emit a live URL from the current public origin — never trust a seeded/stale host.
	url := liveWebhookURL(publicBase, row.Platform)
	return map[string]interface{}{
		"id": row.ID, "platform": row.Platform, "name": row.Name, "appKey": row.AppKey,
		"webhookUrl": url, "deliveryTemplate": row.DeliveryTemplate,
		"autoCreateUser": row.AutoCreateUser, "autoDelivery": row.AutoDelivery,
		"enabled": row.Enabled, "config": row.ConfigJSON,
		"createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
	}
}

func skuDTO(row data.ProductSKU) map[string]interface{} {
	return map[string]interface{}{
		"id": row.ID, "platform": row.Platform, "sku": row.SKU, "name": row.Name,
		"description": row.Description, "category": row.Category,
		"priceCny": row.PriceCNY, "officialUsd": row.OfficialUSD, "badge": row.Badge,
		"sortOrder": row.SortOrder, "quotaType": row.QuotaType,
		"quotaTokens": row.QuotaTokens, "quotaRequests": row.QuotaRequests,
		"validityDays": row.ValidityDays, "allowedModels": row.AllowedModels,
		"rateLimit": row.RateLimit, "enabled": row.Enabled,
		"createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
	}
}

func orderDTO(row data.ExternalOrder) map[string]interface{} {
	return map[string]interface{}{
		"id": row.ID, "platform": row.Platform, "externalOrderId": row.ExternalOrderID,
		"externalItemId": row.ExternalItemID, "sku": row.SKU, "buyerNick": row.BuyerNick,
		"buyerPhone": row.BuyerPhone, "buyerEmail": row.BuyerEmail, "buyerMessage": row.BuyerMessage,
		"quantity": row.Quantity, "amount": row.Amount, "userId": row.UserID, "apiKeyId": row.APIKeyID,
		"status": row.Status, "deliveryMethod": row.DeliveryMethod, "deliveryContent": row.DeliveryContent,
		"deliveryTime": row.DeliveryTime, "failReason": row.FailReason, "retryCount": row.RetryCount,
		"createdAt": row.CreatedAt, "updatedAt": row.UpdatedAt,
	}
}

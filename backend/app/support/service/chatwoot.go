package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

const syncThrottle = 10 * time.Minute

// balanceTier coarsens a balance so the helpdesk never stores the exact amount.
func balanceTier(b float64) string {
	switch {
	case b <= 0:
		return "empty"
	case b < 5:
		return "under_5"
	case b < 50:
		return "5_to_50"
	case b < 500:
		return "50_to_500"
	default:
		return "over_500"
	}
}

// syncContact upserts the user's Chatwoot contact with non-sensitive attributes (docs/SUPPORT.md
// 4.1). Best effort: errors are swallowed (the widget works without it) and calls are throttled.
func (s *SupportService) syncContact(uid int64) {
	s.syncMu.Lock()
	if t, ok := s.syncAt[uid]; ok && time.Since(t) < syncThrottle {
		s.syncMu.Unlock()
		return
	}
	s.syncAt[uid] = time.Now()
	s.syncMu.Unlock()
	_ = s.syncContactNow(uid)
}

func (s *SupportService) syncContactNow(uid int64) error {
	st := loadSettings(s.DB)
	cw := st.Chatwoot
	if !st.Enabled || cw.BaseURL == "" || cw.APIToken == "" || cw.AccountID == "" {
		return errors.New("chatwoot not configured")
	}
	var u data.User
	if err := s.DB.First(&u, uid).Error; err != nil {
		return err
	}
	var acc data.BillingAccount
	s.DB.Where("user_id = ?", uid).Limit(1).Find(&acc)
	var paid int64
	s.DB.Model(&data.PaymentOrder{}).Where("user_id = ? AND status = ?", uid, data.PaymentStatusPaid).Count(&paid)
	var last data.PaymentOrder
	s.DB.Where("user_id = ? AND status = ?", uid, data.PaymentStatusPaid).Order("paid_at DESC").Limit(1).Find(&last)
	attrs := map[string]interface{}{
		"panel_user_id":    uid,
		"panel_username":   u.Username,
		"panel_role":       u.Role,
		"balance_tier":     balanceTier(acc.Balance),
		"paid_orders":      paid,
		"panel_language":   normalizeLang(u.Language),
		"panel_registered": u.CreatedAt.UTC().Format("2006-01-02"),
	}
	if last.PaidAt != nil {
		attrs["last_topup_at"] = last.PaidAt.UTC().Format("2006-01-02")
	}
	name := u.DisplayName
	if name == "" {
		name = u.Username
	}
	body := map[string]interface{}{
		"identifier": identifierFor(uid), "name": name, "email": u.Email, "custom_attributes": attrs,
	}
	c := &chatwootClient{base: cw.BaseURL, account: cw.AccountID, token: cw.APIToken, http: s.notifier().client()}
	return c.upsertContact(identifierFor(uid), body)
}

type chatwootClient struct {
	base, account, token string
	http                 *http.Client
}

func (c *chatwootClient) do(method, path string, in interface{}, out interface{}) (int, error) {
	var rdr io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		rdr = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/api/v1/accounts/"+url.PathEscape(c.account)+path, rdr)
	if err != nil {
		return 0, errors.New("chatwoot: bad request")
	}
	req.Header.Set("api_access_token", c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, scrub(err.Error(), c.token)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("chatwoot: HTTP %d", resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, errors.New("chatwoot: unexpected response")
		}
	}
	return resp.StatusCode, nil
}

func (c *chatwootClient) findContact(identifier string) (int64, error) {
	var res struct {
		Payload []struct {
			ID         int64  `json:"id"`
			Identifier string `json:"identifier"`
		} `json:"payload"`
	}
	if _, err := c.do(http.MethodGet, "/contacts/search?q="+url.QueryEscape(identifier), nil, &res); err != nil {
		return 0, err
	}
	for _, p := range res.Payload {
		if p.Identifier == identifier {
			return p.ID, nil
		}
	}
	return 0, nil
}

func (c *chatwootClient) upsertContact(identifier string, body map[string]interface{}) error {
	update := func(id int64) error {
		_, err := c.do(http.MethodPut, fmt.Sprintf("/contacts/%d", id), body, nil)
		return err
	}
	id, err := c.findContact(identifier)
	if err != nil {
		return err
	}
	if id != 0 {
		return update(id)
	}
	if _, err := c.do(http.MethodPost, "/contacts", body, nil); err != nil {
		// most often a race with the widget creating the same contact: look again and update
		if id, ferr := c.findContact(identifier); ferr == nil && id != 0 {
			return update(id)
		}
		return err
	}
	return nil
}

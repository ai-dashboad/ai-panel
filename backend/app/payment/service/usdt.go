package service

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

const (
	tronGridDefault   = "https://api.trongrid.io"
	usdtTRC20Contract = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
	usdtModeTronGrid  = "trongrid"
	usdtModeEpusdt    = "epusdt"
	usdtUniqueSlots   = 99 // thousandths of a USDT appended to the base amount
	usdtDecimals      = 6
	usdtMicroPerUnit  = 1_000_000
)

// USDT (TRC20). Two modes:
//   - trongrid: unique per-order amount to a fixed address, confirmed by polling TronGrid.
//   - epusdt: delegate to an Epusdt-compatible gateway (MD5 signed API + callback).
type usdtProvider struct {
	mode      string
	tronGrid  string
	apiKey    string
	address   string
	contract  string
	epusdtURL string
	token     string
	deps      *Deps
}

func usdtSpec() Spec {
	return Spec{
		Code: ProviderUSDT,
		Fields: []FieldSpec{
			{Key: "mode", Default: usdtModeTronGrid, Options: []string{usdtModeTronGrid, usdtModeEpusdt}},
			{Key: "address"},
			{Key: "tronGridUrl", Default: tronGridDefault},
			{Key: "apiKey", Secret: true},
			{Key: "contract", Default: usdtTRC20Contract},
			{Key: "epusdtApiUrl"},
			{Key: "epusdtToken", Secret: true},
		},
		Channels: func(Config) []string { return nil },
		Kind: func(cfg Config) string {
			if cfg.get("mode") == usdtModeEpusdt {
				return "redirect"
			}
			return "address"
		},
		New: func(cfg Config, deps *Deps) Provider { return newUSDT(cfg, deps) },
	}
}

func newUSDT(cfg Config, deps *Deps) *usdtProvider {
	mode := cfg.get("mode")
	if mode != usdtModeEpusdt {
		mode = usdtModeTronGrid
	}
	tg := strings.TrimRight(strings.TrimSpace(cfg.get("tronGridUrl")), "/")
	if tg == "" {
		tg = tronGridDefault
	}
	contract := strings.TrimSpace(cfg.get("contract"))
	if contract == "" {
		contract = usdtTRC20Contract
	}
	return &usdtProvider{
		mode: mode, tronGrid: tg, apiKey: strings.TrimSpace(cfg.get("apiKey")),
		address: strings.TrimSpace(cfg.get("address")), contract: contract,
		epusdtURL: strings.TrimRight(strings.TrimSpace(cfg.get("epusdtApiUrl")), "/"),
		token:     strings.TrimSpace(cfg.get("epusdtToken")),
		deps:      deps,
	}
}

// usdtConfigured reports whether the selected mode has the required fields.
func usdtConfigured(cfg Config) bool {
	if cfg.get("mode") == usdtModeEpusdt {
		return strings.TrimSpace(cfg.get("epusdtApiUrl")) != "" && strings.TrimSpace(cfg.get("epusdtToken")) != ""
	}
	return strings.TrimSpace(cfg.get("address")) != ""
}

func (p *usdtProvider) Code() string { return ProviderUSDT }

// usdtMicro converts a USDT amount to integer micro units.
func usdtMicro(v float64) int64 { return int64(math.Round(v * usdtMicroPerUnit)) }

func (p *usdtProvider) CreatePayment(ctx context.Context, o *data.PaymentOrder, env CreateEnv) (*PayResult, error) {
	if p.mode == usdtModeEpusdt {
		return p.createEpusdt(ctx, o, env)
	}
	base := round2(o.AmountUSD)
	if base < 0.01 {
		return nil, errors.New("amount too small")
	}
	start := randInt(usdtUniqueSlots)
	for i := 0; i < usdtUniqueSlots; i++ {
		n := (start+i)%usdtUniqueSlots + 1
		micro := usdtMicro(base) + int64(n)*1000
		if p.deps != nil && p.deps.AmountTaken != nil && p.deps.AmountTaken(micro) {
			continue
		}
		amt := float64(micro) / usdtMicroPerUnit
		return &PayResult{PayAddress: p.address, QRCode: p.address, PayAmount: amt, Currency: "USDT"}, nil
	}
	return nil, errors.New("too many pending USDT orders for this amount, retry later")
}

// ---- TronGrid polling ----

type tronTransfers struct {
	Data []struct {
		TransactionID string `json:"transaction_id"`
		BlockTS       int64  `json:"block_timestamp"`
		To            string `json:"to"`
		Type          string `json:"type"`
		Value         string `json:"value"`
		TokenInfo     struct {
			Decimals int    `json:"decimals"`
			Address  string `json:"address"`
		} `json:"token_info"`
	} `json:"data"`
}

// matchTronTransfer scans a TronGrid TRC20 response for an incoming transfer of exactly wantMicro
// (6-decimal units) to address at/after minTsMs. Returns the transaction id.
func matchTronTransfer(body []byte, address string, wantMicro int64, minTsMs int64) (string, bool) {
	var resp tronTransfers
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", false
	}
	want := big.NewInt(wantMicro)
	for _, tx := range resp.Data {
		if tx.Type != "Transfer" || tx.To != address || tx.BlockTS < minTsMs || tx.TransactionID == "" {
			continue
		}
		dec := tx.TokenInfo.Decimals
		if dec == 0 {
			dec = usdtDecimals
		}
		v, ok := new(big.Int).SetString(tx.Value, 10)
		if !ok {
			continue
		}
		// normalise to 6 decimals
		switch {
		case dec > usdtDecimals:
			v.Div(v, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(dec-usdtDecimals)), nil))
		case dec < usdtDecimals:
			v.Mul(v, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(usdtDecimals-dec)), nil))
		}
		if v.Cmp(want) == 0 {
			return tx.TransactionID, true
		}
	}
	return "", false
}

// FindTransfer queries TronGrid for a confirmed transfer matching the order's unique amount.
func (p *usdtProvider) FindTransfer(ctx context.Context, o *data.PaymentOrder) (string, bool, error) {
	if p.mode != usdtModeTronGrid || p.address == "" {
		return "", false, nil
	}
	q := url.Values{}
	q.Set("only_confirmed", "true")
	q.Set("only_to", "true")
	q.Set("limit", "200")
	q.Set("contract_address", p.contract)
	q.Set("min_timestamp", strconv.FormatInt(o.CreatedAt.Add(-time1m).UnixMilli(), 10))
	u := fmt.Sprintf("%s/v1/accounts/%s/transactions/trc20?%s", p.tronGrid, url.PathEscape(p.address), q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", false, err
	}
	if p.apiKey != "" {
		req.Header.Set("TRON-PRO-API-KEY", p.apiKey)
	}
	resp, err := p.deps.client().Do(req)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "", false, fmt.Errorf("trongrid status %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	tx, ok := matchTronTransfer(body, p.address, usdtMicro(o.PayAmount), o.CreatedAt.Add(-time1m).UnixMilli())
	return tx, ok, nil
}

// ---- Epusdt gateway ----

func epusdtSign(params map[string]string, token string) string {
	str := joinSorted(params, func(k, v string) bool { return k != "signature" && v != "" })
	sum := md5.Sum([]byte(str + token))
	return hex.EncodeToString(sum[:])
}

func (p *usdtProvider) createEpusdt(ctx context.Context, o *data.PaymentOrder, env CreateEnv) (*PayResult, error) {
	amount := strconv.FormatFloat(round2(o.AmountCNY), 'f', -1, 64)
	params := map[string]string{
		"order_id":     o.OrderNo,
		"amount":       amount,
		"notify_url":   env.NotifyURL,
		"redirect_url": env.ReturnURL,
	}
	sig := epusdtSign(params, p.token)
	payload := map[string]interface{}{
		"order_id": o.OrderNo, "amount": round2(o.AmountCNY),
		"notify_url": env.NotifyURL, "redirect_url": env.ReturnURL, "signature": sig,
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.epusdtURL+"/api/v1/order/create-transaction", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.deps.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("epusdt request failed: %w", err)
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		StatusCode int    `json:"status_code"`
		Message    string `json:"message"`
		Data       struct {
			TradeID      string  `json:"trade_id"`
			ActualAmount float64 `json:"actual_amount"`
			Token        string  `json:"token"`
			PaymentURL   string  `json:"payment_url"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rb, &out)
	if out.StatusCode != 200 || out.Data.PaymentURL == "" {
		return nil, fmt.Errorf("epusdt error (%d): %s", out.StatusCode, out.Message)
	}
	return &PayResult{
		PayURL: out.Data.PaymentURL, PayAddress: out.Data.Token, TradeNo: out.Data.TradeID,
		PayAmount: round2(o.AmountCNY), Currency: "CNY",
	}, nil
}

func (p *usdtProvider) VerifyNotify(r *http.Request) (*NotifyResult, error) {
	if p.mode != usdtModeEpusdt {
		return nil, errors.New("usdt: webhook only used in epusdt mode")
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var raw map[string]interface{}
	if err := dec.Decode(&raw); err != nil {
		return nil, errors.New("epusdt: bad json")
	}
	params := map[string]string{}
	for k, v := range raw {
		switch t := v.(type) {
		case string:
			params[k] = t
		case json.Number:
			params[k] = t.String()
		case nil:
		default:
			params[k] = fmt.Sprint(t)
		}
	}
	got := strings.ToLower(params["signature"])
	want := epusdtSign(params, p.token)
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return nil, ErrBadSignature
	}
	amt, _ := strconv.ParseFloat(params["amount"], 64)
	return &NotifyResult{
		OrderNo: params["order_id"], TradeNo: params["block_transaction_id"],
		Amount: amt, Currency: "CNY", Paid: params["status"] == "2", Raw: string(body),
	}, nil
}

func (p *usdtProvider) AckSuccess(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (p *usdtProvider) AckFailure(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte("fail"))
}

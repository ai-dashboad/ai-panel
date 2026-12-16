// Package eventbus is a tiny in-process publish/subscribe hub that decouples business code
// (payments, alerts, delivery) from the customer-notification pipeline (docs/SUPPORT.md).
//
// Publishers never know who listens and never block on delivery: Publish runs every
// subscriber in its own goroutine and recovers panics. With no subscriber it is a no-op.
package eventbus

import (
	"log"
	"sync"
	"time"
)

// Event names.
const (
	TopupSuccess      = "topup_success"      // balance top-up credited
	BalanceLow        = "balance_low"        // user balance fell under the alert threshold
	CallQuota         = "call_quota"         // gateway rejected for insufficient_quota
	CallUnsupported   = "call_unsupported"   // capability gate rejected the request
	CallContext       = "call_context"       // prompt exceeded context window
	CallUpstream      = "call_upstream"      // repeated short-window upstream 4xx/5xx
	DeliveryFulfilled = "delivery_fulfilled" // marketplace / Delivery order delivered
	DeliveryFailed    = "delivery_failed"    // marketplace / Delivery fulfill failed
	Test              = "test"               // admin "send a test notification"
)

// Event is one thing that happened. Vars carry display values only (never secrets).
type Event struct {
	Name   string
	UserID int64
	Vars   map[string]string
	// DedupKey + DedupWindow suppress repeats: while a "sent" log row with the same key exists
	// inside the window, the event is dropped. Empty key = no dedupe.
	DedupKey    string
	DedupWindow time.Duration
	At          time.Time
}

// Handler consumes events.
type Handler func(Event)

var (
	mu   sync.RWMutex
	subs []Handler
)

// Subscribe registers h for every future event.
func Subscribe(h Handler) {
	mu.Lock()
	defer mu.Unlock()
	subs = append(subs, h)
}

// Reset drops all subscribers (tests).
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	subs = nil
}

// Publish delivers e to all subscribers asynchronously.
func Publish(e Event) {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	mu.RLock()
	hs := append([]Handler(nil), subs...)
	mu.RUnlock()
	for _, h := range hs {
		go func(h Handler) {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("eventbus: handler panic on %s: %v", e.Name, r)
				}
			}()
			h(e)
		}(h)
	}
}

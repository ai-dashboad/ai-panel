// Package ratelimit limits request rate (RPM), token throughput (TPM) and
// in-flight concurrency per subject (API key, user, ...).
//
// The Limiter interface is deliberately small and atomic ("admit or deny the
// whole request against every subject") so that a Redis backend (one Lua
// script per Acquire) can be added later without touching callers. The only
// implementation today is Memory: single process, bounded memory.
package ratelimit

import (
	"context"
	"time"
)

// Limits are per-subject ceilings. A value <= 0 means "unlimited".
type Limits struct {
	RPM           int64 `json:"rpm"`           // requests per rolling minute
	TPM           int64 `json:"tpm"`           // tokens per rolling minute (estimated at admission, reconciled at settlement)
	MaxConcurrent int64 `json:"maxConcurrent"` // simultaneous in-flight requests
}

// IsZero reports whether every dimension is unlimited.
func (l Limits) IsZero() bool { return l.RPM <= 0 && l.TPM <= 0 && l.MaxConcurrent <= 0 }

// Subject is one thing being limited, e.g. ID "key:ab12" or "user:7".
type Subject struct {
	ID     string
	Limits Limits
}

// Reason names the dimension that denied a request.
type Reason string

const (
	ReasonRPM         Reason = "rpm"
	ReasonTPM         Reason = "tpm"
	ReasonConcurrency Reason = "concurrency"
)

// Info is a point-in-time view used for x-ratelimit-* headers. It describes the
// tightest subject per dimension. Limit == 0 means that dimension is unlimited.
type Info struct {
	LimitRequests     int64
	RemainingRequests int64
	ResetRequests     time.Duration
	LimitTokens       int64
	RemainingTokens   int64
	ResetTokens       time.Duration
	LimitConcurrent   int64
	InFlight          int64
}

// Denial is returned instead of a Lease when a limit would be exceeded.
// Nothing is reserved when a request is denied.
type Denial struct {
	Reason     Reason
	SubjectID  string
	Limit      int64
	Used       int64
	Needed     int64 // for TPM: tokens this request wanted
	RetryAfter time.Duration
	// Permanent is true when the request could never fit (e.g. wants more tokens than the whole TPM limit).
	Permanent bool
	Info      Info
}

// Lease is the admission ticket of one admitted request.
type Lease interface {
	// Release frees the concurrency slot. Idempotent; must be called on every exit path.
	Release()
	// Reconcile replaces the estimated token reservation with the actual usage.
	// Only the first call has an effect. Safe to call after Release.
	Reconcile(actualTokens int64)
	// Info is the snapshot taken at admission.
	Info() Info
}

// Usage is the live consumption of one subject.
type Usage struct {
	RPMUsed  int64
	TPMUsed  int64
	InFlight int64
}

// Stats are cumulative counters since process start.
type Stats struct {
	Admitted           int64 `json:"admitted"`
	DeniedRPM          int64 `json:"deniedRpm"`
	DeniedTPM          int64 `json:"deniedTpm"`
	DeniedConcurrency  int64 `json:"deniedConcurrency"`
	Evicted            int64 `json:"evicted"`
	TrackedSubjects    int64 `json:"trackedSubjects"`
	InFlight           int64 `json:"inFlight"`
	ReconcileTokensAdj int64 `json:"reconcileTokensAdjusted"` // net tokens added (+) or refunded (-) by Reconcile
}

// Limiter admits requests against one or more subjects atomically.
type Limiter interface {
	// Acquire reserves 1 request, `tokens` estimated tokens and 1 concurrency slot on every
	// subject, or reserves nothing and returns a Denial.
	Acquire(ctx context.Context, subjects []Subject, tokens int64) (Lease, *Denial)
	// Usage reports the live consumption of a subject (zero when unknown/evicted).
	Usage(subjectID string) Usage
	// Stats returns cumulative counters.
	Stats() Stats
}

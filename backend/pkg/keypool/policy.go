package keypool

import "time"

// Policy tunes cooldowns. The zero value uses the defaults below.
type Policy struct {
	RateLimitBase time.Duration // 429 without Retry-After (default 30s), doubled per consecutive failure
	RateLimitMax  time.Duration // cap for the computed backoff (default 10m)
	RetryAfterMax time.Duration // cap applied to a server supplied Retry-After (default 1h)
	ServerBase    time.Duration // 5xx (default 5s)
	TimeoutBase   time.Duration // timeouts (default 10s)
	NetworkBase   time.Duration // connection errors (default 5s)
	TransientMax  time.Duration // cap for 5xx/timeout/network escalation (default 5m)
	AuthBase      time.Duration // 401/403 (default 60s)
	AuthMax       time.Duration // cap (default 1h)
	// AuthInvalidAfter consecutive 401/403 mark a key "invalid" (default 3).
	AuthInvalidAfter int
	// BreakerThreshold consecutive provider-wide failures (5xx/timeout/network on any key)
	// open the provider circuit (default 5); BreakerBase/BreakerMax bound its cooldown (10s / 2m).
	BreakerThreshold int
	BreakerBase      time.Duration
	BreakerMax       time.Duration
}

func (p Policy) withDefaults() Policy {
	d := func(v *time.Duration, def time.Duration) {
		if *v <= 0 {
			*v = def
		}
	}
	d(&p.RateLimitBase, 30*time.Second)
	d(&p.RateLimitMax, 10*time.Minute)
	d(&p.RetryAfterMax, time.Hour)
	d(&p.ServerBase, 5*time.Second)
	d(&p.TimeoutBase, 10*time.Second)
	d(&p.NetworkBase, 5*time.Second)
	d(&p.TransientMax, 5*time.Minute)
	d(&p.AuthBase, 60*time.Second)
	d(&p.AuthMax, time.Hour)
	d(&p.BreakerBase, 10*time.Second)
	d(&p.BreakerMax, 2*time.Minute)
	if p.AuthInvalidAfter <= 0 {
		p.AuthInvalidAfter = 3
	}
	if p.BreakerThreshold <= 0 {
		p.BreakerThreshold = 5
	}
	return p
}

func backoff(base, max time.Duration, n int) time.Duration {
	if n < 1 {
		n = 1
	}
	d := base
	for i := 1; i < n && d < max; i++ {
		d *= 2
	}
	if d > max {
		d = max
	}
	return d
}

// Failure describes one failed upstream attempt.
type Failure struct {
	Class      ErrClass
	Status     int           // upstream HTTP status, 0 for transport errors
	RetryAfter time.Duration // parsed Retry-After, 0 if absent
}

// ClassifyStatus maps an HTTP status (or a transport failure) to an ErrClass.
func ClassifyStatus(status int, timeout bool) ErrClass {
	switch {
	case timeout || status == 408 || status == 504:
		return ClassTimeout
	case status == 429:
		return ClassRateLimited
	case status == 401 || status == 403:
		return ClassAuth
	case status >= 500:
		return ClassServer
	case status == 0:
		return ClassNetwork
	}
	return ClassOther
}

// cooldownFor returns the cooldown for a key failure; n is the consecutive failure count
// after this failure (auth uses its own consecutive counter).
func (p Policy) cooldownFor(f Failure, n, authN int) time.Duration {
	switch f.Class {
	case ClassRateLimited:
		if f.RetryAfter > 0 {
			d := f.RetryAfter
			if d < time.Second {
				d = time.Second
			}
			if d > p.RetryAfterMax {
				d = p.RetryAfterMax
			}
			return d
		}
		return backoff(p.RateLimitBase, p.RateLimitMax, n)
	case ClassAuth:
		return backoff(p.AuthBase, p.AuthMax, authN)
	case ClassTimeout:
		return backoff(p.TimeoutBase, p.TransientMax, n)
	case ClassNetwork:
		return backoff(p.NetworkBase, p.TransientMax, n)
	case ClassServer:
		return backoff(p.ServerBase, p.TransientMax, n)
	}
	return 0
}

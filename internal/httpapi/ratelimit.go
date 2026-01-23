package httpapi

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"shieldly/internal/observability"
	"shieldly/internal/tenant"
)

type RateLimiter struct {
	limit   rate.Limit
	burst   int
	mu      sync.Mutex
	items   map[string]*rate.Limiter
	metrics *observability.Metrics
	logger  *observability.Logger
}

func NewRateLimiter(limit rate.Limit, burst int, metrics *observability.Metrics, logger *observability.Logger) *RateLimiter {
	if limit <= 0 || burst <= 0 {
		return nil
	}
	return &RateLimiter{
		limit:   limit,
		burst:   burst,
		items:   map[string]*rate.Limiter{},
		metrics: metrics,
		logger:  logger,
	}
}

func (r *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if r == nil {
			next.ServeHTTP(w, req)
			return
		}
		key := "unknown"
		if tenantID, ok := tenant.IDFromContext(req.Context()); ok {
			key = tenantID.String()
		}
		limiter := r.limiterFor(key)
		route := routeLabel(req)
		if !limiter.Allow() {
			if r.metrics != nil {
				r.metrics.RecordRateLimit("blocked")
			}
			if r.logger != nil {
				r.logger.Info(req.Context(), "rate_limited", observability.Fields{
					"tenant_id": key,
					"route":     route,
				})
			}
			retryAfter := int(time.Second.Seconds())
			if r.limit > 0 {
				retryAfter = int((time.Second / time.Duration(r.limit)).Seconds())
				if retryAfter < 1 {
					retryAfter = 1
				}
			}
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Route", route)
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		if r.metrics != nil {
			r.metrics.RecordRateLimit("allowed")
		}
		remaining := int(limiter.Burst())
		if remaining < 0 {
			remaining = 0
		}
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		w.Header().Set("X-RateLimit-Route", route)
		next.ServeHTTP(w, req)
	})
}

func (r *RateLimiter) limiterFor(key string) *rate.Limiter {
	r.mu.Lock()
	defer r.mu.Unlock()
	limiter, ok := r.items[key]
	if ok {
		return limiter
	}
	limiter = rate.NewLimiter(r.limit, r.burst)
	r.items[key] = limiter
	return limiter
}

func (r *RateLimiter) Cleanup(interval time.Duration) {
	if r == nil || interval <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			r.mu.Lock()
			for key, limiter := range r.items {
				if limiter.AllowN(time.Now(), r.burst) {
					delete(r.items, key)
				}
			}
			r.mu.Unlock()
		}
	}()
}

func routeLabel(req *http.Request) string {
	if req.Pattern != "" {
		return req.Pattern
	}
	return req.URL.Path
}

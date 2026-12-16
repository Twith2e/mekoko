package middleware

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	appErr "mekoko/internal/errors"
	"mekoko/internal/response"

	"github.com/gin-gonic/gin"
)

// RateLimit allows each client IP `requests` requests per `per`, with
// bursts of up to `requests` (a token bucket). Use a separate RateLimit per
// group of routes; each one keeps its own counts.
//
// The counts are in memory, so they are per instance: with N instances a
// client gets up to N times the limit. That is fine for one or two
// instances; beyond that, move the counts to Redis.
//
// Keyed on c.ClientIP(), so it only works if the router is told how to find
// the real client IP behind the proxy (see CLIENT_IP_HEADER in config).
func RateLimit(requests int, per time.Duration) gin.HandlerFunc {
	l := &limiter{
		rate:     float64(requests) / per.Seconds(),
		burst:    float64(requests),
		visitors: make(map[string]*visitor),
		idleTTL:  per * 2,
	}

	return func(c *gin.Context) {
		retryAfter, ok := l.allow(c.ClientIP(), time.Now())
		if !ok {
			mapped := response.MapError(appErr.ErrTooManyRequests)
			c.Header("Retry-After", retryAfter)
			c.AbortWithStatusJSON(http.StatusTooManyRequests, response.APIResponse[any]{
				Status: "error",
				Error:  &mapped.Error,
			})
			return
		}
		c.Next()
	}
}

type visitor struct {
	tokens float64
	last   time.Time
}

type limiter struct {
	mu        sync.Mutex
	rate      float64 // tokens added per second
	burst     float64
	visitors  map[string]*visitor
	idleTTL   time.Duration
	lastSweep time.Time
}

func (l *limiter) allow(key string, now time.Time) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	// Drop clients that have been idle long enough to have a full bucket
	// again, so the map doesn't grow without bound.
	if now.Sub(l.lastSweep) > l.idleTTL {
		for k, v := range l.visitors {
			if now.Sub(v.last) > l.idleTTL {
				delete(l.visitors, k)
			}
		}
		l.lastSweep = now
	}

	v, ok := l.visitors[key]
	if !ok {
		v = &visitor{tokens: l.burst, last: now}
		l.visitors[key] = v
	}

	v.tokens = math.Min(l.burst, v.tokens+now.Sub(v.last).Seconds()*l.rate)
	v.last = now

	if v.tokens < 1 {
		wait := math.Ceil((1 - v.tokens) / l.rate)
		return formatSeconds(wait), false
	}

	v.tokens--
	return "", true
}

// formatSeconds renders a Retry-After value: whole seconds, at least 1.
func formatSeconds(s float64) string {
	return strconv.Itoa(max(1, int(s)))
}

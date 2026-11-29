package middleware

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Geazyz/geazy-backend/internal/httpx"
	"github.com/Geazyz/geazy-backend/internal/ratelimit"
	"github.com/gin-gonic/gin"
)

// RateLimit applies a fixed-window limit. When byUser is true the authenticated
// user ID is used instead of the client IP, which avoids punishing shared
// household/NAT addresses and prevents trivial per-IP evasion.
func RateLimit(limiter *ratelimit.Limiter, prefix string, limit int, window time.Duration, byUser bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := fmt.Sprintf("%s:ip:%s", prefix, c.ClientIP())
		if byUser {
			if userID, ok := GetUserID(c); ok {
				key = fmt.Sprintf("%s:user:%s", prefix, userID)
			}
		}
		allowed, retryAfter := limiter.Allow(c.Request.Context(), key, limit, window)
		if !allowed {
			seconds := int(retryAfter.Seconds())
			if seconds < 1 {
				seconds = int(window.Seconds())
			}
			c.Header("Retry-After", strconv.Itoa(seconds))
			httpx.WriteError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan, silakan coba lagi nanti")
			return
		}
		c.Next()
	}
}

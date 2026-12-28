package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/shared/apperror"
)

// RateLimit allows each client IP at most limit GET/HEAD requests per limiter
// window on requests that match returns true for. limit <= 0 disables it. Other
// methods pass untouched so Gin's 405 handling is unchanged. It is global
// middleware (like NoStore) so it also covers unmatched routes under a prefix.
func RateLimit(l *Limiter, limit int, match func(path string) bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limit <= 0 || (c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead) || !match(c.Request.URL.Path) {
			c.Next()
			return
		}
		if ok, wait := l.Allow("ip:"+c.ClientIP(), limit); !ok {
			c.Header("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
			c.Header("Cache-Control", "no-store")
			Fail(c, apperror.New(apperror.RateLimited, "", nil))
			return
		}
		c.Next()
	}
}

// PublicRateWindow is the fixed window of the public route limiter.
const PublicRateWindow = time.Minute

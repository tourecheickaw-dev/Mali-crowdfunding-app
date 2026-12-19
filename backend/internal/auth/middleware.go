package auth

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	ctxUserID = "auth.user_id"
	ctxPhone  = "auth.phone"

	ctxAuthTime = "auth.auth_time"
)

// Middleware requires a valid Cognito token in the "Authorization: Bearer ..." header.
// Without a valid token: 401 response and the request stops there.
func (v *Verifier) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok || strings.TrimSpace(token) == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		claims, err := v.Verify(c.Request.Context(), strings.TrimSpace(token))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired session"})
			return
		}
		c.Set(ctxUserID, claims.Sub)
		c.Set(ctxPhone, claims.Phone)
		c.Set(ctxAuthTime, claims.AuthTime)
		c.Next()
	}
}

// UserID returns the Cognito identifier (sub) of the signed-in user.
func UserID(c *gin.Context) (string, bool) {
	v, ok := c.Get(ctxUserID)
	s, isString := v.(string)
	return s, ok && isString && s != ""
}

// Phone returns the verified phone number of the signed-in user.
func Phone(c *gin.Context) string {
	v, _ := c.Get(ctxPhone)
	s, _ := v.(string)
	return s
}

// RequireRecentLogin protects sensitive actions (adding or changing a payout
// account...). It lets the request through only if the user entered their PIN less
// than maxAge ago. Otherwise: 403 with the "recent_login_required" code, and the
// site prompts for the PIN again and retries. Place AFTER Middleware().
//
// allowDev (in DEV_AUTH mode only) lets a request without a token through, i.e.
// local tests with the X-Dev-Organizer-ID header. A request WITH a token is always
// checked.
func (v *Verifier) RequireRecentLogin(maxAge time.Duration, allowDev bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, hasToken := UserID(c); !hasToken && allowDev {
			c.Next()
			return
		}
		raw, _ := c.Get(ctxAuthTime)
		secs, _ := raw.(int64)
		age := v.now().Sub(time.Unix(secs, 0))
		if secs <= 0 || age > maxAge || age < -clockLeeway {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "please confirm your PIN again",
				"code":  "recent_login_required",
			})
			return
		}
		c.Next()
	}
}

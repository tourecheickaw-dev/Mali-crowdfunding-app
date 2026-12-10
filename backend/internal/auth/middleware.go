package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	ctxUserID = "auth.user_id"
	ctxPhone  = "auth.phone"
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

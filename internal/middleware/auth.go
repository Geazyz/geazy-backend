package middleware

import (
	"net/http"
	"strings"

	"github.com/Geazyz/geazy-backend/internal/authutil"
	"github.com/Geazyz/geazy-backend/internal/httpx"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type AuthClaims struct {
	UserID uuid.UUID `json:"uid"`
	Role   string    `json:"role"`
	jwt.RegisteredClaims
}

const (
	ContextUserIDKey   = "auth_user_id"
	ContextUserRoleKey = "auth_user_role"
)

func AuthRequired(jwtSecret, issuer, audience string, rdb *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
			return
		}
		tokenStr := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		if tokenStr == "" {
			httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
			return
		}

		if rdb != nil {
			tokenHash := authutil.HashToken(tokenStr)
			val, err := rdb.Exists(c.Request.Context(), "blacklist:token:"+tokenHash).Result()
			if err == nil && val > 0 {
				httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi sudah berakhir, silakan masuk kembali")
				c.Abort()
				return
			}
		}

		claims := &AuthClaims{}
		options := []jwt.ParserOption{
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithExpirationRequired(),
		}
		if issuer != "" {
			options = append(options, jwt.WithIssuer(issuer))
		}
		if audience != "" {
			options = append(options, jwt.WithAudience(audience))
		}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
			return []byte(jwtSecret), nil
		}, options...)
		if err != nil || !token.Valid || claims.UserID == uuid.Nil {
			httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid atau sudah kedaluwarsa")
			return
		}

		c.Set(ContextUserIDKey, claims.UserID)
		c.Set(ContextUserRoleKey, claims.Role)
		c.Next()
	}
}

func GetUserID(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(ContextUserIDKey)
	if !ok {
		return uuid.Nil, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}

func GetUserRole(c *gin.Context) (string, bool) {
	v, ok := c.Get(ContextUserRoleKey)
	if !ok {
		return "", false
	}
	role, ok := v.(string)
	return role, ok
}

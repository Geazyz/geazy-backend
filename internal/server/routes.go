package server

import (
	"net/http"

	"github.com/Geazyz/geazy-backend/internal/httpx"
	"github.com/Geazyz/geazy-backend/internal/ratelimit"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type Handlers struct{}

type RoutesConfig struct {
	JWTSecret     string
	JWTIssuer     string
	JWTAudience   string
	EnableSwagger bool
	Redis         *redis.Client
}

func RegisterRoutes(r *gin.Engine, cfg RoutesConfig, limiter *ratelimit.Limiter, h Handlers) {
	r.GET("/health", func(c *gin.Context) {
		httpx.Success(c, http.StatusOK, gin.H{"status": "ok", "service": "geazy-backend"})
	})
}

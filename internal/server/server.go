package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/Geazyz/geazy-backend/internal/middleware"
	"github.com/gin-gonic/gin"
)

func NewEngine(appEnv string, corsOrigins, trustedProxies []string, hsts bool, log *slog.Logger) *gin.Engine {
	if appEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	engine := gin.New()
	if len(trustedProxies) == 0 {
		// Do not trust X-Forwarded-For from arbitrary clients; otherwise rate
		// limiting and audit logs can be spoofed.
		_ = engine.SetTrustedProxies(nil)
	} else {
		_ = engine.SetTrustedProxies(trustedProxies)
	}
	engine.Use(middleware.RequestID())
	engine.Use(middleware.Logger(log))
	engine.Use(middleware.Recovery(log))
	engine.Use(middleware.SecurityHeaders(hsts))
	engine.Use(middleware.CORS(corsOrigins))
	engine.Use(middleware.MaxBodySize(2 << 20))
	return engine
}

func NewHTTPServer(port string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

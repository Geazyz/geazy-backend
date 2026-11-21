package server

import (
	"net/http"
	"time"

	"github.com/Geazyz/geazy-backend/internal/httpx"
	"github.com/Geazyz/geazy-backend/internal/middleware"
	"github.com/Geazyz/geazy-backend/internal/modules/auth"
	"github.com/Geazyz/geazy-backend/internal/modules/children"
	"github.com/Geazyz/geazy-backend/internal/modules/growth"
	"github.com/Geazyz/geazy-backend/internal/modules/menu"
	"github.com/Geazyz/geazy-backend/internal/modules/nutrilog"
	"github.com/Geazyz/geazy-backend/internal/ratelimit"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

type Handlers struct {
	Auth     *auth.Handler
	Children *children.Handler
	Growth   *growth.Handler
	NutriLog *nutrilog.Handler
	Menu     *menu.Handler
}

type RoutesConfig struct {
	JWTSecret     string
	JWTIssuer     string
	JWTAudience   string
	EnableSwagger bool
	Redis         *redis.Client
}

func RegisterRoutes(r *gin.Engine, cfg RoutesConfig, limiter *ratelimit.Limiter, h Handlers) {
	r.GET("/", func(c *gin.Context) {
		httpx.Success(c, http.StatusOK, gin.H{
			"service":     "geazy-backend",
			"version":     "1.0.0",
			"description": "Geazy Backend REST API for pediatric nutrition and stunting prevention",
			"docs":        "/swagger/index.html",
			"health":      "/health",
		})
	})
	r.GET("/health", func(c *gin.Context) {
		httpx.Success(c, http.StatusOK, gin.H{"status": "ok", "service": "geazy-backend"})
	})
	if cfg.EnableSwagger {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	v1 := r.Group("/api/v1")

	authGroup := v1.Group("/auth")
	authGroup.Use(middleware.RateLimit(limiter, "auth", 60, time.Minute, false))
	{
		authGroup.POST("/register", h.Auth.Register)
		authGroup.POST("/login", h.Auth.Login)
		authGroup.POST("/verify-email", h.Auth.VerifyEmail)
		authGroup.POST("/resend-verification", h.Auth.ResendVerification)
		authGroup.POST("/refresh", h.Auth.Refresh)
		authGroup.POST("/logout", h.Auth.Logout)
		authGroup.POST("/forgot-password", h.Auth.ForgotPassword)
		authGroup.POST("/resend-otp", h.Auth.ResendOTP)
		authGroup.POST("/forgot-password/resend", h.Auth.ResendOTP)
		authGroup.POST("/verify-otp", h.Auth.VerifyOTP)
		authGroup.POST("/reset-password", h.Auth.ResetPassword)
		authGroup.GET("/google/start", h.Auth.GoogleStart)
		authGroup.GET("/google/callback", h.Auth.GoogleCallback)
	}

	protected := v1.Group("")
	protected.Use(middleware.AuthRequired(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, cfg.Redis))
	{
		protected.GET("/auth/me", h.Auth.Me)
		protected.POST("/auth/change-password", middleware.RateLimit(limiter, "change-password", 10, time.Hour, true), h.Auth.ChangePassword)

		// Children
		protected.POST("/children", middleware.RateLimit(limiter, "child-create", 30, time.Hour, true), h.Children.Create)
		protected.GET("/children", h.Children.List)
		protected.GET("/children/:childId", h.Children.Get)
		protected.PATCH("/children/:childId", h.Children.Update)
		protected.DELETE("/children/:childId", h.Children.Delete)

		// G-Growth
		protected.POST("/children/:childId/growth", middleware.RateLimit(limiter, "growth-create", 60, time.Hour, true), h.Growth.Create)
		protected.GET("/children/:childId/growth", h.Growth.List)
		protected.PATCH("/growth/:recordId", h.Growth.Update)
		protected.DELETE("/growth/:recordId", h.Growth.Delete)

		// G-NutriLog. Parsing is LLM-backed, so it gets a stricter per-user cap.
		protected.POST("/nutrilog/parse", middleware.RateLimit(limiter, "nutrilog-parse", 30, time.Hour, true), h.NutriLog.Parse)
		protected.GET("/foods/search", middleware.RateLimit(limiter, "food-search", 120, time.Minute, true), h.NutriLog.SearchFoods)
		protected.POST("/children/:childId/nutrilog", h.NutriLog.CreateLog)
		protected.GET("/children/:childId/nutrilog/summary", h.NutriLog.DailySummary)
		protected.GET("/children/:childId/nutrilog/history", h.NutriLog.History)
		protected.PATCH("/nutrilog/:logId", h.NutriLog.UpdateLog)
		protected.DELETE("/nutrilog/:logId", h.NutriLog.DeleteLog)

		// G-Menu
		protected.GET("/menu/ingredients", h.Menu.ListIngredients)
		protected.GET("/children/:childId/menu/pantry", h.Menu.GetPantry)
		protected.PUT("/children/:childId/menu/pantry", h.Menu.SavePantry)
		protected.POST("/children/:childId/menu/recommend", middleware.RateLimit(limiter, "menu-recommend", 60, time.Hour, true), h.Menu.Recommend)
		protected.GET("/menu/recipes/:recipeId", middleware.RateLimit(limiter, "recipe-detail", 60, time.Hour, true), h.Menu.GetRecipeDetail)
		protected.POST("/children/:childId/menu/recipes/:recipeId/log", h.Menu.LogRecipe)
	}
}

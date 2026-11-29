package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/Geazyz/geazy-backend/docs"
	"github.com/Geazyz/geazy-backend/internal/clients/google"
	"github.com/Geazyz/geazy-backend/internal/clients/groq"
	"github.com/Geazyz/geazy-backend/internal/config"
	"github.com/Geazyz/geazy-backend/internal/database"
	"github.com/Geazyz/geazy-backend/internal/datasets"
	"github.com/Geazyz/geazy-backend/internal/db/sqlc"
	"github.com/Geazyz/geazy-backend/internal/logger"
	"github.com/Geazyz/geazy-backend/internal/mailer"
	"github.com/Geazyz/geazy-backend/internal/modules/auth"
	"github.com/Geazyz/geazy-backend/internal/modules/children"
	"github.com/Geazyz/geazy-backend/internal/modules/growth"
	"github.com/Geazyz/geazy-backend/internal/modules/menu"
	"github.com/Geazyz/geazy-backend/internal/modules/nutrilog"
	"github.com/Geazyz/geazy-backend/internal/ratelimit"
	"github.com/Geazyz/geazy-backend/internal/server"
)

// @title                       Geazy Backend API
// @version                     1.0
// @description                 Asisten gizi harian & pencegahan stunting untuk anak usia 6–24 bulan (G-Growth, G-NutriLog, G-Menu).
// @BasePath                    /
// @securityDefinitions.apikey  BearerAuth
// @in                          header
// @name                        Authorization
func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}

	log := logger.New(cfg.AppEnv)
	ctx := context.Background()

	store, err := datasets.Load(cfg.DatasetsDir)
	if err != nil {
		log.Error("failed_to_load_datasets", "error", err)
		os.Exit(1)
	}
	log.Info("datasets_loaded",
		"tkpi_foods", len(store.TKPI),
		"recipes", len(store.Recipes),
		"household_ingredients", len(store.HouseholdIngredients),
		"growth_model_version", store.GrowthModel.Version,
	)

	pool, err := database.NewPostgresPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("failed_to_connect_postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	rdb, err := database.NewRedisClient(ctx, cfg.RedisURL)
	if err != nil {
		log.Warn("redis_unavailable_continuing_without_cache", "error", err)
		rdb = nil
	} else {
		defer rdb.Close()
	}

	queries := sqlc.New(pool)
	groqClient := groq.NewClient(cfg.GroqAPIKey, cfg.GroqBaseURL, cfg.GroqModel, cfg.GroqTimeout)
	limiter := ratelimit.New(rdb)

	var mailSender mailer.Sender
	if smtpSender := mailer.NewSMTP(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom, cfg.SMTPTLS); smtpSender != nil {
		mailSender = smtpSender
	} else if cfg.AppEnv != "production" {
		log.Warn("smtp_not_configured_using_dev_reset_link_fallback")
	}

	var googleClient *google.Client
	if cfg.GoogleClientID != "" {
		googleClient = google.NewClient(google.Config{
			ClientID:     cfg.GoogleClientID,
			ClientSecret: cfg.GoogleClientSecret,
			RedirectURL:  cfg.GoogleRedirectURL,
		})
	}

	authSvc := auth.NewService(queries, auth.Options{
		AppEnv:             cfg.AppEnv,
		FrontendURL:        cfg.FrontendURL,
		JWTSecret:          cfg.JWTSecret,
		JWTExpiry:          cfg.JWTExpiry,
		RefreshTokenExpiry: cfg.RefreshTokenExpiry,
		ResetTokenExpiry:   cfg.ResetTokenExpiry,
		JWTIssuer:          cfg.JWTIssuer,
		JWTAudience:        cfg.JWTAudience,
		Mailer:             mailSender,
		Limiter:            limiter,
		Logger:             log,
		Google:             googleClient,
		Pool:               pool,
		Redis:              rdb,
	})
	childrenSvc := children.NewService(queries)
	growthSvc := growth.NewService(queries, store, cfg.EarlyWarningAIURL, cfg.EarlyWarningTimeout)
	nutriSvc := nutrilog.NewService(queries, store, groqClient)
	menuSvc := menu.NewService(queries, store, groqClient, nutriSvc)

	engine := server.NewEngine(cfg.AppEnv, cfg.CORSOrigins, cfg.TrustedProxies, cfg.AppEnv == "production" || cfg.CookieSecure, log)
	server.RegisterRoutes(engine, server.RoutesConfig{
		JWTSecret:     cfg.JWTSecret,
		JWTIssuer:     cfg.JWTIssuer,
		JWTAudience:   cfg.JWTAudience,
		EnableSwagger: cfg.EnableSwagger,
		Redis:         rdb,
	}, limiter, server.Handlers{
		Auth: auth.NewHandler(authSvc, auth.HandlerOptions{
			Secure:        cfg.CookieSecure,
			Domain:        cfg.CookieDomain,
			SameSite:      cfg.CookieSameSite,
			RefreshExpiry: cfg.RefreshTokenExpiry,
			FrontendURL:   cfg.FrontendURL,
		}),
		Children: children.NewHandler(childrenSvc),
		Growth:   growth.NewHandler(growthSvc),
		NutriLog: nutrilog.NewHandler(nutriSvc),
		Menu:     menu.NewHandler(menuSvc),
	})

	srv := server.NewHTTPServer(cfg.AppPort, engine)
	go func() {
		log.Info("server_starting", "port", cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server_error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Info("server_stopped")
}

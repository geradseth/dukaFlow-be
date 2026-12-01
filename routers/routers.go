package routers

import (
	"context"
	"fmt"

	"github.com/geradseth/dukaFlow/core/config"
	"github.com/geradseth/dukaFlow/core/helpers"
	"github.com/geradseth/dukaFlow/core/middleware"
	"github.com/geradseth/dukaFlow/uaa/auth"
	uaaHandler "github.com/geradseth/dukaFlow/uaa/handler"
	"github.com/geradseth/dukaFlow/uaa/management"
	"github.com/geradseth/dukaFlow/uaa/repository"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

const jwtIssuer = "dukaflow-api"

// SetupRouter encapsulates all wiring and route definitions
func SetupRouter(db *gorm.DB) (*mux.Router, error) {
	router := mux.NewRouter()

	cfg := config.LoadAppConfig("")
	if len(cfg.JWTSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be set to at least 32 characters")
	}
	if err := management.SeedInitialData(context.Background(), db, cfg.AdminSeedPassword); err != nil {
		return nil, fmt.Errorf("seed initial management data: %w", err)
	}
	signJWT := helpers.NewHS256Signer(cfg.JWTSecret, jwtIssuer)

	// Global Middlewares
	router.Use(middleware.CORS(cfg.CORSAllowedOrigins...))
	router.Use(middleware.LoggingMiddleware)
	registerCORSPreflightRoute(router)

	// --- DEPENDENCY INJECTION WIRING (Done ONCE here) ---
	userRepo := repository.NewGormUserRepository(db)
	sessionRepo := repository.NewGormAuthSessionRepository(db)
	authService := auth.NewAuthService(userRepo, sessionRepo, signJWT)
	authHandler := uaaHandler.NewAuthHandler(authService)
	managementHandler := uaaHandler.NewManagementHandler(management.NewService(db))
	GeneratePublicApiRoute(router, authHandler)
	GenerateApiRoute(router, cfg.JWTSecret, jwtIssuer, managementHandler, authHandler)

	return router, nil
}

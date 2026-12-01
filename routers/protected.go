package routers

import (
	"net/http"

	"github.com/geradseth/dukaFlow/core/middleware"
	uaaHandler "github.com/geradseth/dukaFlow/uaa/handler"

	"github.com/gorilla/mux"
)

func GenerateApiRoute(router *mux.Router, jwtSecret, jwtIssuer string, managementHandler *uaaHandler.ManagementHandler, authHandler *uaaHandler.AuthHandler) {
	api := router.PathPrefix("/api/v1").Subrouter()
	protected := api.PathPrefix("").Subrouter()
	protected.Use(middleware.AuthMiddleware(jwtSecret, jwtIssuer))
	protected.Use(middleware.RequirePasswordChange)
	managementHandler.RegisterRoutes(protected)
	protected.HandleFunc("/auth/password", authHandler.ChangePassword).Methods(http.MethodPost)
}

func registerCORSPreflightRoute(router *mux.Router) {
	router.PathPrefix("/").Methods(http.MethodOptions).HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
}

package routers

import (
	"github.com/geradseth/dukaFlow/core/middleware"
	"github.com/geradseth/dukaFlow/core/response"
	uaaHandler "github.com/geradseth/dukaFlow/uaa/handler"
	"net/http"

	"github.com/gorilla/mux"
)

func GenerateApiRoute(router *mux.Router, jwtSecret, jwtIssuer string, managementHandler *uaaHandler.ManagementHandler, authHandler *uaaHandler.AuthHandler) {
	api := router.PathPrefix("/api/v1").Subrouter()
	protected := api.PathPrefix("").Subrouter()
	protected.Use(middleware.AuthMiddleware(jwtSecret, jwtIssuer))
	protected.Use(middleware.RequirePasswordChange)
	managementHandler.RegisterRoutes(protected)
	protected.HandleFunc("/auth/password", authHandler.ChangePassword).Methods(http.MethodPost)

	protected.Handle("/shops/{shopId}/products", managementHandler.RequireShopPermission("products.create", "shopId", func(w http.ResponseWriter, r *http.Request) {
		response.JSON(w, http.StatusNotImplemented, false, "Product creation is not implemented", nil)
	})).Methods(http.MethodPost)
}

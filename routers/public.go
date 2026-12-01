package routers

import (
	"log"
	"net/http"

	"github.com/geradseth/dukaFlow/core/response"
	uaaHandler "github.com/geradseth/dukaFlow/uaa/handler"
	"github.com/gorilla/mux"
)

// GeneratePublicApiRoute now only accepts the router and the specific handler it needs
func GeneratePublicApiRoute(router *mux.Router, authHandler *uaaHandler.AuthHandler) { //authHdl *uaaHandler.AuthHandler
	pubApi := router.PathPrefix("/api/v1").Subrouter()

	pubApi.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("METHOD: %s\n", r.Method)
		response.JSON(w, 200, true, "You are at public root dir what you need", nil)
	}).Methods(http.MethodGet)

	pubApi.HandleFunc("/auth/register", authHandler.Register).Methods(http.MethodPost, http.MethodOptions)
	pubApi.HandleFunc("/auth/login", authHandler.Login).Methods(http.MethodPost, http.MethodOptions)
	pubApi.HandleFunc("/auth/refresh", authHandler.Refresh).Methods(http.MethodPost, http.MethodOptions)
	pubApi.HandleFunc("/auth/logout", authHandler.Logout).Methods(http.MethodPost, http.MethodOptions)
}

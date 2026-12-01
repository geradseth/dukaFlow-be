package routers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/geradseth/dukaFlow/core/middleware"
	uaaHandler "github.com/geradseth/dukaFlow/uaa/handler"
	"github.com/gorilla/mux"
)

func TestCORSPreflightRouteHandlesProtectedAPIPath(t *testing.T) {
	router := mux.NewRouter()
	router.Use(middleware.CORS("http://localhost:4300"))
	registerCORSPreflightRoute(router)
	router.HandleFunc("/api/v1/products", func(http.ResponseWriter, *http.Request) {
		t.Fatal("preflight must not invoke the products endpoint")
	}).Methods(http.MethodGet)

	request := httptest.NewRequest(http.MethodOptions, "/api/v1/products", nil)
	request.Header.Set("Origin", "http://localhost:4300")
	request.Header.Set("Access-Control-Request-Method", http.MethodGet)
	request.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want %d", response.Code, http.StatusNoContent)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:4300" {
		t.Fatalf("allow-origin = %q", got)
	}
}

func TestRefreshEndpointIsRegistered(t *testing.T) {
	router := mux.NewRouter()
	GeneratePublicApiRoute(router, uaaHandler.NewAuthHandler(nil))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refreshToken":""}`))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("refresh endpoint status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

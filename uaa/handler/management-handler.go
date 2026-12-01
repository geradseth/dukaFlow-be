package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/geradseth/dukaFlow/core/middleware"
	"github.com/geradseth/dukaFlow/uaa/management"
	"github.com/geradseth/dukaFlow/uaa/user"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type ManagementHandler struct {
	service *management.Service
}

func NewManagementHandler(service *management.Service) *ManagementHandler {
	return &ManagementHandler{service: service}
}

func (h *ManagementHandler) RegisterRoutes(router *mux.Router) {
	router.HandleFunc("/me/shops", h.myShops).Methods(http.MethodGet)
	router.HandleFunc("/me/stores", h.myStores).Methods(http.MethodGet)
	router.Handle("/users", h.requirePermission("users.read", h.listUsers)).Methods(http.MethodGet)
	router.Handle("/users", h.requirePermission("users.create", h.createUser)).Methods(http.MethodPost)
	router.Handle("/users/{userId}", h.requirePermission("users.deactivate", h.deactivateUser)).Methods(http.MethodDelete)
	router.Handle("/users/{userId}", h.requirePermission("users.update", h.updateUser)).Methods(http.MethodPatch)
	router.Handle("/users/{userId}/active", h.requirePermission("users.update", h.setUserActive)).Methods(http.MethodPatch)

	router.Handle("/shops", h.requirePermission("shops.read", h.listShops)).Methods(http.MethodGet)
	router.Handle("/shops", h.requirePermission("shops.create", h.createShop)).Methods(http.MethodPost)
	router.Handle("/shops/{shopId}", h.requirePermission("shops.update", h.updateShop)).Methods(http.MethodPatch)
	router.Handle("/shops/{shopId}/status", h.requirePermission("shops.update", h.setShopStatus)).Methods(http.MethodPatch)
	router.Handle("/shops/{shopId}/users", h.requirePermission("users.read", h.listShopAssignments)).Methods(http.MethodGet)
	router.Handle("/shops/{shopId}/users/{userId}/role", h.requirePermission("shops.assign_role", h.assignShopRole)).Methods(http.MethodPut)
	router.Handle("/shops/{shopId}/users/{userId}/role", h.requirePermission("shops.assign_role", h.removeShopRole)).Methods(http.MethodDelete)
	router.Handle("/shops/{shopId}/roles/{role}/permissions", h.requirePermission("shops.manage_permissions", h.getShopPermissions)).Methods(http.MethodGet)
	router.Handle("/shops/{shopId}/roles/{role}/permissions", h.requirePermission("shops.manage_permissions", h.setShopPermissions)).Methods(http.MethodPut)

	router.Handle("/stores", h.requirePermission("stores.read", h.listStores)).Methods(http.MethodGet)
	router.Handle("/stores", h.requirePermission("stores.create", h.createStore)).Methods(http.MethodPost)
	router.Handle("/stores/{storeId}/active", h.requirePermission("stores.update", h.setStoreActive)).Methods(http.MethodPatch)
	router.Handle("/stores/{storeId}/users", h.requirePermission("users.read", h.listStoreAssignments)).Methods(http.MethodGet)
	router.Handle("/stores/{storeId}/users/{userId}/role", h.requirePermission("stores.assign_role", h.assignStoreRole)).Methods(http.MethodPut)
	router.Handle("/stores/{storeId}/users/{userId}/role", h.requirePermission("stores.assign_role", h.removeStoreRole)).Methods(http.MethodDelete)
	router.Handle("/stores/{storeId}/roles/{role}/permissions", h.requirePermission("stores.manage_permissions", h.getStorePermissions)).Methods(http.MethodGet)
	router.Handle("/stores/{storeId}/roles/{role}/permissions", h.requirePermission("stores.manage_permissions", h.setStorePermissions)).Methods(http.MethodPut)
	h.registerCommerceRoutes(router)
}

func (h *ManagementHandler) requirePermission(permission string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := h.actorID(w, r)
		if !ok {
			return
		}
		allowed, err := h.service.CanManage(r.Context(), actorID, permission)
		if err != nil {
			writeManagementError(w, err)
			return
		}
		if !allowed {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "permission denied"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *ManagementHandler) RequireShopPermission(permission, pathID string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := h.actorID(w, r)
		if !ok {
			return
		}
		shopID, ok := parseID(w, mux.Vars(r)[pathID], pathID)
		if !ok {
			return
		}
		allowed, err := h.service.CanShop(r.Context(), actorID, shopID, permission)
		if err != nil {
			writeManagementError(w, err)
			return
		}
		if !allowed {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "permission denied"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *ManagementHandler) RequireStorePermission(permission, pathID string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := h.actorID(w, r)
		if !ok {
			return
		}
		storeID, ok := parseID(w, mux.Vars(r)[pathID], pathID)
		if !ok {
			return
		}
		allowed, err := h.service.CanStore(r.Context(), actorID, storeID, permission)
		if err != nil {
			writeManagementError(w, err)
			return
		}
		if !allowed {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "permission denied"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *ManagementHandler) actorID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, ok := middleware.GetUserID(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return uuid.Nil, false
	}
	return id, true
}

func parseID(w http.ResponseWriter, value, field string) (uuid.UUID, bool) {
	id, err := uuid.Parse(value)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid " + field})
		return uuid.Nil, false
	}
	return id, true
}

func writeManagementError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, management.ErrForbidden):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
	case errors.Is(err, management.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, management.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, management.ErrConflict), errors.Is(err, user.ErrEmailAlreadyExists):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "management operation failed"})
	}
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func (h *ManagementHandler) listUsers(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	users, err := h.service.ListUsers(r.Context(), actorID)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (h *ManagementHandler) myShops(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	access, err := h.service.MyShopAccess(r.Context(), actorID)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, access)
}

func (h *ManagementHandler) myStores(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	access, err := h.service.MyStoreAccess(r.Context(), actorID)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, access)
}

func (h *ManagementHandler) createUser(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	var input management.CreateUserInput
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	created, err := h.service.CreateUser(r.Context(), actorID, input)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *ManagementHandler) deactivateUser(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	targetID, ok := parseID(w, mux.Vars(r)["userId"], "userId")
	if !ok {
		return
	}
	if err := h.service.DeactivateUser(r.Context(), actorID, targetID); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) setUserActive(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	targetID, ok := parseID(w, mux.Vars(r)["userId"], "userId")
	if !ok {
		return
	}
	var input struct {
		Active *bool `json:"active"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if input.Active == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "active is required"})
		return
	}
	if err := h.service.SetUserActive(r.Context(), actorID, targetID, *input.Active); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) updateUser(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	targetID, ok := parseID(w, mux.Vars(r)["userId"], "userId")
	if !ok {
		return
	}
	var input management.UpdateUserInput
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := h.service.UpdateUser(r.Context(), actorID, targetID, input); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) listShops(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	shops, err := h.service.ListShops(r.Context(), actorID)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, shops)
}

func (h *ManagementHandler) createShop(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	var input management.CreateShopInput
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	shop, err := h.service.CreateShop(r.Context(), actorID, input)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, shop)
}

func (h *ManagementHandler) updateShop(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	shopID, ok := parseID(w, mux.Vars(r)["shopId"], "shopId")
	if !ok {
		return
	}
	var input management.UpdateShopInput
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := h.service.UpdateShop(r.Context(), actorID, shopID, input); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) setShopStatus(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	shopID, ok := parseID(w, mux.Vars(r)["shopId"], "shopId")
	if !ok {
		return
	}
	var input struct {
		Status management.LocationStatus `json:"status"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := h.service.SetShopStatus(r.Context(), actorID, shopID, input.Status); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) listShopAssignments(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	shopID, ok := parseID(w, mux.Vars(r)["shopId"], "shopId")
	if !ok {
		return
	}
	assignments, err := h.service.ShopAssignments(r.Context(), actorID, shopID)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, assignments)
}

func (h *ManagementHandler) listStores(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	stores, err := h.service.ListStores(r.Context(), actorID)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stores)
}

func (h *ManagementHandler) createStore(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	var input management.CreateStoreInput
	if err := decodeBody(r, &input); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	store, err := h.service.CreateStore(r.Context(), actorID, input)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, store)
}

func (h *ManagementHandler) setStoreActive(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	storeID, ok := parseID(w, mux.Vars(r)["storeId"], "storeId")
	if !ok {
		return
	}
	var input struct {
		Active *bool `json:"active"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if input.Active == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "active is required"})
		return
	}
	if err := h.service.SetStoreActive(r.Context(), actorID, storeID, *input.Active); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) listStoreAssignments(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	storeID, ok := parseID(w, mux.Vars(r)["storeId"], "storeId")
	if !ok {
		return
	}
	assignments, err := h.service.StoreAssignments(r.Context(), actorID, storeID)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, assignments)
}

func (h *ManagementHandler) assignShopRole(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	shopID, ok := parseID(w, mux.Vars(r)["shopId"], "shopId")
	if !ok {
		return
	}
	targetID, ok := parseID(w, mux.Vars(r)["userId"], "userId")
	if !ok {
		return
	}
	var input struct {
		Role user.UserRole `json:"role"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	input.Role = user.UserRole(strings.ToUpper(strings.TrimSpace(string(input.Role))))
	if err := h.service.AssignShopRole(r.Context(), actorID, shopID, targetID, input.Role); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) removeShopRole(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	shopID, ok := parseID(w, mux.Vars(r)["shopId"], "shopId")
	if !ok {
		return
	}
	targetID, ok := parseID(w, mux.Vars(r)["userId"], "userId")
	if !ok {
		return
	}
	if err := h.service.RemoveShopRole(r.Context(), actorID, shopID, targetID); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) assignStoreRole(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	storeID, ok := parseID(w, mux.Vars(r)["storeId"], "storeId")
	if !ok {
		return
	}
	targetID, ok := parseID(w, mux.Vars(r)["userId"], "userId")
	if !ok {
		return
	}
	var input struct {
		Role user.UserRole `json:"role"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	input.Role = user.UserRole(strings.ToUpper(strings.TrimSpace(string(input.Role))))
	if err := h.service.AssignStoreRole(r.Context(), actorID, storeID, targetID, input.Role); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) removeStoreRole(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	storeID, ok := parseID(w, mux.Vars(r)["storeId"], "storeId")
	if !ok {
		return
	}
	targetID, ok := parseID(w, mux.Vars(r)["userId"], "userId")
	if !ok {
		return
	}
	if err := h.service.RemoveStoreRole(r.Context(), actorID, storeID, targetID); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseRole(w http.ResponseWriter, value string) (user.UserRole, bool) {
	role := user.UserRole(strings.ToUpper(strings.TrimSpace(value)))
	if !management.IsAssignableRole(role) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid role"})
		return "", false
	}
	return role, true
}

func (h *ManagementHandler) getShopPermissions(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	shopID, ok := parseID(w, mux.Vars(r)["shopId"], "shopId")
	if !ok {
		return
	}
	role, ok := parseRole(w, mux.Vars(r)["role"])
	if !ok {
		return
	}
	permissions, err := h.service.ShopPermissions(r.Context(), actorID, shopID, role)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, permissions)
}

func (h *ManagementHandler) setShopPermissions(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	shopID, ok := parseID(w, mux.Vars(r)["shopId"], "shopId")
	if !ok {
		return
	}
	role, ok := parseRole(w, mux.Vars(r)["role"])
	if !ok {
		return
	}
	var input struct {
		Permissions []management.PermissionInput `json:"permissions"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := h.service.SetShopPermissions(r.Context(), actorID, shopID, role, input.Permissions); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) getStorePermissions(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	storeID, ok := parseID(w, mux.Vars(r)["storeId"], "storeId")
	if !ok {
		return
	}
	role, ok := parseRole(w, mux.Vars(r)["role"])
	if !ok {
		return
	}
	permissions, err := h.service.StorePermissions(r.Context(), actorID, storeID, role)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, permissions)
}

func (h *ManagementHandler) setStorePermissions(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	storeID, ok := parseID(w, mux.Vars(r)["storeId"], "storeId")
	if !ok {
		return
	}
	role, ok := parseRole(w, mux.Vars(r)["role"])
	if !ok {
		return
	}
	var input struct {
		Permissions []management.PermissionInput `json:"permissions"`
	}
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := h.service.SetStorePermissions(r.Context(), actorID, storeID, role, input.Permissions); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

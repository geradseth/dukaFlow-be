package handler

import (
	"net/http"
	"strings"

	"github.com/geradseth/dukaFlow/uaa/management"
	"github.com/geradseth/dukaFlow/uaa/user"
	"github.com/gorilla/mux"
)

func (h *ManagementHandler) registerCommerceRoutes(router *mux.Router) {
	router.Handle("/products", h.requirePermission("products.create", h.createProduct)).Methods(http.MethodPost)
	router.Handle("/products", h.requirePermission("products.read", h.listProducts)).Methods(http.MethodGet)
	router.Handle("/products/{productId}", h.requirePermission("products.update", h.updateProduct)).Methods(http.MethodPatch)
	router.Handle("/products/{productId}", h.requirePermission("products.deactivate", h.deactivateProduct)).Methods(http.MethodDelete)

	router.Handle("/shops/{shopId}/products", h.RequireShopPermission("products.read", "shopId", h.listShopProducts)).Methods(http.MethodGet)
	router.Handle("/stores/{storeId}/products", h.RequireStorePermission("products.read", "storeId", h.listStoreProducts)).Methods(http.MethodGet)
	router.Handle("/shops/{shopId}/products/{productId}/price", h.RequireShopPermission("products.price.update", "shopId", h.changeShopProductPrice)).Methods(http.MethodPut)
	router.Handle("/stores/{storeId}/products/{productId}/price", h.RequireStorePermission("products.price.update", "storeId", h.changeStoreProductPrice)).Methods(http.MethodPut)
	router.Handle("/shops/{shopId}/products/{productId}/price-history", h.requirePermission("products.read", h.shopPriceHistory)).Methods(http.MethodGet)
	router.Handle("/stores/{storeId}/products/{productId}/price-history", h.requirePermission("products.read", h.storePriceHistory)).Methods(http.MethodGet)

	router.Handle("/shops/{shopId}/products/{productId}/price-access/{userId}", h.requirePermission("products.update", h.grantShopPriceAccess)).Methods(http.MethodPut)
	router.Handle("/shops/{shopId}/products/{productId}/price-access/{userId}", h.requirePermission("products.update", h.revokeShopPriceAccess)).Methods(http.MethodDelete)
	router.Handle("/shops/{shopId}/products/{productId}/price-access", h.requirePermission("products.update", h.listShopPriceAccess)).Methods(http.MethodGet)
	router.Handle("/stores/{storeId}/products/{productId}/price-access/{userId}", h.requirePermission("products.update", h.grantStorePriceAccess)).Methods(http.MethodPut)
	router.Handle("/stores/{storeId}/products/{productId}/price-access/{userId}", h.requirePermission("products.update", h.revokeStorePriceAccess)).Methods(http.MethodDelete)
	router.Handle("/stores/{storeId}/products/{productId}/price-access", h.requirePermission("products.update", h.listStorePriceAccess)).Methods(http.MethodGet)

	router.Handle("/price-requests", h.requirePermission("products.price.approve", h.listPriceRequests)).Methods(http.MethodGet)
	router.Handle("/price-requests/{requestId}", h.requirePermission("products.price.approve", h.reviewPriceRequest)).Methods(http.MethodPatch)

	router.Handle("/shops/{shopId}/sales", h.RequireShopPermission("sales.create", "shopId", h.createShopSale)).Methods(http.MethodPost)
	router.Handle("/stores/{storeId}/sales", h.RequireStorePermission("sales.create", "storeId", h.createStoreSale)).Methods(http.MethodPost)

	router.Handle("/me/performance", http.HandlerFunc(h.myPerformance)).Methods(http.MethodGet)
	router.Handle("/users/{userId}/performance", h.requirePermission("keepers.performance.read", h.keeperPerformance)).Methods(http.MethodGet)
	router.Handle("/reports/performance", h.requirePermission("reports.read", h.ownerPerformance)).Methods(http.MethodGet)
	router.Handle("/shops/{shopId}/reports/products", h.RequireShopPermission("sales.read", "shopId", h.shopProductPerformance)).Methods(http.MethodGet)
	router.Handle("/stores/{storeId}/reports/products", h.RequireStorePermission("sales.read", "storeId", h.storeProductPerformance)).Methods(http.MethodGet)
	router.Handle("/users/{userId}/transfer", h.requirePermission("keepers.transfer", h.transferAssignment)).Methods(http.MethodPost)
}

func (h *ManagementHandler) createProduct(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	var input management.CreateProductInput
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	product, err := h.service.CreateProduct(r.Context(), actorID, input)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, product)
}

func (h *ManagementHandler) listProducts(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	products, err := h.service.ListProducts(r.Context(), actorID)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (h *ManagementHandler) updateProduct(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	productID, ok := parseID(w, mux.Vars(r)["productId"], "productId")
	if !ok {
		return
	}
	var input management.UpdateProductInput
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if err := h.service.UpdateProduct(r.Context(), actorID, productID, input); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) deactivateProduct(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	productID, ok := parseID(w, mux.Vars(r)["productId"], "productId")
	if !ok {
		return
	}
	if err := h.service.DeactivateProduct(r.Context(), actorID, productID); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) listShopProducts(w http.ResponseWriter, r *http.Request) {
	h.listLocationProducts(w, r, management.ShopLocation, "shopId")
}

func (h *ManagementHandler) listStoreProducts(w http.ResponseWriter, r *http.Request) {
	h.listLocationProducts(w, r, management.StoreLocation, "storeId")
}

func (h *ManagementHandler) listLocationProducts(w http.ResponseWriter, r *http.Request, locationType management.LocationType, pathName string) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	locationID, ok := parseID(w, mux.Vars(r)[pathName], pathName)
	if !ok {
		return
	}
	products, err := h.service.ListLocationProducts(r.Context(), actorID, locationID, locationType)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (h *ManagementHandler) changeShopProductPrice(w http.ResponseWriter, r *http.Request) {
	h.changeLocationProductPrice(w, r, management.ShopLocation, "shopId")
}

func (h *ManagementHandler) changeStoreProductPrice(w http.ResponseWriter, r *http.Request) {
	h.changeLocationProductPrice(w, r, management.StoreLocation, "storeId")
}

func (h *ManagementHandler) changeLocationProductPrice(w http.ResponseWriter, r *http.Request, locationType management.LocationType, pathName string) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	locationID, ok := parseID(w, mux.Vars(r)[pathName], pathName)
	if !ok {
		return
	}
	productID, ok := parseID(w, mux.Vars(r)["productId"], "productId")
	if !ok {
		return
	}
	var input struct {
		Price *management.Money `json:"price"`
	}
	if err := decodeBody(r, &input); err != nil || input.Price == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "price is required"})
		return
	}
	request, err := h.service.ChangeProductPrice(r.Context(), actorID, productID, locationID, locationType, *input.Price)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	if request == nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": "updated", "price": *input.Price})
		return
	}
	writeJSON(w, http.StatusAccepted, request)
}

func (h *ManagementHandler) shopPriceHistory(w http.ResponseWriter, r *http.Request) {
	h.locationPriceHistory(w, r, management.ShopLocation, "shopId")
}

func (h *ManagementHandler) storePriceHistory(w http.ResponseWriter, r *http.Request) {
	h.locationPriceHistory(w, r, management.StoreLocation, "storeId")
}

func (h *ManagementHandler) locationPriceHistory(w http.ResponseWriter, r *http.Request, locationType management.LocationType, pathName string) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	locationID, ok := parseID(w, mux.Vars(r)[pathName], pathName)
	if !ok {
		return
	}
	productID, ok := parseID(w, mux.Vars(r)["productId"], "productId")
	if !ok {
		return
	}
	history, err := h.service.ProductPriceHistory(r.Context(), actorID, productID, locationID, locationType)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, history)
}

func (h *ManagementHandler) grantShopPriceAccess(w http.ResponseWriter, r *http.Request) {
	h.changePriceAccess(w, r, management.ShopLocation, "shopId", true)
}

func (h *ManagementHandler) revokeShopPriceAccess(w http.ResponseWriter, r *http.Request) {
	h.changePriceAccess(w, r, management.ShopLocation, "shopId", false)
}

func (h *ManagementHandler) grantStorePriceAccess(w http.ResponseWriter, r *http.Request) {
	h.changePriceAccess(w, r, management.StoreLocation, "storeId", true)
}

func (h *ManagementHandler) revokeStorePriceAccess(w http.ResponseWriter, r *http.Request) {
	h.changePriceAccess(w, r, management.StoreLocation, "storeId", false)
}

func (h *ManagementHandler) listShopPriceAccess(w http.ResponseWriter, r *http.Request) {
	h.listPriceAccess(w, r, management.ShopLocation, "shopId")
}

func (h *ManagementHandler) listStorePriceAccess(w http.ResponseWriter, r *http.Request) {
	h.listPriceAccess(w, r, management.StoreLocation, "storeId")
}

func (h *ManagementHandler) listPriceAccess(w http.ResponseWriter, r *http.Request, locationType management.LocationType, pathName string) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	locationID, ok := parseID(w, mux.Vars(r)[pathName], pathName)
	if !ok {
		return
	}
	productID, ok := parseID(w, mux.Vars(r)["productId"], "productId")
	if !ok {
		return
	}
	permissions, err := h.service.ProductPricePermissions(r.Context(), actorID, productID, locationID, locationType)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, permissions)
}

func (h *ManagementHandler) changePriceAccess(w http.ResponseWriter, r *http.Request, locationType management.LocationType, pathName string, grant bool) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	locationID, ok := parseID(w, mux.Vars(r)[pathName], pathName)
	if !ok {
		return
	}
	productID, ok := parseID(w, mux.Vars(r)["productId"], "productId")
	if !ok {
		return
	}
	targetID, ok := parseID(w, mux.Vars(r)["userId"], "userId")
	if !ok {
		return
	}
	var err error
	if grant {
		err = h.service.GrantProductPricePermission(r.Context(), actorID, productID, locationID, targetID, locationType)
	} else {
		err = h.service.RevokeProductPricePermission(r.Context(), actorID, productID, locationID, targetID, locationType)
	}
	if err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) listPriceRequests(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	requests, err := h.service.ListPriceChangeRequests(r.Context(), actorID, r.URL.Query().Get("status"))
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, requests)
}

func (h *ManagementHandler) reviewPriceRequest(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	requestID, ok := parseID(w, mux.Vars(r)["requestId"], "requestId")
	if !ok {
		return
	}
	var input struct {
		Approved *bool  `json:"approved"`
		Note     string `json:"note"`
	}
	if err := decodeBody(r, &input); err != nil || input.Approved == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "approved is required"})
		return
	}
	if err := h.service.ReviewPriceChangeRequest(r.Context(), actorID, requestID, *input.Approved, input.Note); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ManagementHandler) createShopSale(w http.ResponseWriter, r *http.Request) {
	h.createLocationSale(w, r, management.ShopLocation, "shopId")
}

func (h *ManagementHandler) createStoreSale(w http.ResponseWriter, r *http.Request) {
	h.createLocationSale(w, r, management.StoreLocation, "storeId")
}

func (h *ManagementHandler) createLocationSale(w http.ResponseWriter, r *http.Request, locationType management.LocationType, pathName string) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	locationID, ok := parseID(w, mux.Vars(r)[pathName], pathName)
	if !ok {
		return
	}
	var input management.CreateSaleInput
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	sale, err := h.service.CreateSale(r.Context(), actorID, locationID, locationType, input)
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sale)
}

func (h *ManagementHandler) myPerformance(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	report, err := h.service.KeeperPerformance(r.Context(), actorID, r.URL.Query().Get("period"))
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *ManagementHandler) keeperPerformance(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	keeperID, ok := parseID(w, mux.Vars(r)["userId"], "userId")
	if !ok {
		return
	}
	report, err := h.service.KeeperPerformanceForOwner(r.Context(), actorID, keeperID, r.URL.Query().Get("period"))
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *ManagementHandler) ownerPerformance(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}

	report, err := h.service.OwnerPerformance(r.Context(), actorID, r.URL.Query().Get("period"))
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *ManagementHandler) shopProductPerformance(w http.ResponseWriter, r *http.Request) {
	h.locationProductPerformance(w, r, management.ShopLocation, "shopId")
}

func (h *ManagementHandler) storeProductPerformance(w http.ResponseWriter, r *http.Request) {
	h.locationProductPerformance(w, r, management.StoreLocation, "storeId")
}

func (h *ManagementHandler) locationProductPerformance(w http.ResponseWriter, r *http.Request, locationType management.LocationType, pathName string) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	locationID, ok := parseID(w, mux.Vars(r)[pathName], pathName)
	if !ok {
		return
	}
	report, err := h.service.LocationProductPerformance(r.Context(), actorID, locationID, locationType, r.URL.Query().Get("period"))
	if err != nil {
		writeManagementError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *ManagementHandler) transferAssignment(w http.ResponseWriter, r *http.Request) {
	actorID, ok := h.actorID(w, r)
	if !ok {
		return
	}
	targetID, ok := parseID(w, mux.Vars(r)["userId"], "userId")
	if !ok {
		return
	}
	var input management.TransferAssignmentInput
	if err := decodeBody(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	input.UserID = targetID
	input.FromType = management.LocationType(strings.ToLower(strings.TrimSpace(string(input.FromType))))
	input.ToType = management.LocationType(strings.ToLower(strings.TrimSpace(string(input.ToType))))
	input.ToRole = user.UserRole(strings.ToUpper(strings.TrimSpace(string(input.ToRole))))
	if err := h.service.TransferAssignment(r.Context(), actorID, input); err != nil {
		writeManagementError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

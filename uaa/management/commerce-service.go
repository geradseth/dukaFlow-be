package management

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/geradseth/dukaFlow/uaa/user"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"golang.org/x/text/currency"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	PriceRequestPending  = "pending"
	PriceRequestApproved = "approved"
	PriceRequestRejected = "rejected"
)

type CreateProductInput struct {
	SKU                     string                      `json:"sku"`
	Slug                    string                      `json:"slug"`
	Name                    LocalizedText               `json:"name"`
	Description             LocalizedText               `json:"description,omitempty"`
	ShortDescription        LocalizedText               `json:"shortDescription,omitempty"`
	Status                  ProductStatus               `json:"status"`
	Type                    ProductType                 `json:"type"`
	Price                   Money                       `json:"price"`
	CompareAtPrice          *Money                      `json:"compareAtPrice,omitempty"`
	DiscountMinimumQuantity *int64                      `json:"discountMinimumQuantity,omitempty"`
	PartialPayment          PartialPaymentConfiguration `json:"partialPayment"`
	Identifiers             []ProductIdentifier         `json:"identifiers,omitempty"`
	CategoryIDs             []string                    `json:"categoryIds"`
	BrandID                 string                      `json:"brandId,omitempty"`
	Tags                    []string                    `json:"tags"`
	Images                  []ProductImage              `json:"images"`
	Attributes              []ProductAttribute          `json:"attributes"`
	Variants                []ProductVariant            `json:"variants"`
	Inventory               Inventory                   `json:"inventory"`
	Tax                     TaxConfiguration            `json:"tax"`
	Shipping                ShippingConfiguration       `json:"shipping"`
	SEO                     *ProductSEO                 `json:"seo,omitempty"`
	PublishedAt             *time.Time                  `json:"publishedAt,omitempty"`
	Metadata                map[string]any              `json:"metadata,omitempty"`
}

type UpdateProductInput struct {
	SKU                     *string                      `json:"sku,omitempty"`
	Slug                    *string                      `json:"slug,omitempty"`
	Name                    *LocalizedText               `json:"name,omitempty"`
	Description             *LocalizedText               `json:"description,omitempty"`
	ShortDescription        *LocalizedText               `json:"shortDescription,omitempty"`
	Status                  *ProductStatus               `json:"status,omitempty"`
	Type                    *ProductType                 `json:"type,omitempty"`
	Price                   *Money                       `json:"price,omitempty"`
	CompareAtPrice          *Money                       `json:"compareAtPrice,omitempty"`
	DiscountMinimumQuantity *int64                       `json:"discountMinimumQuantity,omitempty"`
	PartialPayment          *PartialPaymentConfiguration `json:"partialPayment,omitempty"`
	Identifiers             *[]ProductIdentifier         `json:"identifiers,omitempty"`
	CategoryIDs             *[]string                    `json:"categoryIds,omitempty"`
	BrandID                 *string                      `json:"brandId,omitempty"`
	Tags                    *[]string                    `json:"tags,omitempty"`
	Images                  *[]ProductImage              `json:"images,omitempty"`
	Attributes              *[]ProductAttribute          `json:"attributes,omitempty"`
	Variants                *[]ProductVariant            `json:"variants,omitempty"`
	Inventory               *Inventory                   `json:"inventory,omitempty"`
	Tax                     *TaxConfiguration            `json:"tax,omitempty"`
	Shipping                *ShippingConfiguration       `json:"shipping,omitempty"`
	SEO                     *ProductSEO                  `json:"seo,omitempty"`
	PublishedAt             *time.Time                   `json:"publishedAt,omitempty"`
	Metadata                *map[string]any              `json:"metadata,omitempty"`
}

type CreateSaleInput struct {
	Items []SaleLineInput `json:"items"`
}

type SaleLineInput struct {
	ProductID uuid.UUID  `json:"productId"`
	VariantID *uuid.UUID `json:"variantId,omitempty"`
	Quantity  int64      `json:"quantity"`
}

type TransferAssignmentInput struct {
	UserID       uuid.UUID     `json:"userId"`
	FromType     LocationType  `json:"fromType"`
	FromLocation uuid.UUID     `json:"fromLocationId"`
	ToType       LocationType  `json:"toType"`
	ToLocation   uuid.UUID     `json:"toLocationId"`
	ToRole       user.UserRole `json:"toRole,omitempty"`
}

type ProductPerformance struct {
	ProductID         uuid.UUID `json:"productId"`
	ProductName       string    `json:"productName"`
	Sales             int64     `json:"sales"`
	UnitsSold         int64     `json:"unitsSold"`
	RevenueByCurrency []Money   `json:"revenueByCurrency"`
}

type KeeperPerformance struct {
	KeeperID          uuid.UUID `json:"keeperId"`
	KeeperName        string    `json:"keeperName"`
	Sales             int64     `json:"sales"`
	UnitsSold         int64     `json:"unitsSold"`
	RevenueByCurrency []Money   `json:"revenueByCurrency"`
}

type PerformanceReport struct {
	Period                    string               `json:"period"`
	From                      time.Time            `json:"from"`
	To                        time.Time            `json:"to"`
	Sales                     int64                `json:"sales"`
	UnitsSold                 int64                `json:"unitsSold"`
	RevenueByCurrency         []Money              `json:"revenueByCurrency"`
	Products                  []ProductPerformance `json:"products"`
	Keepers                   []KeeperPerformance  `json:"keepers,omitempty"`
	BestProduct               *ProductPerformance  `json:"bestProduct,omitempty"`
	MostFrequentlySoldProduct *ProductPerformance  `json:"mostFrequentlySoldProduct,omitempty"`
	BestKeeper                *KeeperPerformance   `json:"bestKeeper,omitempty"`
}

func validPrice(price float64) bool {
	return price > 0 && !math.IsNaN(price) && !math.IsInf(price, 0) &&
		price <= 9999999999.99 && math.Abs(price*100-math.Round(price*100)) < 0.000001
}

func validCurrency(code CurrencyCode) bool {
	if len(code) != 3 {
		return false
	}
	for _, char := range code {
		if char < 'A' || char > 'Z' {
			return false
		}
	}
	_, err := currency.ParseISO(string(code))
	return err == nil
}

func validMoney(money Money, allowZero bool) bool {
	if !validCurrency(money.Currency) || money.Amount.Exponent() < -8 ||
		money.Amount.GreaterThan(decimal.NewFromInt(9999999999999999)) {
		return false
	}
	if allowZero {
		return !money.Amount.IsNegative() &&
			!money.Amount.GreaterThan(decimal.RequireFromString("9999999999999999.99999999"))
	}
	return money.Amount.IsPositive() &&
		!money.Amount.GreaterThan(decimal.RequireFromString("9999999999999999.99999999"))
}

func normalizedMoney(money Money) Money {
	money.Currency = CurrencyCode(strings.ToUpper(strings.TrimSpace(string(money.Currency))))
	return money
}

func hydrateProduct(product *Product) {
	product.Price = Money{Amount: product.PriceAmount, Currency: product.PriceCurrency}
	product.CompareAtPrice = moneyFromAmounts(product.CompareAtAmount, product.CompareAtCurrency)
	if product.PartialPayment.Fulfillment == "" {
		product.PartialPayment.Fulfillment = "after_paid_in_full"
	}
	product.Audit = ProductAudit{
		CreatedAt: product.CreatedAt, UpdatedAt: product.UpdatedAt,
		CreatedBy: product.CreatedByID, UpdatedBy: product.UpdatedByID, Version: product.Version,
	}
	if product.CategoryIDs == nil {
		product.CategoryIDs = []string{}
	}
	if product.Tags == nil {
		product.Tags = []string{}
	}
	if product.Images == nil {
		product.Images = []ProductImage{}
	}
	if product.Attributes == nil {
		product.Attributes = []ProductAttribute{}
	}
	if product.Variants == nil {
		product.Variants = []ProductVariant{}
	}
	for i := range product.Variants {
		hydrateVariant(&product.Variants[i])
	}
}

func hydrateVariant(variant *ProductVariant) {
	variant.Price = Money{Amount: variant.PriceAmount, Currency: variant.PriceCurrency}
	variant.CompareAtPrice = moneyFromAmounts(variant.CompareAtAmount, variant.CompareAtCurrency)
	if variant.Options == nil {
		variant.Options = map[string]string{}
	}
}

func moneyFromAmounts(amount *decimal.Decimal, currency *CurrencyCode) *Money {
	if amount == nil || currency == nil {
		return nil
	}
	return &Money{Amount: *amount, Currency: *currency}
}

func localizedFallback(text LocalizedText) string {
	if value := strings.TrimSpace(text["und"]); value != "" {
		return value
	}
	keys := make([]string, 0, len(text))
	for key := range text {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return ""
	}
	return strings.TrimSpace(text[keys[0]])
}

func (s *Service) ownerActor(ctx context.Context, actorID uuid.UUID) (uuid.UUID, error) {
	var actor user.User
	err := s.db.WithContext(ctx).Where("id = ? AND active = ?", actorID, true).First(&actor).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return uuid.Nil, ErrForbidden
	}
	if err != nil {
		return uuid.Nil, err
	}

	if actor.MustChangePassword || actor.UserType != user.NormalUserType ||
		actor.Role != user.OwnerUserRole || actor.OwnerID != nil {
		return uuid.Nil, ErrForbidden
	}
	return actor.ID, nil
}

func (s *Service) actorOwnerID(ctx context.Context, actorID uuid.UUID) (uuid.UUID, *user.User, error) {
	var actor user.User
	err := s.db.WithContext(ctx).Where("id = ? AND active = ?", actorID, true).First(&actor).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || actor.MustChangePassword {
		return uuid.Nil, nil, ErrForbidden
	}
	if err != nil {
		return uuid.Nil, nil, err
	}
	if actor.Role == user.OwnerUserRole {
		if actor.UserType != user.NormalUserType || actor.OwnerID != nil {
			return uuid.Nil, nil, ErrForbidden
		}
		return actor.ID, &actor, nil
	}
	if actor.UserType != user.NormalUserType || actor.OwnerID == nil {
		return uuid.Nil, nil, ErrForbidden
	}
	if active, err := s.activeOwner(ctx, *actor.OwnerID); err != nil {
		return uuid.Nil, nil, err
	} else if !active {
		return uuid.Nil, nil, ErrForbidden
	}
	return *actor.OwnerID, &actor, nil
}

func (s *Service) ownedLocation(ctx context.Context, ownerID uuid.UUID, locationType LocationType, locationID uuid.UUID) error {
	var err error
	switch locationType {
	case ShopLocation:
		var shop Shop
		err = s.db.WithContext(ctx).Where("id = ? AND owner_id = ? AND status = ?", locationID, ownerID, LocationStatusActive).First(&shop).Error
	case StoreLocation:
		var store Store
		err = s.db.WithContext(ctx).Where("id = ? AND owner_id = ? AND active = ?", locationID, ownerID, true).First(&store).Error
	default:
		return ErrInvalid
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func (s *Service) CreateProduct(ctx context.Context, actorID uuid.UUID, input CreateProductInput) (*Product, error) {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	price := normalizedMoney(input.Price)
	if input.Status == "" {
		input.Status = ProductDraft
	}
	if input.Type == "" {
		input.Type = ProductPhysical
	}
	if input.Slug == "" {
		input.Slug = localizedFallback(input.Name)
	}
	if input.PartialPayment.Fulfillment == "" {
		input.PartialPayment.Fulfillment = "after_paid_in_full"
	}
	product := &Product{
		ID: uuid.New(), OwnerID: ownerID, SKU: strings.ToUpper(strings.TrimSpace(input.SKU)),
		Slug: slugify(input.Slug), Name: input.Name, Description: input.Description,
		ShortDescription: input.ShortDescription, Status: input.Status, Type: input.Type,
		PriceAmount: price.Amount, PriceCurrency: price.Currency, DiscountMinimumQuantity: input.DiscountMinimumQuantity,
		PartialPayment: input.PartialPayment, Identifiers: input.Identifiers, CategoryIDs: input.CategoryIDs,
		BrandID: strings.TrimSpace(input.BrandID), Tags: input.Tags, Images: input.Images,
		Attributes: input.Attributes, Inventory: input.Inventory, Tax: input.Tax,
		Shipping: input.Shipping, SEO: input.SEO, PublishedAt: input.PublishedAt,
		Metadata: input.Metadata, CreatedByID: &actorID, UpdatedByID: &actorID,
		Version: 1, Active: input.Status == ProductActive, CreatedAt: now, UpdatedAt: now,
	}
	setProductComparePrice(product, input.CompareAtPrice)
	if err := validateProduct(product); err != nil {
		return nil, ErrInvalid
	}
	product.LegacyName = localizedFallback(product.Name)
	product.LegacyDescription = localizedFallback(product.Description)
	if product.CategoryIDs == nil {
		product.CategoryIDs = []string{}
	}
	if product.Tags == nil {
		product.Tags = []string{}
	}
	if product.Images == nil {
		product.Images = []ProductImage{}
	}
	if product.Attributes == nil {
		product.Attributes = []ProductAttribute{}
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var slugCount int64
		if err := tx.Unscoped().Model(&Product{}).
			Where("owner_id = ? AND slug = ?", ownerID, product.Slug).
			Count(&slugCount).Error; err != nil {
			return err
		}
		if slugCount > 0 {
			return ErrConflict
		}
		if err := tx.Omit("Variants").Create(product).Error; err != nil {
			return err
		}
		if err := saveProductVariants(tx, ownerID, product.ID, product.PriceCurrency, input.Variants, nil); err != nil {
			return err
		}
		return tx.Preload("Variants").First(product, "id = ?", product.ID).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrConflict
		}
		return nil, err
	}
	hydrateProduct(product)
	return product, nil
}

func (s *Service) ListProducts(ctx context.Context, actorID uuid.UUID) ([]Product, error) {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return nil, err
	}
	var products []Product
	err = s.db.WithContext(ctx).Where("owner_id = ?", ownerID).
		Preload("Variants").Order("sku ASC").Find(&products).Error
	for i := range products {
		hydrateProduct(&products[i])
	}
	return products, err
}

func (s *Service) UpdateProduct(ctx context.Context, actorID, productID uuid.UUID, input UpdateProductInput) error {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return err
	}
	if input == (UpdateProductInput{}) {
		return ErrInvalid
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var product Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ?", productID, ownerID).
			Preload("Variants").First(&product).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		hydrateProduct(&product)
		if input.SKU != nil {
			product.SKU = strings.ToUpper(strings.TrimSpace(*input.SKU))
		}
		if input.Slug != nil {
			product.Slug = slugify(*input.Slug)
		}
		if input.Name != nil {
			product.Name = *input.Name
		}
		if input.Description != nil {
			product.Description = *input.Description
		}
		if input.ShortDescription != nil {
			product.ShortDescription = *input.ShortDescription
		}
		if input.Status != nil {
			product.Status = *input.Status
		}
		if input.Type != nil {
			product.Type = *input.Type
		}
		if input.Price != nil {
			price := normalizedMoney(*input.Price)
			if price.Currency != product.PriceCurrency {
				var overrideCount int64
				if err := tx.Model(&ProductPrice{}).
					Where("owner_id = ? AND product_id = ?", ownerID, product.ID).
					Count(&overrideCount).Error; err != nil {
					return err
				}
				if overrideCount > 0 {
					return ErrConflict
				}
				if len(product.Variants) > 0 && input.Variants == nil {
					return ErrConflict
				}
				if product.CompareAtCurrency != nil && *product.CompareAtCurrency != price.Currency && input.CompareAtPrice == nil {
					return ErrConflict
				}
			}
			product.PriceAmount, product.PriceCurrency = price.Amount, price.Currency
		}
		if input.CompareAtPrice != nil {
			setProductComparePrice(&product, input.CompareAtPrice)
		}
		if input.DiscountMinimumQuantity != nil {
			product.DiscountMinimumQuantity = input.DiscountMinimumQuantity
		}
		if input.PartialPayment != nil {
			product.PartialPayment = *input.PartialPayment
		}
		if input.Identifiers != nil {
			product.Identifiers = *input.Identifiers
		}
		if input.CategoryIDs != nil {
			product.CategoryIDs = *input.CategoryIDs
		}
		if input.BrandID != nil {
			product.BrandID = strings.TrimSpace(*input.BrandID)
		}
		if input.Tags != nil {
			product.Tags = *input.Tags
		}
		if input.Images != nil {
			product.Images = *input.Images
		}
		if input.Attributes != nil {
			product.Attributes = *input.Attributes
		}
		if input.Inventory != nil {
			product.Inventory = *input.Inventory
		}
		if input.Tax != nil {
			product.Tax = *input.Tax
		}
		if input.Shipping != nil {
			product.Shipping = *input.Shipping
		}
		if input.SEO != nil {
			product.SEO = input.SEO
		}
		if input.PublishedAt != nil {
			product.PublishedAt = input.PublishedAt
		}
		if input.Metadata != nil {
			product.Metadata = *input.Metadata
		}
		product.LegacyName = localizedFallback(product.Name)
		product.LegacyDescription = localizedFallback(product.Description)
		product.Active = product.Status == ProductActive
		product.UpdatedByID = &actorID
		product.UpdatedAt = time.Now().UTC()
		product.Version++
		var slugCount int64
		if err := tx.Unscoped().Model(&Product{}).
			Where("owner_id = ? AND slug = ? AND id <> ?", ownerID, product.Slug, product.ID).
			Count(&slugCount).Error; err != nil {
			return err
		}
		if slugCount > 0 {
			return ErrConflict
		}
		existingVariants := append([]ProductVariant{}, product.Variants...)
		if input.Variants != nil {
			product.Variants = nil
		}
		if err := validateProduct(&product); err != nil {
			return ErrInvalid
		}
		if err := tx.Omit("Variants").Save(&product).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrConflict
			}
			return err
		}
		if input.Variants != nil {
			if err := saveProductVariants(tx, ownerID, product.ID, product.PriceCurrency, *input.Variants, existingVariants); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) DeactivateProduct(ctx context.Context, actorID, productID uuid.UUID) error {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	result := s.db.WithContext(ctx).Model(&Product{}).
		Where("id = ? AND owner_id = ?", productID, ownerID).
		Updates(map[string]any{"status": ProductArchived, "active": false, "updated_by_id": actorID, "updated_at": now, "version": gorm.Expr("version + 1")})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func setProductComparePrice(product *Product, compareAt *Money) {
	if compareAt == nil {
		product.CompareAtAmount = nil
		product.CompareAtCurrency = nil
		return
	}
	value := normalizedMoney(*compareAt)
	product.CompareAtAmount = &value.Amount
	product.CompareAtCurrency = &value.Currency
}

func validateProduct(product *Product) error {
	product.SKU = strings.ToUpper(strings.TrimSpace(product.SKU))
	product.Slug = slugify(product.Slug)
	if product.SKU == "" || len(product.SKU) > 100 || product.Slug == "" || len(product.Slug) > 180 ||
		len(localizedFallback(product.Name)) > 150 {
		return ErrInvalid
	}
	if len(product.Name) == 0 || localizedFallback(product.Name) == "" ||
		!validMoney(Money{Amount: product.PriceAmount, Currency: product.PriceCurrency}, true) {
		return ErrInvalid
	}
	if product.Status != ProductDraft && product.Status != ProductActive && product.Status != ProductArchived {
		return ErrInvalid
	}
	if product.Type != ProductPhysical && product.Type != ProductDigital && product.Type != ProductService {
		return ErrInvalid
	}
	if product.CompareAtAmount != nil || product.CompareAtCurrency != nil {
		if product.CompareAtAmount == nil || product.CompareAtCurrency == nil ||
			!validMoney(Money{Amount: *product.CompareAtAmount, Currency: *product.CompareAtCurrency}, false) ||
			*product.CompareAtCurrency != product.PriceCurrency ||
			product.CompareAtAmount.LessThan(product.PriceAmount) {
			return ErrInvalid
		}
	}
	if product.DiscountMinimumQuantity != nil && *product.DiscountMinimumQuantity < 1 {
		return ErrInvalid
	}
	if product.PartialPayment.Fulfillment == "" {
		product.PartialPayment.Fulfillment = "after_paid_in_full"
	}
	if product.PartialPayment.Fulfillment != "after_first_installment" &&
		product.PartialPayment.Fulfillment != "after_paid_in_full" {
		return ErrInvalid
	}
	if err := validateInventory(product.Inventory); err != nil {
		return err
	}
	if product.Tax.Rate != nil && (math.IsNaN(*product.Tax.Rate) || math.IsInf(*product.Tax.Rate, 0) || *product.Tax.Rate < 0 || *product.Tax.Rate > 1) {
		return ErrInvalid
	}
	if product.Shipping.Weight != nil {
		weight := product.Shipping.Weight
		if math.IsNaN(weight.Value) || math.IsInf(weight.Value, 0) || weight.Value <= 0 ||
			weight.Unit != "g" && weight.Unit != "kg" && weight.Unit != "oz" && weight.Unit != "lb" {
			return ErrInvalid
		}
	}
	if product.Shipping.Dimensions != nil {
		dimensions := product.Shipping.Dimensions
		if math.IsNaN(dimensions.Length) || math.IsInf(dimensions.Length, 0) || dimensions.Length <= 0 ||
			math.IsNaN(dimensions.Width) || math.IsInf(dimensions.Width, 0) || dimensions.Width <= 0 ||
			math.IsNaN(dimensions.Height) || math.IsInf(dimensions.Height, 0) || dimensions.Height <= 0 ||
			dimensions.Unit != "mm" && dimensions.Unit != "cm" && dimensions.Unit != "in" {
			return ErrInvalid
		}
	}
	for _, image := range product.Images {
		if strings.TrimSpace(image.URL) == "" || image.SortOrder < 0 {
			return ErrInvalid
		}
		for name, url := range image.Renditions {
			if strings.TrimSpace(name) == "" || strings.TrimSpace(url) == "" {
				return ErrInvalid
			}
		}
	}
	for _, identifier := range product.Identifiers {
		if !validIdentifierType(identifier.Type) || strings.TrimSpace(identifier.Value) == "" {
			return ErrInvalid
		}
	}
	for _, attribute := range product.Attributes {
		if strings.TrimSpace(attribute.Code) == "" || len(attribute.Name) == 0 || !validAttributeValue(attribute.Value) {
			return ErrInvalid
		}
	}
	if strings.TrimSpace(product.BrandID) != "" && len(product.BrandID) > 100 {
		return ErrInvalid
	}
	for _, variant := range product.Variants {
		if err := validateVariant(variant, product.PriceCurrency); err != nil {
			return err
		}
	}
	return nil
}

func validAttributeValue(value any) bool {
	switch typed := value.(type) {
	case string, bool, int, int64:
		return true
	case float32:
		return !math.IsNaN(float64(typed)) && !math.IsInf(float64(typed), 0)
	case float64:
		return !math.IsNaN(typed) && !math.IsInf(typed, 0)
	case []string:
		return true
	case []any:
		for _, item := range typed {
			if _, ok := item.(string); !ok {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func validateInventory(inventory Inventory) error {
	if inventory.QuantityOnHand < 0 || inventory.QuantityReserved < 0 ||
		inventory.QuantityReserved > inventory.QuantityOnHand ||
		inventory.LowStockThreshold != nil && *inventory.LowStockThreshold < 0 {
		return ErrInvalid
	}
	for _, quantity := range inventory.WarehouseQuantities {
		if quantity < 0 {
			return ErrInvalid
		}
	}
	return nil
}

func validateVariant(variant ProductVariant, baseCurrency CurrencyCode) error {
	if strings.TrimSpace(variant.SKU) == "" || len(variant.SKU) > 100 ||
		!validMoney(normalizedMoney(variant.Price), false) ||
		variant.Price.Currency != baseCurrency ||
		variant.Options == nil {
		return ErrInvalid
	}
	if err := validateInventory(variant.Inventory); err != nil {
		return err
	}
	if variant.CompareAtPrice != nil &&
		(!validMoney(normalizedMoney(*variant.CompareAtPrice), false) ||
			variant.CompareAtPrice.Currency != baseCurrency ||
			variant.CompareAtPrice.Amount.LessThan(variant.Price.Amount)) {
		return ErrInvalid
	}
	for _, identifier := range variant.Identifiers {
		if !validIdentifierType(identifier.Type) || strings.TrimSpace(identifier.Value) == "" {
			return ErrInvalid
		}
	}
	return nil
}

func validIdentifierType(value string) bool {
	switch value {
	case "gtin", "upc", "ean", "isbn", "mpn", "custom":
		return true
	default:
		return false
	}
}

func saveProductVariants(tx *gorm.DB, ownerID, productID uuid.UUID, currency CurrencyCode, variants []ProductVariant, existing []ProductVariant) error {
	existingByID := make(map[uuid.UUID]ProductVariant, len(existing))
	for _, variant := range existing {
		existingByID[variant.ID] = variant
	}
	seenIDs := make(map[uuid.UUID]struct{}, len(variants))
	seenSKUs := make(map[string]struct{}, len(variants))
	now := time.Now().UTC()
	for i := range variants {
		variant := variants[i]
		variant.SKU = strings.ToUpper(strings.TrimSpace(variant.SKU))
		if variant.ID == uuid.Nil {
			variant.ID = uuid.New()
			variant.CreatedAt = now
		} else if existing == nil {
			variant.CreatedAt = now
		} else {
			prior, ok := existingByID[variant.ID]
			if !ok {
				return ErrInvalid
			}
			variant.CreatedAt = prior.CreatedAt
		}
		if _, ok := seenIDs[variant.ID]; ok {
			return ErrInvalid
		}
		if _, ok := seenSKUs[variant.SKU]; ok {
			return ErrConflict
		}
		seenIDs[variant.ID] = struct{}{}
		seenSKUs[variant.SKU] = struct{}{}
		variant.OwnerID = ownerID
		variant.ProductID = productID
		variant.Price = normalizedMoney(variant.Price)
		variant.PriceAmount = variant.Price.Amount
		variant.PriceCurrency = variant.Price.Currency
		if variant.CompareAtPrice != nil {
			value := normalizedMoney(*variant.CompareAtPrice)
			variant.CompareAtPrice = &value
			variant.CompareAtAmount = &value.Amount
			variant.CompareAtCurrency = &value.Currency
		}
		if err := validateVariant(variant, currency); err != nil {
			return ErrInvalid
		}
		variant.UpdatedAt = now
		if _, wasExisting := existingByID[variant.ID]; wasExisting {
			if err := tx.Omit("Product").Save(&variant).Error; err != nil {
				return err
			}
		} else if err := tx.Omit("Product").Create(&variant).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrConflict
			}
			return err
		}
	}
	for id := range existingByID {
		if _, retained := seenIDs[id]; !retained {
			if err := tx.Model(&ProductVariant{}).
				Where("id = ? AND product_id = ?", id, productID).
				Update("active", false).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func slugify(value string) string {
	var result strings.Builder
	lastHyphen := false
	for _, char := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			result.WriteRune(char)
			lastHyphen = false
		} else if result.Len() > 0 && !lastHyphen {
			result.WriteByte('-')
			lastHyphen = true
		}
	}
	return strings.Trim(result.String(), "-")
}

func (s *Service) ListLocationProducts(ctx context.Context, actorID, locationID uuid.UUID, locationType LocationType) ([]Product, error) {
	ownerID, actor, err := s.actorOwnerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if err := s.ownedLocation(ctx, ownerID, locationType, locationID); err != nil {
		return nil, err
	}
	if actor.Role != user.OwnerUserRole {
		var allowed bool
		if locationType == ShopLocation {
			allowed, err = s.CanShop(ctx, actorID, locationID, "products.read")
		} else {
			allowed, err = s.CanStore(ctx, actorID, locationID, "products.read")
		}
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, ErrForbidden
		}
	}
	var products []Product
	err = s.db.WithContext(ctx).Where("owner_id = ? AND status = ?", ownerID, ProductActive).
		Preload("Variants").Order("sku ASC").Find(&products).Error
	if err != nil {
		return nil, err
	}
	for i := range products {
		hydrateProduct(&products[i])
	}
	if len(products) == 0 {
		return products, nil
	}
	productIDs := make([]uuid.UUID, 0, len(products))
	for _, product := range products {
		productIDs = append(productIDs, product.ID)
	}
	var prices []ProductPrice
	if err := s.db.WithContext(ctx).
		Where("product_id IN ? AND location_type = ? AND location_id = ?", productIDs, locationType, locationID).
		Find(&prices).Error; err != nil {
		return nil, err
	}
	pricesByProduct := make(map[uuid.UUID]Money, len(prices))
	for _, price := range prices {
		pricesByProduct[price.ProductID] = Money{Amount: price.Amount, Currency: price.Currency}
	}
	for i := range products {
		effective := products[i].Price
		if price, exists := pricesByProduct[products[i].ID]; exists {
			products[i].LocationPrice = &price
			effective = price
		}
		products[i].EffectivePrice = &effective
	}
	return products, nil
}

func (s *Service) ChangeProductPrice(ctx context.Context, actorID, productID, locationID uuid.UUID, locationType LocationType, price Money) (*PriceChangeRequest, error) {
	price = normalizedMoney(price)
	if !validMoney(price, false) {
		return nil, ErrInvalid
	}
	ownerID, actor, err := s.actorOwnerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if err := s.ownedLocation(ctx, ownerID, locationType, locationID); err != nil {
		return nil, err
	}
	var product Product
	if err := s.db.WithContext(ctx).
		Where("id = ? AND owner_id = ? AND active = ?", productID, ownerID, true).
		First(&product).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	if price.Currency != product.PriceCurrency {
		return nil, ErrInvalid
	}
	if actor.Role == user.OwnerUserRole {
		if err := s.upsertProductPrice(ctx, ownerID, productID, locationID, locationType, actorID, nil, price); err != nil {
			return nil, err
		}
		return nil, nil
	}

	var allowed bool
	if locationType == ShopLocation {
		allowed, err = s.CanShop(ctx, actorID, locationID, "products.price.update")
	} else {
		allowed, err = s.CanStore(ctx, actorID, locationID, "products.price.update")
	}
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrForbidden
	}
	var grants int64
	if err := s.db.WithContext(ctx).Model(&ProductPricePermission{}).
		Where("owner_id = ? AND product_id = ? AND location_type = ? AND location_id = ? AND user_id = ?",
			ownerID, productID, locationType, locationID, actorID).
		Count(&grants).Error; err != nil {
		return nil, err
	}
	if grants == 0 {
		return nil, ErrForbidden
	}
	request := &PriceChangeRequest{}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var requester user.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", actorID, ownerID, true).First(&requester).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrForbidden
			}
			return err
		}
		if err := lockOwnedLocation(tx, ownerID, locationType, locationID); err != nil {
			return err
		}
		allowed, err := hasLocationPermissionTx(tx, actorID, locationID, locationType, "products.price.update")
		if err != nil {
			return err
		}
		if !allowed {
			return ErrForbidden
		}
		var lockedGrant ProductPricePermission
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("owner_id = ? AND product_id = ? AND location_type = ? AND location_id = ? AND user_id = ?",
				ownerID, productID, locationType, locationID, actorID).
			First(&lockedGrant).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrForbidden
		} else if err != nil {
			return err
		}
		var lockedProduct Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", productID, ownerID, true).
			First(&lockedProduct).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if lockedProduct.PriceCurrency != price.Currency {
			return ErrConflict
		}
		var pending int64
		if err := tx.Model(&PriceChangeRequest{}).
			Where("owner_id = ? AND product_id = ? AND location_type = ? AND location_id = ? AND status = ?",
				ownerID, productID, locationType, locationID, PriceRequestPending).
			Count(&pending).Error; err != nil {
			return err
		}
		if pending > 0 {
			return ErrConflict
		}
		var lockedPrice ProductPrice
		priceErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("product_id = ? AND location_type = ? AND location_id = ?", productID, locationType, locationID).
			First(&lockedPrice).Error
		if priceErr != nil && !errors.Is(priceErr, gorm.ErrRecordNotFound) {
			return priceErr
		}
		*request = PriceChangeRequest{
			ID: uuid.New(), OwnerID: ownerID, ProductID: productID, LocationType: locationType,
			LocationID: locationID, RequestedBy: actorID, ProposedAmount: price.Amount,
			ProposedCurrency: price.Currency, ProposedPrice: price, Status: PriceRequestPending,
		}
		if priceErr == nil {
			current := Money{Amount: lockedPrice.Amount, Currency: lockedPrice.Currency}
			request.CurrentAmount = &lockedPrice.Amount
			request.CurrentCurrency = &lockedPrice.Currency
			request.CurrentPrice = &current
		}
		return tx.Create(request).Error
	})
	if err != nil {
		return nil, err
	}
	return request, nil
}

func (s *Service) upsertProductPrice(ctx context.Context, ownerID, productID, locationID uuid.UUID, locationType LocationType, changedBy uuid.UUID, approvedBy *uuid.UUID, price Money) error {
	now := time.Now().UTC()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockOwnedLocation(tx, ownerID, locationType, locationID); err != nil {
			return err
		}
		var product Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", productID, ownerID, true).First(&product).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if price.Currency != product.PriceCurrency {
			return ErrInvalid
		}
		var current ProductPrice
		priceErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("product_id = ? AND location_type = ? AND location_id = ?", productID, locationType, locationID).
			First(&current).Error
		if priceErr != nil && !errors.Is(priceErr, gorm.ErrRecordNotFound) {
			return priceErr
		}
		record := ProductPrice{
			ID: uuid.New(), OwnerID: ownerID, ProductID: productID, LocationType: locationType,
			LocationID: locationID, Amount: price.Amount, Currency: price.Currency,
			UpdatedBy: changedBy, UpdatedAt: now,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "product_id"}, {Name: "location_type"}, {Name: "location_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"amount", "currency", "updated_by", "updated_at"}),
		}).Create(&record).Error; err != nil {
			return err
		}
		oldPrice := priceOld(current, priceErr)
		history := ProductPriceHistory{
			ID: uuid.New(), OwnerID: ownerID, ProductID: productID, LocationType: locationType,
			LocationID: locationID, OldPrice: oldPrice,
			NewAmount: price.Amount, NewCurrency: price.Currency,
			ChangedBy: changedBy, ApprovedBy: approvedBy, ChangedAt: now,
		}
		if oldPrice != nil {
			history.OldAmount = &oldPrice.Amount
			history.OldCurrency = &oldPrice.Currency
		}
		return tx.Create(&history).Error
	})
}

func (s *Service) GrantProductPricePermission(ctx context.Context, actorID, productID, locationID, targetID uuid.UUID, locationType LocationType) error {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return err
	}
	if err := s.ownedLocation(ctx, ownerID, locationType, locationID); err != nil {
		return err
	}
	var product Product
	if err := s.db.WithContext(ctx).Where("id = ? AND owner_id = ? AND active = ?", productID, ownerID, true).First(&product).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if err := s.userBelongsToTenant(ctx, ownerID, targetID); err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target user.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", targetID, ownerID, true).First(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if err := lockOwnedLocation(tx, ownerID, locationType, locationID); err != nil {
			return err
		}
		var assignmentCount int64
		query := tx.Model(&ShopRoleAssignment{}).
			Where("shop_id = ? AND user_id = ? AND role IN ?", locationID, targetID, []user.UserRole{user.ShopKeeperUserRole, user.ManagerUserRole})
		if locationType == StoreLocation {
			query = tx.Model(&StoreRoleAssignment{}).
				Where("store_id = ? AND user_id = ? AND role IN ?", locationID, targetID, []user.UserRole{user.StoreKeeperUserRole, user.ManagerUserRole})
		}
		if err := query.Count(&assignmentCount).Error; err != nil {
			return err
		}
		if assignmentCount == 0 {
			return ErrInvalid
		}
		grant := ProductPricePermission{
			ID: uuid.New(), OwnerID: ownerID, ProductID: productID, LocationType: locationType,
			LocationID: locationID, UserID: targetID, GrantedBy: actorID, GrantedAt: time.Now().UTC(),
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "product_id"}, {Name: "location_type"}, {Name: "location_id"}, {Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"owner_id", "granted_by", "granted_at"}),
		}).Create(&grant).Error
	})
}

func (s *Service) RevokeProductPricePermission(ctx context.Context, actorID, productID, locationID, targetID uuid.UUID, locationType LocationType) error {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Where(
			"owner_id = ? AND product_id = ? AND location_type = ? AND location_id = ? AND user_id = ?",
			ownerID, productID, locationType, locationID, targetID,
		).Delete(&ProductPricePermission{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		now := time.Now().UTC()
		return tx.Model(&PriceChangeRequest{}).
			Where("owner_id = ? AND product_id = ? AND location_type = ? AND location_id = ? AND requested_by = ? AND status = ?",
				ownerID, productID, locationType, locationID, targetID, PriceRequestPending).
			Updates(map[string]any{
				"status": PriceRequestRejected, "reviewed_by": actorID, "reviewed_at": now,
				"review_note": "price permission revoked",
			}).Error
	})
}

func (s *Service) ProductPricePermissions(ctx context.Context, actorID, productID, locationID uuid.UUID, locationType LocationType) ([]ProductPricePermission, error) {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if err := s.ownedLocation(ctx, ownerID, locationType, locationID); err != nil {
		return nil, err
	}
	var product Product
	if err := s.db.WithContext(ctx).Where("id = ? AND owner_id = ?", productID, ownerID).
		First(&product).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	var permissions []ProductPricePermission
	err = s.db.WithContext(ctx).
		Where("owner_id = ? AND product_id = ? AND location_type = ? AND location_id = ?",
			ownerID, productID, locationType, locationID).
		Order("granted_at ASC").Find(&permissions).Error
	return permissions, err
}

func (s *Service) ProductPriceHistory(ctx context.Context, actorID, productID, locationID uuid.UUID, locationType LocationType) ([]ProductPriceHistory, error) {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if err := s.ownedLocation(ctx, ownerID, locationType, locationID); err != nil {
		return nil, err
	}
	var product Product
	if err := s.db.WithContext(ctx).Where("id = ? AND owner_id = ?", productID, ownerID).
		First(&product).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	var history []ProductPriceHistory
	err = s.db.WithContext(ctx).
		Where("owner_id = ? AND product_id = ? AND location_type = ? AND location_id = ?",
			ownerID, productID, locationType, locationID).
		Order("changed_at DESC").Limit(500).Find(&history).Error
	for i := range history {
		history[i].OldPrice = moneyFromAmounts(history[i].OldAmount, history[i].OldCurrency)
		history[i].NewPrice = Money{Amount: history[i].NewAmount, Currency: history[i].NewCurrency}
	}
	return history, err
}

func (s *Service) ListPriceChangeRequests(ctx context.Context, actorID uuid.UUID, status string) ([]PriceChangeRequest, error) {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return nil, err
	}
	query := s.db.WithContext(ctx).Where("owner_id = ?", ownerID)
	if status != "" {
		if status != PriceRequestPending && status != PriceRequestApproved && status != PriceRequestRejected {
			return nil, ErrInvalid
		}
		query = query.Where("status = ?", status)
	}
	var requests []PriceChangeRequest
	err = query.Order("created_at DESC").Limit(500).Find(&requests).Error
	for i := range requests {
		requests[i].CurrentPrice = moneyFromAmounts(requests[i].CurrentAmount, requests[i].CurrentCurrency)
		requests[i].ProposedPrice = Money{Amount: requests[i].ProposedAmount, Currency: requests[i].ProposedCurrency}
	}
	return requests, err
}

func (s *Service) ReviewPriceChangeRequest(ctx context.Context, actorID, requestID uuid.UUID, approve bool, note string) error {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return err
	}
	note = strings.TrimSpace(note)
	if len(note) > 500 {
		return ErrInvalid
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var request PriceChangeRequest
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ?", requestID, ownerID).First(&request).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if request.Status != PriceRequestPending {
			return ErrConflict
		}
		status := PriceRequestRejected
		if approve {
			if err := validatePendingPriceTarget(tx, request); err != nil {
				return err
			}
			var current ProductPrice
			priceErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("product_id = ? AND location_type = ? AND location_id = ?",
					request.ProductID, request.LocationType, request.LocationID).
				First(&current).Error
			if priceErr != nil && !errors.Is(priceErr, gorm.ErrRecordNotFound) {
				return priceErr
			}
			switch {
			case request.CurrentAmount == nil && priceErr == nil:
				return ErrConflict
			case request.CurrentAmount != nil && (priceErr != nil || request.CurrentCurrency == nil ||
				!current.Amount.Equal(*request.CurrentAmount) || current.Currency != *request.CurrentCurrency):
				return ErrConflict
			}
			status = PriceRequestApproved
			if err := s.upsertProductPriceTx(tx, request, actorID); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		return tx.Model(&request).Updates(map[string]any{
			"status": status, "reviewed_by": actorID, "reviewed_at": now, "review_note": note,
		}).Error
	})
}

func validatePendingPriceTarget(tx *gorm.DB, request PriceChangeRequest) error {
	var product Product
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND owner_id = ? AND active = ?", request.ProductID, request.OwnerID, true).
		First(&product).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if product.PriceCurrency != request.ProposedCurrency {
		return ErrConflict
	}
	if !validMoney(Money{Amount: request.ProposedAmount, Currency: request.ProposedCurrency}, false) {
		return ErrInvalid
	}
	if request.LocationType == ShopLocation {
		var shop Shop
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND status = ?", request.LocationID, request.OwnerID, LocationStatusActive).
			First(&shop).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		} else {
			return err
		}
	}
	if request.LocationType == StoreLocation {
		var store Store
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", request.LocationID, request.OwnerID, true).
			First(&store).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		} else {
			return err
		}
	}
	return ErrInvalid
}

func (s *Service) upsertProductPriceTx(tx *gorm.DB, request PriceChangeRequest, ownerID uuid.UUID) error {
	now := time.Now().UTC()
	record := ProductPrice{
		ID: uuid.New(), OwnerID: request.OwnerID, ProductID: request.ProductID,
		LocationType: request.LocationType, LocationID: request.LocationID,
		Amount: request.ProposedAmount, Currency: request.ProposedCurrency,
		UpdatedBy: request.RequestedBy, UpdatedAt: now,
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "product_id"}, {Name: "location_type"}, {Name: "location_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"amount", "currency", "updated_by", "updated_at"}),
	}).Create(&record).Error; err != nil {
		return err
	}
	oldAmount := request.CurrentAmount
	oldCurrency := request.CurrentCurrency
	history := ProductPriceHistory{
		ID: uuid.New(), OwnerID: request.OwnerID, ProductID: request.ProductID,
		LocationType: request.LocationType, LocationID: request.LocationID,
		OldAmount: oldAmount, OldCurrency: oldCurrency,
		NewAmount: request.ProposedAmount, NewCurrency: request.ProposedCurrency,
		ChangedBy:  request.RequestedBy,
		ApprovedBy: &ownerID, ChangedAt: now,
	}
	return tx.Create(&history).Error
}

func (s *Service) CreateSale(ctx context.Context, actorID, locationID uuid.UUID, locationType LocationType, input CreateSaleInput) (*Sale, error) {
	if len(input.Items) == 0 || len(input.Items) > 100 {
		return nil, ErrInvalid
	}
	ownerID, actor, err := s.actorOwnerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if err := s.ownedLocation(ctx, ownerID, locationType, locationID); err != nil {
		return nil, err
	}
	if actor.Role != user.OwnerUserRole {
		var allowed bool
		if locationType == ShopLocation {
			allowed, err = s.CanShop(ctx, actorID, locationID, "sales.create")
		} else {
			allowed, err = s.CanStore(ctx, actorID, locationID, "sales.create")
		}
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, ErrForbidden
		}
	}
	type saleLine struct {
		product     Product
		variantID   *uuid.UUID
		productName string
		variantName string
		price       Money
		quantity    int64
	}
	returned := &Sale{}
	items := append([]SaleLineInput(nil), input.Items...)
	sort.Slice(items, func(i, j int) bool {
		if items[i].ProductID != items[j].ProductID {
			return items[i].ProductID.String() < items[j].ProductID.String()
		}
		if items[i].VariantID == nil {
			return items[j].VariantID != nil
		}
		if items[j].VariantID == nil {
			return false
		}
		return items[i].VariantID.String() < items[j].VariantID.String()
	})
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var seller user.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND active = ?", actorID, true).First(&seller).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrForbidden
			}
			return err
		}
		if err := lockOwnedLocation(tx, ownerID, locationType, locationID); err != nil {
			return err
		}
		if seller.Role != user.OwnerUserRole {
			allowed, err := hasLocationPermissionTx(tx, actorID, locationID, locationType, "sales.create")
			if err != nil {
				return err
			}
			if !allowed {
				return ErrForbidden
			}
		}
		lines := make([]saleLine, 0, len(items))
		total := decimal.Zero
		var currency CurrencyCode
		for _, item := range items {
			if item.ProductID == uuid.Nil || item.Quantity < 1 || item.Quantity > 1000000 {
				return ErrInvalid
			}
			if len(lines) > 0 && lines[len(lines)-1].product.ID == item.ProductID &&
				sameOptionalUUID(lines[len(lines)-1].variantID, item.VariantID) {
				return ErrInvalid
			}
			var product Product
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND owner_id = ? AND status = ?", item.ProductID, ownerID, ProductActive).
				First(&product).Error; errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			} else if err != nil {
				return err
			}
			price := Money{Amount: product.PriceAmount, Currency: product.PriceCurrency}
			productName := localizedFallback(product.Name)
			variantName := ""
			if item.VariantID != nil {
				var variant ProductVariant
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
					Where("id = ? AND product_id = ? AND active = ?", *item.VariantID, product.ID, true).
					First(&variant).Error; errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrNotFound
				} else if err != nil {
					return err
				}
				price = Money{Amount: variant.PriceAmount, Currency: variant.PriceCurrency}
				variantName = localizedFallback(variant.Name)
				if err := consumeInventory(&variant.Inventory, item.Quantity); err != nil {
					return err
				}
				if err := tx.Model(&variant).Update("Inventory", variant.Inventory).Error; err != nil {
					return err
				}
			} else if err := consumeInventory(&product.Inventory, item.Quantity); err != nil {
				return err
			} else if err := tx.Model(&product).Update("Inventory", product.Inventory).Error; err != nil {
				return err
			}
			if item.VariantID == nil {
				var override ProductPrice
				priceErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
					Where("product_id = ? AND location_type = ? AND location_id = ?", product.ID, locationType, locationID).
					First(&override).Error
				if priceErr != nil && !errors.Is(priceErr, gorm.ErrRecordNotFound) {
					return priceErr
				}
				if priceErr == nil {
					price = Money{Amount: override.Amount, Currency: override.Currency}
				}
			}
			if !validMoney(price, false) {
				return ErrInvalid
			}
			if currency == "" {
				currency = price.Currency
			} else if price.Currency != currency {
				return ErrInvalid
			}
			total = total.Add(price.Amount.Mul(decimal.NewFromInt(item.Quantity)))
			if !validMoney(Money{Amount: total, Currency: currency}, false) {
				return ErrInvalid
			}
			variantID := item.VariantID
			lines = append(lines, saleLine{
				product: product, variantID: variantID, productName: productName, variantName: variantName,
				price: price, quantity: item.Quantity,
			})
		}
		now := time.Now().UTC()
		sale := Sale{
			ID: uuid.New(), OwnerID: ownerID, LocationType: locationType,
			LocationID: locationID, KeeperID: actorID, TotalAmount: total, Currency: currency,
			Total: Money{Amount: total, Currency: currency}, SoldAt: now,
		}
		if err := tx.Create(&sale).Error; err != nil {
			return err
		}
		items := make([]SaleItem, 0, len(lines))
		for _, line := range lines {
			lineTotal := line.price.Amount.Mul(decimal.NewFromInt(line.quantity))
			items = append(items, SaleItem{
				ID: uuid.New(), SaleID: sale.ID, ProductID: line.product.ID, VariantID: line.variantID,
				ProductName: line.productName, VariantName: line.variantName, Quantity: line.quantity,
				UnitPriceAmount: line.price.Amount, UnitCurrency: line.price.Currency,
				UnitPrice: line.price, LineTotalAmount: lineTotal, LineCurrency: line.price.Currency,
				LineTotal: Money{Amount: lineTotal, Currency: line.price.Currency},
			})
		}
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
		sale.Items = items
		*returned = sale
		return nil
	})
	if err != nil {
		return nil, err
	}
	return returned, nil
}

func sameOptionalUUID(left, right *uuid.UUID) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func consumeInventory(inventory *Inventory, quantity int64) error {
	if !inventory.TrackQuantity {
		return nil
	}
	available := inventory.QuantityOnHand - inventory.QuantityReserved
	if quantity > available && !inventory.AllowBackorder {
		return ErrConflict
	}
	quantityToDeduct := quantity
	if quantityToDeduct > available {
		quantityToDeduct = available
	}
	inventory.QuantityOnHand -= quantityToDeduct
	return nil
}

type reportPeriod struct {
	name string
	from time.Time
	to   time.Time
}

func periodRange(value string, now time.Time) (reportPeriod, error) {
	now = now.UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "today":
		return reportPeriod{"today", today, now}, nil
	case "3days", "three-days":
		return reportPeriod{"3days", today.AddDate(0, 0, -2), now}, nil
	case "week", "7days":
		return reportPeriod{"week", today.AddDate(0, 0, -6), now}, nil
	case "month", "30days":
		return reportPeriod{"month", today.AddDate(0, 0, -29), now}, nil
	case "90days":
		return reportPeriod{"90days", today.AddDate(0, 0, -89), now}, nil
	default:
		return reportPeriod{}, ErrInvalid
	}
}

func (s *Service) KeeperPerformance(ctx context.Context, actorID uuid.UUID, period string) (*PerformanceReport, error) {
	ownerID, _, err := s.actorOwnerID(ctx, actorID)
	if err != nil {
		return nil, err
	}

	return s.keeperPerformance(ctx, ownerID, actorID, period)
}

func (s *Service) KeeperPerformanceForOwner(ctx context.Context, actorID, keeperID uuid.UUID, period string) (*PerformanceReport, error) {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if err := s.userBelongsToTenant(ctx, ownerID, keeperID); err != nil {
		return nil, err
	}
	return s.keeperPerformance(ctx, ownerID, keeperID, period)
}

func (s *Service) keeperPerformance(ctx context.Context, ownerID, keeperID uuid.UUID, period string) (*PerformanceReport, error) {
	rangeValue, err := periodRange(period, time.Now())
	if err != nil {
		return nil, err
	}
	report := &PerformanceReport{
		Period: rangeValue.name, From: rangeValue.from, To: rangeValue.to,
		Products: []ProductPerformance{}, RevenueByCurrency: []Money{},
	}
	query := s.db.WithContext(ctx).Model(&Sale{}).
		Where("owner_id = ? AND keeper_id = ? AND sold_at >= ? AND sold_at <= ?", ownerID, keeperID, rangeValue.from, rangeValue.to)
	if err := query.Count(&report.Sales).Error; err != nil {
		return nil, err
	}
	report.RevenueByCurrency, err = sumSaleRevenue(query)
	if err != nil {
		return nil, err
	}
	err = s.db.WithContext(ctx).Model(&SaleItem{}).
		Joins("JOIN sales ON sales.id = sale_items.sale_id").
		Where("sales.owner_id = ? AND sales.keeper_id = ? AND sales.sold_at >= ? AND sales.sold_at <= ?",
			ownerID, keeperID, rangeValue.from, rangeValue.to).
		Select("COALESCE(SUM(sale_items.quantity), 0)").Scan(&report.UnitsSold).Error
	return report, err
}

func (s *Service) OwnerPerformance(ctx context.Context, actorID uuid.UUID, period string) (*PerformanceReport, error) {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return nil, err
	}
	rangeValue, err := periodRange(period, time.Now())
	if err != nil {
		return nil, err
	}
	report := &PerformanceReport{
		Period: rangeValue.name, From: rangeValue.from, To: rangeValue.to,
		Products: []ProductPerformance{}, Keepers: []KeeperPerformance{}, RevenueByCurrency: []Money{},
	}
	query := s.db.WithContext(ctx).Model(&Sale{}).
		Where("owner_id = ? AND sold_at >= ? AND sold_at <= ?", ownerID, rangeValue.from, rangeValue.to)
	if err := query.Count(&report.Sales).Error; err != nil {
		return nil, err
	}
	report.RevenueByCurrency, err = sumSaleRevenue(query)
	if err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Model(&SaleItem{}).
		Joins("JOIN sales ON sales.id = sale_items.sale_id").
		Where("sales.owner_id = ? AND sales.sold_at >= ? AND sales.sold_at <= ?", ownerID, rangeValue.from, rangeValue.to).
		Select("COALESCE(SUM(sale_items.quantity), 0)").Scan(&report.UnitsSold).Error; err != nil {
		return nil, err
	}
	report.Keepers, err = s.keeperRanking(ctx, ownerID, rangeValue, nil, uuid.Nil)
	if err != nil {
		return nil, err
	}
	report.Products, err = s.productRanking(ctx, ownerID, rangeValue, nil, uuid.Nil, false)
	if err != nil {
		return nil, err
	}
	if len(report.Keepers) > 0 {
		best := report.Keepers[0]
		report.BestKeeper = &best
	}
	if len(report.Products) > 0 {
		best := report.Products[0]
		report.BestProduct = &best
		frequentProducts, err := s.productRanking(ctx, ownerID, rangeValue, nil, uuid.Nil, true)
		if err != nil {
			return nil, err
		}
		if len(frequentProducts) > 0 {
			frequent := frequentProducts[0]
			report.MostFrequentlySoldProduct = &frequent
		}
	}
	return report, nil
}

func (s *Service) LocationProductPerformance(ctx context.Context, actorID, locationID uuid.UUID, locationType LocationType, period string) (*PerformanceReport, error) {
	ownerID, actor, err := s.actorOwnerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if err := s.ownedLocation(ctx, ownerID, locationType, locationID); err != nil {
		return nil, err
	}
	if actor.Role != user.OwnerUserRole {
		var allowed bool
		if locationType == ShopLocation {
			allowed, err = s.CanShop(ctx, actorID, locationID, "sales.read")
		} else {
			allowed, err = s.CanStore(ctx, actorID, locationID, "sales.read")
		}
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, ErrForbidden
		}
	}
	rangeValue, err := periodRange(period, time.Now())
	if err != nil {
		return nil, err
	}
	report := &PerformanceReport{
		Period: rangeValue.name, From: rangeValue.from, To: rangeValue.to,
		Products: []ProductPerformance{}, RevenueByCurrency: []Money{},
	}
	salesQuery := s.db.WithContext(ctx).Model(&Sale{}).
		Where("owner_id = ? AND location_type = ? AND location_id = ? AND sold_at >= ? AND sold_at <= ?",
			ownerID, locationType, locationID, rangeValue.from, rangeValue.to)
	if err := salesQuery.Count(&report.Sales).Error; err != nil {
		return nil, err
	}
	report.RevenueByCurrency, err = sumSaleRevenue(salesQuery)
	if err != nil {
		return nil, err
	}
	if err := s.db.WithContext(ctx).Model(&SaleItem{}).
		Joins("JOIN sales ON sales.id = sale_items.sale_id").
		Where("sales.owner_id = ? AND sales.location_type = ? AND sales.location_id = ? AND sales.sold_at >= ? AND sales.sold_at <= ?",
			ownerID, locationType, locationID, rangeValue.from, rangeValue.to).
		Select("COALESCE(SUM(sale_items.quantity), 0)").Scan(&report.UnitsSold).Error; err != nil {
		return nil, err
	}
	report.Products, err = s.productRanking(ctx, ownerID, rangeValue, &locationType, locationID, false)
	if err != nil {
		return nil, err
	}
	report.Keepers, err = s.keeperRanking(ctx, ownerID, rangeValue, &locationType, locationID)
	if err != nil {
		return nil, err
	}
	if len(report.Products) > 0 {
		best := report.Products[0]
		report.BestProduct = &best
		frequentProducts, err := s.productRanking(ctx, ownerID, rangeValue, &locationType, locationID, true)
		if err != nil {
			return nil, err
		}
		if len(frequentProducts) > 0 {
			frequent := frequentProducts[0]
			report.MostFrequentlySoldProduct = &frequent
		}
	}
	if len(report.Keepers) > 0 {
		best := report.Keepers[0]
		report.BestKeeper = &best
	}
	return report, nil
}

func (s *Service) productRanking(ctx context.Context, ownerID uuid.UUID, period reportPeriod, locationType *LocationType, locationID uuid.UUID, frequent bool) ([]ProductPerformance, error) {
	type aggregate struct {
		ProductID   uuid.UUID `gorm:"column:product_id"`
		ProductName string    `gorm:"column:product_name"`
		Sales       int64     `gorm:"column:sales"`
		UnitsSold   int64     `gorm:"column:units_sold"`
	}
	query := s.db.WithContext(ctx).Table("sale_items").
		Select("sale_items.product_id, MAX(sale_items.product_name) AS product_name, COUNT(DISTINCT sale_items.sale_id) AS sales, SUM(sale_items.quantity) AS units_sold").
		Joins("JOIN sales ON sales.id = sale_items.sale_id").
		Where("sales.owner_id = ? AND sales.sold_at >= ? AND sales.sold_at <= ?", ownerID, period.from, period.to)
	if locationType != nil {
		query = query.Where("sales.location_type = ? AND sales.location_id = ?", *locationType, locationID)
	}
	var aggregates []aggregate
	order := "units_sold DESC, sales DESC, product_name ASC"
	if frequent {
		order = "sales DESC, units_sold DESC, product_name ASC"
	}
	if err := query.Group("sale_items.product_id").
		Order(order).Limit(100).Scan(&aggregates).Error; err != nil {
		return nil, err
	}
	revenueByProduct, err := s.productRevenueByCurrency(ctx, ownerID, period, locationType, locationID)
	if err != nil {
		return nil, err
	}
	result := make([]ProductPerformance, 0, len(aggregates))
	for _, row := range aggregates {
		result = append(result, ProductPerformance{
			ProductID: row.ProductID, ProductName: row.ProductName,
			Sales: row.Sales, UnitsSold: row.UnitsSold,
			RevenueByCurrency: revenueByProduct[row.ProductID],
		})
	}
	return result, nil
}

func (s *Service) productRevenueByCurrency(ctx context.Context, ownerID uuid.UUID, period reportPeriod, locationType *LocationType, locationID uuid.UUID) (map[uuid.UUID][]Money, error) {
	type aggregate struct {
		ProductID uuid.UUID       `gorm:"column:product_id"`
		Currency  CurrencyCode    `gorm:"column:currency"`
		Amount    decimal.Decimal `gorm:"column:amount"`
	}
	query := s.db.WithContext(ctx).Table("sale_items").
		Select("sale_items.product_id, sale_items.line_currency AS currency, SUM(sale_items.line_total_decimal) AS amount").
		Joins("JOIN sales ON sales.id = sale_items.sale_id").
		Where("sales.owner_id = ? AND sales.sold_at >= ? AND sales.sold_at <= ?", ownerID, period.from, period.to)
	if locationType != nil {
		query = query.Where("sales.location_type = ? AND sales.location_id = ?", *locationType, locationID)
	}
	var rows []aggregate
	if err := query.Group("sale_items.product_id, sale_items.line_currency").
		Order("sale_items.product_id, sale_items.line_currency").Scan(&rows).Error; err != nil {
		return nil, err
	}
	result := make(map[uuid.UUID][]Money)
	for _, row := range rows {
		result[row.ProductID] = append(result[row.ProductID], Money{Amount: row.Amount, Currency: row.Currency})
	}
	return result, nil
}

func (s *Service) keeperRanking(ctx context.Context, ownerID uuid.UUID, period reportPeriod, locationType *LocationType, locationID uuid.UUID) ([]KeeperPerformance, error) {
	type aggregate struct {
		KeeperID   uuid.UUID `gorm:"column:keeper_id"`
		KeeperName string    `gorm:"column:keeper_name"`
		Sales      int64     `gorm:"column:sales"`
		UnitsSold  int64     `gorm:"column:units_sold"`
	}
	salesQuery := s.db.WithContext(ctx).Model(&Sale{}).
		Select("keeper_id, COUNT(*) AS sales").
		Where("owner_id = ? AND sold_at >= ? AND sold_at <= ?", ownerID, period.from, period.to)
	itemsQuery := s.db.WithContext(ctx).Table("sale_items").
		Select("sales.keeper_id, SUM(sale_items.quantity) AS units_sold").
		Joins("JOIN sales ON sales.id = sale_items.sale_id").
		Where("sales.owner_id = ? AND sales.sold_at >= ? AND sales.sold_at <= ?", ownerID, period.from, period.to)
	if locationType != nil {
		salesQuery = salesQuery.Where("location_type = ? AND location_id = ?", *locationType, locationID)
		itemsQuery = itemsQuery.Where("sales.location_type = ? AND sales.location_id = ?", *locationType, locationID)
	}
	var aggregates []aggregate
	if err := s.db.WithContext(ctx).Table("(?) AS keeper_sales", salesQuery.Group("keeper_id")).
		Select("keeper_sales.keeper_id, users.full_name AS keeper_name, keeper_sales.sales, COALESCE(keeper_items.units_sold, 0) AS units_sold").
		Joins("JOIN users ON users.id = keeper_sales.keeper_id").
		Joins("LEFT JOIN (?) AS keeper_items ON keeper_items.keeper_id = keeper_sales.keeper_id",
			itemsQuery.Group("sales.keeper_id")).
		Order("keeper_sales.sales DESC, units_sold DESC, users.full_name ASC").Limit(100).Scan(&aggregates).Error; err != nil {
		return nil, err
	}
	revenueByKeeper, err := s.keeperRevenueByCurrency(ctx, ownerID, period, locationType, locationID)
	if err != nil {
		return nil, err
	}
	result := make([]KeeperPerformance, 0, len(aggregates))
	for _, row := range aggregates {
		result = append(result, KeeperPerformance{
			KeeperID: row.KeeperID, KeeperName: row.KeeperName,
			Sales: row.Sales, UnitsSold: row.UnitsSold,
			RevenueByCurrency: revenueByKeeper[row.KeeperID],
		})
	}
	return result, nil
}

func (s *Service) keeperRevenueByCurrency(ctx context.Context, ownerID uuid.UUID, period reportPeriod, locationType *LocationType, locationID uuid.UUID) (map[uuid.UUID][]Money, error) {
	type aggregate struct {
		KeeperID uuid.UUID       `gorm:"column:keeper_id"`
		Currency CurrencyCode    `gorm:"column:currency"`
		Amount   decimal.Decimal `gorm:"column:amount"`
	}
	query := s.db.WithContext(ctx).Model(&Sale{}).
		Select("keeper_id, currency, SUM(total_amount_decimal) AS amount").
		Where("owner_id = ? AND sold_at >= ? AND sold_at <= ?", ownerID, period.from, period.to)
	if locationType != nil {
		query = query.Where("location_type = ? AND location_id = ?", *locationType, locationID)
	}
	var rows []aggregate
	if err := query.Group("keeper_id, currency").Order("keeper_id, currency").Scan(&rows).Error; err != nil {
		return nil, err
	}
	result := make(map[uuid.UUID][]Money)
	for _, row := range rows {
		result[row.KeeperID] = append(result[row.KeeperID], Money{Amount: row.Amount, Currency: row.Currency})
	}
	return result, nil
}

func sumSaleRevenue(query *gorm.DB) ([]Money, error) {
	type aggregate struct {
		Currency CurrencyCode    `gorm:"column:currency"`
		Amount   decimal.Decimal `gorm:"column:amount"`
	}
	var rows []aggregate
	err := query.Select("currency, SUM(total_amount_decimal) AS amount").
		Group("currency").Order("currency").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make([]Money, 0, len(rows))
	for _, row := range rows {
		result = append(result, Money{Amount: row.Amount, Currency: row.Currency})
	}
	return result, nil
}

func (s *Service) TransferAssignment(ctx context.Context, actorID uuid.UUID, input TransferAssignmentInput) error {
	ownerID, err := s.ownerActor(ctx, actorID)
	if err != nil {
		return err
	}
	if input.UserID == uuid.Nil || input.FromLocation == uuid.Nil || input.ToLocation == uuid.Nil ||
		input.FromType == input.ToType && input.FromLocation == input.ToLocation ||
		!validLocationType(input.FromType) || !validLocationType(input.ToType) {
		return ErrInvalid
	}
	if err := s.userBelongsToTenant(ctx, ownerID, input.UserID); err != nil {
		return err
	}
	if err := s.ownedLocation(ctx, ownerID, input.FromType, input.FromLocation); err != nil {
		return err
	}
	if err := s.ownedLocation(ctx, ownerID, input.ToType, input.ToLocation); err != nil {
		return err
	}
	targetRole := input.ToRole
	if targetRole == "" {
		targetRole = defaultKeeperRole(input.ToType)
	}
	if !validLocationRole(input.ToType, targetRole) {
		return ErrInvalid
	}
	now := time.Now().UTC()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target user.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", input.UserID, ownerID, true).First(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if err := lockOwnedLocation(tx, ownerID, input.FromType, input.FromLocation); err != nil {
			return err
		}
		if err := lockOwnedLocation(tx, ownerID, input.ToType, input.ToLocation); err != nil {
			return err
		}
		fromRole, err := expectedStaffRole(tx, input.FromType, input.FromLocation, input.UserID)
		if err != nil {
			return err
		}
		fromQuery := tx.Where("user_id = ?", input.UserID)
		if input.FromType == ShopLocation {
			fromQuery = fromQuery.Where("shop_id = ?", input.FromLocation).Delete(&ShopRoleAssignment{})
		} else {
			fromQuery = fromQuery.Where("store_id = ?", input.FromLocation).Delete(&StoreRoleAssignment{})
		}
		if fromQuery.Error != nil {
			return fromQuery.Error
		}
		if fromQuery.RowsAffected == 0 {
			return ErrNotFound
		}
		assignmentID := uuid.New()
		if input.ToType == ShopLocation {
			assignment := ShopRoleAssignment{
				ID: assignmentID, ShopID: input.ToLocation, UserID: input.UserID,
				Role: targetRole, AssignedBy: actorID, AssignedAt: now,
			}
			err = tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "shop_id"}, {Name: "user_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"role", "assigned_by", "assigned_at"}),
			}).Create(&assignment).Error
		} else {
			assignment := StoreRoleAssignment{
				ID: assignmentID, StoreID: input.ToLocation, UserID: input.UserID,
				Role: targetRole, AssignedBy: actorID, AssignedAt: now,
			}
			err = tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "store_id"}, {Name: "user_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"role", "assigned_by", "assigned_at"}),
			}).Create(&assignment).Error
		}
		if err != nil {
			return err
		}
		transfer := KeeperTransfer{
			ID: uuid.New(), OwnerID: ownerID, UserID: input.UserID,
			FromType: input.FromType, FromLocationID: input.FromLocation,
			ToType: input.ToType, ToLocationID: input.ToLocation,
			FromRole: fromRole, ToRole: targetRole, TransferredBy: actorID, TransferredAt: now,
		}
		if err := tx.Create(&transfer).Error; err != nil {
			return err
		}
		if err := tx.Where("owner_id = ? AND user_id = ? AND location_type = ? AND location_id = ?",
			ownerID, input.UserID, input.FromType, input.FromLocation).Delete(&ProductPricePermission{}).Error; err != nil {
			return err
		}
		return tx.Model(&PriceChangeRequest{}).
			Where("owner_id = ? AND requested_by = ? AND location_type = ? AND location_id = ? AND status = ?",
				ownerID, input.UserID, input.FromType, input.FromLocation, PriceRequestPending).
			Updates(map[string]any{
				"status": PriceRequestRejected, "reviewed_by": actorID, "reviewed_at": now,
				"review_note": "requester transferred out of location",
			}).Error
	})
}

func validLocationType(value LocationType) bool {
	return value == ShopLocation || value == StoreLocation
}

func defaultKeeperRole(locationType LocationType) user.UserRole {
	if locationType == ShopLocation {
		return user.ShopKeeperUserRole
	}
	return user.StoreKeeperUserRole
}

func validLocationRole(locationType LocationType, role user.UserRole) bool {
	if role == user.ManagerUserRole {
		return true
	}
	return role == defaultKeeperRole(locationType)
}

func hasLocationPermissionTx(tx *gorm.DB, userID, locationID uuid.UUID, locationType LocationType, permission string) (bool, error) {
	var role user.UserRole
	if locationType == ShopLocation {
		var assignment ShopRoleAssignment
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("shop_id = ? AND user_id = ?", locationID, userID).First(&assignment).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		role = assignment.Role
		var count int64
		err = tx.Model(&ShopRolePermission{}).
			Where("shop_id = ? AND role = ? AND name = ?", locationID, role, permission).
			Count(&count).Error
		return count > 0, err
	}
	if locationType == StoreLocation {
		var assignment StoreRoleAssignment
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("store_id = ? AND user_id = ?", locationID, userID).First(&assignment).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		role = assignment.Role
		var count int64
		err = tx.Model(&StoreRolePermission{}).
			Where("store_id = ? AND role = ? AND name = ?", locationID, role, permission).
			Count(&count).Error
		return count > 0, err
	}
	return false, ErrInvalid
}

func lockOwnedLocation(tx *gorm.DB, ownerID uuid.UUID, locationType LocationType, locationID uuid.UUID) error {
	if locationType == ShopLocation {
		var shop Shop
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND status = ?", locationID, ownerID, LocationStatusActive).
			First(&shop).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	if locationType == StoreLocation {
		var store Store
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", locationID, ownerID, true).
			First(&store).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	return ErrInvalid
}

func expectedStaffRole(db *gorm.DB, locationType LocationType, locationID, targetID uuid.UUID) (user.UserRole, error) {
	var role user.UserRole
	var err error
	if locationType == ShopLocation {
		var assignment ShopRoleAssignment
		err = db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("shop_id = ? AND user_id = ?", locationID, targetID).First(&assignment).Error
		role = assignment.Role
	} else {
		var assignment StoreRoleAssignment
		err = db.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("store_id = ? AND user_id = ?", locationID, targetID).First(&assignment).Error
		role = assignment.Role
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if !validLocationRole(locationType, role) {
		return "", fmt.Errorf("%w: unexpected source assignment role", ErrInvalid)
	}
	return role, nil
}

func priceOld(current ProductPrice, err error) *Money {
	if err != nil {
		return nil
	}
	return &Money{Amount: current.Amount, Currency: current.Currency}
}

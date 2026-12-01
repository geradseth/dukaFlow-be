package management

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/geradseth/dukaFlow/uaa/user"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type LocationType string

const (
	ShopLocation  LocationType = "shop"
	StoreLocation LocationType = "store"
)

type CurrencyCode string

type Money struct {
	Amount   decimal.Decimal `json:"amount"`
	Currency CurrencyCode    `json:"currency"`
}

func (m Money) MarshalJSON() ([]byte, error) {
	amount := json.RawMessage(m.Amount.String())
	return json.Marshal(struct {
		Amount   json.RawMessage `json:"amount"`
		Currency CurrencyCode    `json:"currency"`
	}{Amount: amount, Currency: m.Currency})
}

func (m *Money) UnmarshalJSON(data []byte) error {
	var value struct {
		Amount   json.RawMessage `json:"amount"`
		Currency CurrencyCode    `json:"currency"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if len(value.Amount) == 0 || string(value.Amount) == "null" {
		return errors.New("money amount is required")
	}
	if value.Amount[0] == '"' {
		return errors.New("money amount must be a JSON number")
	}
	amount, err := decimal.NewFromString(string(value.Amount))
	if err != nil {
		return fmt.Errorf("invalid money amount: %w", err)
	}
	m.Amount = amount
	m.Currency = CurrencyCode(strings.ToUpper(strings.TrimSpace(string(value.Currency))))
	return nil
}

type ProductStatus string

const (
	ProductDraft    ProductStatus = "draft"
	ProductActive   ProductStatus = "active"
	ProductArchived ProductStatus = "archived"
)

type ProductType string

const (
	ProductPhysical ProductType = "physical"
	ProductDigital  ProductType = "digital"
	ProductService  ProductType = "service"
)

type LocalizedText map[string]string

type ProductIdentifier struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type ProductImage struct {
	URL        string            `json:"url"`
	AltText    LocalizedText     `json:"altText,omitempty"`
	SortOrder  int               `json:"sortOrder"`
	Renditions map[string]string `json:"renditions,omitempty"`
}

type ProductAttribute struct {
	Code       string        `json:"code"`
	Name       LocalizedText `json:"name"`
	Value      any           `json:"value"`
	Filterable bool          `json:"filterable,omitempty"`
}

type Inventory struct {
	QuantityOnHand      int64            `json:"quantityOnHand"`
	QuantityReserved    int64            `json:"quantityReserved"`
	TrackQuantity       bool             `json:"trackQuantity"`
	AllowBackorder      bool             `json:"allowBackorder"`
	LowStockThreshold   *int64           `json:"lowStockThreshold,omitempty"`
	WarehouseQuantities map[string]int64 `json:"warehouseQuantities,omitempty"`
}

type TaxConfiguration struct {
	Taxable       bool     `json:"taxable"`
	TaxCategoryID string   `json:"taxCategoryId,omitempty"`
	Rate          *float64 `json:"rate,omitempty"`
}

type ShippingConfiguration struct {
	RequiresShipping bool               `json:"requiresShipping"`
	Weight           *ProductWeight     `json:"weight,omitempty"`
	Dimensions       *ProductDimensions `json:"dimensions,omitempty"`
}

type ProductWeight struct {
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

type ProductDimensions struct {
	Length float64 `json:"length"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Unit   string  `json:"unit"`
}

type PartialPaymentConfiguration struct {
	Enabled     bool   `json:"enabled"`
	Fulfillment string `json:"fulfillment"`
}

type ProductSEO struct {
	Title        LocalizedText `json:"title,omitempty"`
	Description  LocalizedText `json:"description,omitempty"`
	CanonicalURL string        `json:"canonicalUrl,omitempty"`
}

type ProductAudit struct {
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	CreatedBy *uuid.UUID `json:"createdBy,omitempty"`
	UpdatedBy *uuid.UUID `json:"updatedBy,omitempty"`
	Version   uint64     `json:"version,omitempty"`
}

type Product struct {
	ID                      uuid.UUID                   `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID                 uuid.UUID                   `gorm:"type:uuid;not null;uniqueIndex:idx_product_owner_sku" json:"ownerId"`
	LegacyName              string                      `gorm:"column:name;type:varchar(150);not null" json:"-"`
	SKU                     string                      `gorm:"type:varchar(100);not null;uniqueIndex:idx_product_owner_sku" json:"sku"`
	Slug                    string                      `gorm:"type:varchar(180);not null;default:''" json:"slug"`
	Name                    LocalizedText               `gorm:"column:localized_name;serializer:json;type:json" json:"name"`
	LegacyDescription       string                      `gorm:"column:description;type:text" json:"-"`
	Description             LocalizedText               `gorm:"column:localized_description;serializer:json;type:json" json:"description,omitempty"`
	ShortDescription        LocalizedText               `gorm:"serializer:json;type:json" json:"shortDescription,omitempty"`
	Status                  ProductStatus               `gorm:"type:varchar(20);not null;default:'draft';index" json:"status"`
	Type                    ProductType                 `gorm:"type:varchar(20);not null;default:'physical'" json:"type"`
	PriceAmount             decimal.Decimal             `gorm:"column:price_amount;type:decimal(24,8);not null;default:0" json:"-"`
	PriceCurrency           CurrencyCode                `gorm:"column:price_currency;type:char(3);not null;default:'TZS'" json:"-"`
	Price                   Money                       `gorm:"-" json:"price"`
	LocationPrice           *Money                      `gorm:"-" json:"locationPrice,omitempty"`
	EffectivePrice          *Money                      `gorm:"-" json:"effectivePrice,omitempty"`
	CompareAtAmount         *decimal.Decimal            `gorm:"column:compare_at_amount;type:decimal(24,8)" json:"-"`
	CompareAtCurrency       *CurrencyCode               `gorm:"column:compare_at_currency;type:char(3)" json:"-"`
	CompareAtPrice          *Money                      `gorm:"-" json:"compareAtPrice,omitempty"`
	DiscountMinimumQuantity *int64                      `json:"discountMinimumQuantity,omitempty"`
	PartialPayment          PartialPaymentConfiguration `gorm:"serializer:json;type:json" json:"partialPayment"`
	Identifiers             []ProductIdentifier         `gorm:"serializer:json;type:json" json:"identifiers,omitempty"`
	CategoryIDs             []string                    `gorm:"serializer:json;type:json" json:"categoryIds"`
	BrandID                 string                      `json:"brandId,omitempty"`
	Tags                    []string                    `gorm:"serializer:json;type:json" json:"tags"`
	Images                  []ProductImage              `gorm:"serializer:json;type:json" json:"images"`
	Attributes              []ProductAttribute          `gorm:"serializer:json;type:json" json:"attributes"`
	Variants                []ProductVariant            `gorm:"foreignKey:ProductID" json:"variants"`
	Inventory               Inventory                   `gorm:"serializer:json;type:json" json:"inventory"`
	Tax                     TaxConfiguration            `gorm:"serializer:json;type:json" json:"tax"`
	Shipping                ShippingConfiguration       `gorm:"serializer:json;type:json" json:"shipping"`
	SEO                     *ProductSEO                 `gorm:"serializer:json;type:json" json:"seo,omitempty"`
	PublishedAt             *time.Time                  `json:"publishedAt,omitempty"`
	Metadata                map[string]any              `gorm:"serializer:json;type:json" json:"metadata,omitempty"`
	CreatedByID             *uuid.UUID                  `gorm:"type:uuid" json:"-"`
	UpdatedByID             *uuid.UUID                  `gorm:"type:uuid" json:"-"`
	Version                 uint64                      `gorm:"not null;default:1" json:"-"`
	Audit                   ProductAudit                `gorm:"-" json:"audit"`
	Active                  bool                        `gorm:"not null;default:true" json:"-"`
	CreatedAt               time.Time                   `json:"-"`
	UpdatedAt               time.Time                   `json:"-"`
	DeletedAt               gorm.DeletedAt              `gorm:"index" json:"-"`
}

type ProductVariant struct {
	ID                uuid.UUID           `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID           uuid.UUID           `gorm:"type:uuid;not null;uniqueIndex:idx_owner_variant_sku" json:"-"`
	ProductID         uuid.UUID           `gorm:"type:uuid;not null;index" json:"-"`
	SKU               string              `gorm:"type:varchar(100);not null;uniqueIndex:idx_owner_variant_sku" json:"sku"`
	Name              LocalizedText       `gorm:"serializer:json;type:json" json:"name,omitempty"`
	Options           map[string]string   `gorm:"serializer:json;type:json" json:"options"`
	PriceAmount       decimal.Decimal     `gorm:"column:price_amount;type:decimal(24,8);not null" json:"-"`
	PriceCurrency     CurrencyCode        `gorm:"column:price_currency;type:char(3);not null" json:"-"`
	Price             Money               `gorm:"-" json:"price"`
	CompareAtAmount   *decimal.Decimal    `gorm:"column:compare_at_amount;type:decimal(24,8)" json:"-"`
	CompareAtCurrency *CurrencyCode       `gorm:"column:compare_at_currency;type:char(3)" json:"-"`
	CompareAtPrice    *Money              `gorm:"-" json:"compareAtPrice,omitempty"`
	Identifiers       []ProductIdentifier `gorm:"serializer:json;type:json" json:"identifiers,omitempty"`
	Inventory         Inventory           `gorm:"serializer:json;type:json;not null" json:"inventory"`
	ImageURL          string              `json:"imageUrl,omitempty"`
	Active            bool                `gorm:"not null;default:true" json:"active"`
	Metadata          map[string]any      `gorm:"serializer:json;type:json" json:"metadata,omitempty"`
	CreatedAt         time.Time           `json:"-"`
	UpdatedAt         time.Time           `json:"-"`
}

type ProductPrice struct {
	ID           uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID      uuid.UUID       `gorm:"type:uuid;not null;index" json:"ownerId"`
	ProductID    uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:idx_location_product_price" json:"productId"`
	LocationType LocationType    `gorm:"type:varchar(20);not null;uniqueIndex:idx_location_product_price" json:"locationType"`
	LocationID   uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:idx_location_product_price" json:"locationId"`
	LegacyPrice  float64         `gorm:"column:price;type:decimal(12,2);not null;default:0" json:"-"`
	Amount       decimal.Decimal `gorm:"type:decimal(24,8);not null;default:0" json:"-"`
	Currency     CurrencyCode    `gorm:"type:char(3);not null;default:'TZS'" json:"-"`
	Price        Money           `gorm:"-" json:"price"`
	UpdatedBy    uuid.UUID       `gorm:"type:uuid;not null" json:"updatedBy"`
	UpdatedAt    time.Time       `json:"updatedAt"`
}

type ProductPricePermission struct {
	ID           uuid.UUID    `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID      uuid.UUID    `gorm:"type:uuid;not null;index" json:"ownerId"`
	ProductID    uuid.UUID    `gorm:"type:uuid;not null;uniqueIndex:idx_price_permission" json:"productId"`
	LocationType LocationType `gorm:"type:varchar(20);not null;uniqueIndex:idx_price_permission" json:"locationType"`
	LocationID   uuid.UUID    `gorm:"type:uuid;not null;uniqueIndex:idx_price_permission" json:"locationId"`
	UserID       uuid.UUID    `gorm:"type:uuid;not null;uniqueIndex:idx_price_permission" json:"userId"`
	GrantedBy    uuid.UUID    `gorm:"type:uuid;not null" json:"grantedBy"`
	GrantedAt    time.Time    `json:"grantedAt"`
}

type PriceChangeRequest struct {
	ID                  uuid.UUID        `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID             uuid.UUID        `gorm:"type:uuid;not null;index" json:"ownerId"`
	ProductID           uuid.UUID        `gorm:"type:uuid;not null;index" json:"productId"`
	LocationType        LocationType     `gorm:"type:varchar(20);not null;index" json:"locationType"`
	LocationID          uuid.UUID        `gorm:"type:uuid;not null;index" json:"locationId"`
	RequestedBy         uuid.UUID        `gorm:"type:uuid;not null;index" json:"requestedBy"`
	LegacyCurrentPrice  *float64         `gorm:"column:current_price;type:decimal(12,2)" json:"-"`
	CurrentAmount       *decimal.Decimal `gorm:"column:current_amount;type:decimal(24,8)" json:"-"`
	CurrentCurrency     *CurrencyCode    `gorm:"column:current_currency;type:char(3)" json:"-"`
	CurrentPrice        *Money           `gorm:"-" json:"currentPrice,omitempty"`
	LegacyProposedPrice float64          `gorm:"column:proposed_price;type:decimal(12,2);not null;default:0" json:"-"`
	ProposedAmount      decimal.Decimal  `gorm:"column:proposed_amount;type:decimal(24,8);not null;default:0" json:"-"`
	ProposedCurrency    CurrencyCode     `gorm:"column:proposed_currency;type:char(3);not null;default:'TZS'" json:"-"`
	ProposedPrice       Money            `gorm:"-" json:"proposedPrice"`
	Status              string           `gorm:"type:varchar(20);not null;default:'pending';index" json:"status"`
	ReviewedBy          *uuid.UUID       `gorm:"type:uuid" json:"reviewedBy,omitempty"`
	ReviewedAt          *time.Time       `json:"reviewedAt,omitempty"`
	ReviewNote          string           `gorm:"type:varchar(500)" json:"reviewNote,omitempty"`
	CreatedAt           time.Time        `json:"createdAt"`
}

type ProductPriceHistory struct {
	ID             uuid.UUID        `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID        uuid.UUID        `gorm:"type:uuid;not null;index" json:"ownerId"`
	ProductID      uuid.UUID        `gorm:"type:uuid;not null;index" json:"productId"`
	LocationType   LocationType     `gorm:"type:varchar(20);not null;index" json:"locationType"`
	LocationID     uuid.UUID        `gorm:"type:uuid;not null;index" json:"locationId"`
	LegacyOldPrice *float64         `gorm:"column:old_price;type:decimal(12,2)" json:"-"`
	OldAmount      *decimal.Decimal `gorm:"column:old_amount;type:decimal(24,8)" json:"-"`
	OldCurrency    *CurrencyCode    `gorm:"column:old_currency;type:char(3)" json:"-"`
	OldPrice       *Money           `gorm:"-" json:"oldPrice,omitempty"`
	LegacyNewPrice float64          `gorm:"column:new_price;type:decimal(12,2);not null;default:0" json:"-"`
	NewAmount      decimal.Decimal  `gorm:"column:new_amount;type:decimal(24,8);not null;default:0" json:"-"`
	NewCurrency    CurrencyCode     `gorm:"column:new_currency;type:char(3);not null;default:'TZS'" json:"-"`
	NewPrice       Money            `gorm:"-" json:"newPrice"`
	ChangedBy      uuid.UUID        `gorm:"type:uuid;not null" json:"changedBy"`
	ApprovedBy     *uuid.UUID       `gorm:"type:uuid" json:"approvedBy,omitempty"`
	ChangedAt      time.Time        `json:"changedAt"`
}

type Sale struct {
	ID           uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID      uuid.UUID       `gorm:"type:uuid;not null;index" json:"ownerId"`
	LocationType LocationType    `gorm:"type:varchar(20);not null;index" json:"locationType"`
	LocationID   uuid.UUID       `gorm:"type:uuid;not null;index" json:"locationId"`
	KeeperID     uuid.UUID       `gorm:"type:uuid;not null;index" json:"keeperId"`
	LegacyTotal  float64         `gorm:"column:total_amount;type:decimal(12,2);not null;default:0" json:"-"`
	TotalAmount  decimal.Decimal `gorm:"column:total_amount_decimal;type:decimal(24,8);not null;default:0" json:"-"`
	Currency     CurrencyCode    `gorm:"type:char(3);not null;default:'TZS'" json:"currency"`
	Total        Money           `gorm:"-" json:"totalAmount"`
	SoldAt       time.Time       `gorm:"not null;index" json:"soldAt"`
	Items        []SaleItem      `gorm:"foreignKey:SaleID" json:"items,omitempty"`
}

type SaleItem struct {
	ID              uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	SaleID          uuid.UUID       `gorm:"type:uuid;not null;index" json:"saleId"`
	ProductID       uuid.UUID       `gorm:"type:uuid;not null;index" json:"productId"`
	VariantID       *uuid.UUID      `gorm:"type:uuid;index" json:"variantId,omitempty"`
	ProductName     string          `gorm:"type:varchar(150);not null" json:"productName"`
	VariantName     string          `gorm:"type:varchar(150)" json:"variantName,omitempty"`
	Quantity        int64           `gorm:"not null" json:"quantity"`
	LegacyUnitPrice float64         `gorm:"column:unit_price;type:decimal(12,2);not null;default:0" json:"-"`
	UnitPriceAmount decimal.Decimal `gorm:"column:unit_price_decimal;type:decimal(24,8);not null;default:0" json:"-"`
	UnitCurrency    CurrencyCode    `gorm:"column:unit_currency;type:char(3);not null;default:'TZS'" json:"-"`
	UnitPrice       Money           `gorm:"-" json:"unitPrice"`
	LegacyLineTotal float64         `gorm:"column:line_total;type:decimal(12,2);not null;default:0" json:"-"`
	LineTotalAmount decimal.Decimal `gorm:"column:line_total_decimal;type:decimal(24,8);not null;default:0" json:"-"`
	LineCurrency    CurrencyCode    `gorm:"column:line_currency;type:char(3);not null;default:'TZS'" json:"-"`
	LineTotal       Money           `gorm:"-" json:"lineTotal"`
}

type KeeperTransfer struct {
	ID             uuid.UUID     `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID        uuid.UUID     `gorm:"type:uuid;not null;index" json:"ownerId"`
	UserID         uuid.UUID     `gorm:"type:uuid;not null;index" json:"userId"`
	FromType       LocationType  `gorm:"type:varchar(20);not null" json:"fromType"`
	FromLocationID uuid.UUID     `gorm:"type:uuid;not null" json:"fromLocationId"`
	ToType         LocationType  `gorm:"type:varchar(20);not null" json:"toType"`
	ToLocationID   uuid.UUID     `gorm:"type:uuid;not null" json:"toLocationId"`
	FromRole       user.UserRole `gorm:"type:varchar(50);not null" json:"fromRole"`
	ToRole         user.UserRole `gorm:"type:varchar(50);not null" json:"toRole"`
	TransferredBy  uuid.UUID     `gorm:"type:uuid;not null" json:"transferredBy"`
	TransferredAt  time.Time     `json:"transferredAt"`
}

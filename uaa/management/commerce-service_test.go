package management

import (
	"encoding/json"
	"errors"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/geradseth/dukaFlow/uaa/user"
	"github.com/shopspring/decimal"
	"gorm.io/gorm/schema"
)

func TestMoneyJSONPreservesDecimalAndUsesNumericAmount(t *testing.T) {
	input := Money{Amount: decimal.RequireFromString("123456789012.34000001"), Currency: "USD"}
	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal money: %v", err)
	}
	const want = `{"amount":123456789012.34000001,"currency":"USD"}`
	if string(encoded) != want {
		t.Fatalf("money JSON = %s, want %s", encoded, want)
	}
	var decoded Money
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal money: %v", err)
	}
	if !decoded.Amount.Equal(input.Amount) || decoded.Currency != input.Currency {
		t.Fatalf("money round trip = %+v, want %+v", decoded, input)
	}
	if err := json.Unmarshal([]byte(`{"amount":"12.50","currency":"USD"}`), &decoded); err == nil {
		t.Fatal("quoted money amount was accepted")
	}
}

func TestCatalogProductValidationChecksCurrencyAndVariantPrice(t *testing.T) {
	product := Product{
		SKU: "sku-1", Slug: "product-one", Name: LocalizedText{"en": "Product one"},
		Status: ProductDraft, Type: ProductPhysical, PriceCurrency: "TZS",
		PartialPayment: PartialPaymentConfiguration{Fulfillment: "after_paid_in_full"},
	}
	if err := validateProduct(&product); err != nil {
		t.Fatalf("valid product rejected: %v", err)
	}
	product.PriceAmount = decimal.RequireFromString("1.000000001")
	if err := validateProduct(&product); err == nil {
		t.Fatal("amount with more than eight decimal places was accepted")
	}
	product.PriceAmount = decimal.NewFromInt(0)
	product.Variants = []ProductVariant{{
		SKU: "variant-1", Price: Money{Amount: decimal.NewFromInt(10), Currency: "USD"},
		Options: map[string]string{"size": "M"},
	}}
	if err := validateProduct(&product); err == nil {
		t.Fatal("variant using a different currency was accepted")
	}
}

func TestValidMoneyRequiresISO4217Currency(t *testing.T) {
	if !validMoney(Money{Amount: decimal.NewFromInt(1), Currency: "TZS"}, false) {
		t.Fatal("valid TZS money was rejected")
	}
	if validMoney(Money{Amount: decimal.NewFromInt(1), Currency: "ABC"}, false) {
		t.Fatal("unknown currency code was accepted")
	}
	if !validMoney(normalizedMoney(Money{Amount: decimal.NewFromInt(1), Currency: "usd"}), false) {
		t.Fatal("lowercase valid currency was not normalized")
	}
}

func TestTrackedInventoryRejectsOversellAndAllowsBackorder(t *testing.T) {
	inventory := Inventory{TrackQuantity: true, QuantityOnHand: 5, QuantityReserved: 2}
	if err := consumeInventory(&inventory, 4); !errors.Is(err, ErrConflict) {
		t.Fatalf("oversell error = %v, want ErrConflict", err)
	}
	inventory.AllowBackorder = true
	if err := consumeInventory(&inventory, 4); err != nil {
		t.Fatalf("backorder rejected: %v", err)
	}
	if inventory.QuantityOnHand != 2 {
		t.Fatalf("quantity on hand = %d, want 2 (reserved stock is not consumed)", inventory.QuantityOnHand)
	}
}

func TestCatalogGORMFieldsKeepLegacyAndMoneyColumnsSeparate(t *testing.T) {
	parsed, err := schema.Parse(&Product{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("parse product schema: %v", err)
	}
	for field, column := range map[string]string{
		"LegacyName":  "name",
		"Name":        "localized_name",
		"PriceAmount": "price_amount",
		"Price":       "",
	} {
		if got := parsed.LookUpField(field).DBName; got != column {
			t.Errorf("%s DB column = %q, want %q", field, got, column)
		}
	}
	if parsed.LookIndex("idx_product_owner_sku") == nil {
		t.Fatal("product owner/SKU unique index is missing")
	}
}

func TestValidPriceRequiresPositiveTwoDecimalAmount(t *testing.T) {
	tests := []struct {
		name  string
		price float64
		valid bool
	}{
		{name: "integer", price: 12, valid: true},
		{name: "two decimals", price: 12.35, valid: true},
		{name: "zero", price: 0},
		{name: "negative", price: -2},
		{name: "fractional cent", price: 1.001},
		{name: "not a number", price: math.NaN()},
		{name: "infinite", price: math.Inf(1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := validPrice(test.price); got != test.valid {
				t.Fatalf("validPrice(%v) = %v, want %v", test.price, got, test.valid)
			}
		})
	}
}

func TestPeriodRangeUsesInclusiveUTCCalendarDays(t *testing.T) {
	now := time.Date(2026, time.March, 31, 14, 30, 0, 0, time.FixedZone("local", 3*60*60))
	tests := []struct {
		period string
		days   int
		name   string
	}{
		{period: "today", days: 1, name: "today"},
		{period: "3days", days: 3, name: "3days"},
		{period: "week", days: 7, name: "week"},
		{period: "month", days: 30, name: "month"},
		{period: "90days", days: 90, name: "90days"},
	}
	for _, test := range tests {
		t.Run(test.period, func(t *testing.T) {
			got, err := periodRange(test.period, now)
			if err != nil {
				t.Fatalf("periodRange: %v", err)
			}
			wantEnd := now.UTC()
			wantStart := time.Date(wantEnd.Year(), wantEnd.Month(), wantEnd.Day(), 0, 0, 0, 0, time.UTC).
				AddDate(0, 0, -(test.days - 1))
			if got.name != test.name || !got.from.Equal(wantStart) || !got.to.Equal(wantEnd) {
				t.Fatalf("periodRange = %+v, want [%s, %s]", got, wantStart, wantEnd)
			}
		})
	}
}

func TestPeriodRangeRejectsUnknownWindow(t *testing.T) {
	if _, err := periodRange("forever", time.Now()); !errors.Is(err, ErrInvalid) {
		t.Fatalf("periodRange error = %v, want ErrInvalid", err)
	}
}

func TestLocationRolesMatchKeeperType(t *testing.T) {
	tests := []struct {
		location LocationType
		role     user.UserRole
		valid    bool
	}{
		{location: ShopLocation, role: user.ShopKeeperUserRole, valid: true},
		{location: ShopLocation, role: user.ManagerUserRole, valid: true},
		{location: ShopLocation, role: user.StoreKeeperUserRole},
		{location: StoreLocation, role: user.StoreKeeperUserRole, valid: true},
		{location: StoreLocation, role: user.ManagerUserRole, valid: true},
		{location: StoreLocation, role: user.ShopKeeperUserRole},
	}
	for _, test := range tests {
		if got := validLocationRole(test.location, test.role); got != test.valid {
			t.Errorf("validLocationRole(%q, %q) = %v, want %v", test.location, test.role, got, test.valid)
		}
	}
}

func TestOwnerSeedIncludesCommercePermissions(t *testing.T) {
	for _, name := range []string{
		"products.price.update",
		"products.price.approve",
		"keepers.performance.read",
		"keepers.transfer",
		"reports.read",
		"sales.read",
	} {
		if _, ok := seedOwnerPermissionNames[name]; !ok {
			t.Errorf("owner permissions do not include %q", name)
		}
	}
}

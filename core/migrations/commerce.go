package migrations

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/geradseth/dukaFlow/uaa/management"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func migrateCommerceCatalog(db *gorm.DB) error {
	var products []management.Product
	if err := db.Unscoped().Where("localized_name IS NULL").Find(&products).Error; err != nil {
		return err
	}
	for i := range products {
		product := &products[i]
		if len(product.Name) != 0 {
			continue
		}
		name := strings.TrimSpace(product.LegacyName)
		if name == "" {
			continue
		}
		product.Name = management.LocalizedText{"und": name}
		if description := strings.TrimSpace(product.LegacyDescription); description != "" {
			product.Description = management.LocalizedText{"und": description}
		}
		product.Slug = legacySlug(product.SKU)
		if product.Slug == "" {
			product.Slug = legacySlug(name)
		}
		product.Status = management.ProductDraft
		if product.Active {
			product.Status = management.ProductActive
		}
		if product.PriceCurrency == "" {
			product.PriceCurrency = "TZS"
		}
		if err := db.Unscoped().Model(product).
			Select("Name", "Description", "Slug", "Status", "PriceCurrency").
			Updates(product).Error; err != nil {
			return err
		}
	}
	if !db.Migrator().HasIndex(&productSlugIndex{}, "idx_product_owner_slug") {
		if err := ensureUniqueProductSlugs(db); err != nil {
			return err
		}
		if err := db.Migrator().CreateIndex(&productSlugIndex{}, "idx_product_owner_slug"); err != nil {
			return err
		}
	}

	if err := db.Model(&management.ProductPrice{}).
		Where("amount = 0 AND price <> 0").
		UpdateColumn("amount", gorm.Expr("price")).Error; err != nil {
		return err
	}
	if err := db.Model(&management.PriceChangeRequest{}).
		Where("proposed_amount = 0 AND proposed_price <> 0").
		UpdateColumn("proposed_amount", gorm.Expr("proposed_price")).Error; err != nil {
		return err
	}
	if err := db.Model(&management.PriceChangeRequest{}).
		Where("current_amount IS NULL AND current_price IS NOT NULL").
		UpdateColumns(map[string]any{
			"current_amount":   gorm.Expr("current_price"),
			"current_currency": "TZS",
		}).Error; err != nil {
		return err
	}
	if err := db.Model(&management.ProductPriceHistory{}).
		Where("new_amount = 0 AND new_price <> 0").
		UpdateColumn("new_amount", gorm.Expr("new_price")).Error; err != nil {
		return err
	}
	if err := db.Model(&management.ProductPriceHistory{}).
		Where("old_amount IS NULL AND old_price IS NOT NULL").
		UpdateColumns(map[string]any{
			"old_amount":   gorm.Expr("old_price"),
			"old_currency": "TZS",
		}).Error; err != nil {
		return err
	}
	if err := db.Model(&management.Sale{}).
		Where("total_amount_decimal = 0 AND total_amount <> 0").
		UpdateColumn("total_amount_decimal", gorm.Expr("total_amount")).Error; err != nil {
		return err
	}
	if err := db.Model(&management.SaleItem{}).
		Where("unit_price_decimal = 0 AND unit_price <> 0").
		UpdateColumn("unit_price_decimal", gorm.Expr("unit_price")).Error; err != nil {
		return err
	}
	if err := db.Model(&management.SaleItem{}).
		Where("line_total_decimal = 0 AND line_total <> 0").
		UpdateColumn("line_total_decimal", gorm.Expr("line_total")).Error; err != nil {
		return err
	}
	return nil
}

type productSlugIndex struct {
	OwnerID uuid.UUID `gorm:"column:owner_id;uniqueIndex:idx_product_owner_slug"`
	Slug    string    `gorm:"column:slug;uniqueIndex:idx_product_owner_slug"`
}

func (productSlugIndex) TableName() string {
	return "products"
}

func ensureUniqueProductSlugs(db *gorm.DB) error {
	var products []management.Product
	if err := db.Unscoped().Order("owner_id ASC, created_at ASC, id ASC").Find(&products).Error; err != nil {
		return err
	}
	used := make(map[string]struct{}, len(products))
	for i := range products {
		product := &products[i]
		slug := legacySlug(product.Slug)
		if slug == "" {
			slug = legacySlug(product.SKU)
		}
		if slug == "" {
			slug = "product-" + strings.ReplaceAll(product.ID.String(), "-", "")[:8]
		}
		base := slug
		candidate := base
		for suffix := 2; ; suffix++ {
			key := product.OwnerID.String() + "\x00" + candidate
			if _, exists := used[key]; !exists {
				used[key] = struct{}{}
				break
			}
			tail := fmt.Sprintf("-%d", suffix)
			candidate = truncateRunes(base, 180-len(tail)) + tail
		}
		if product.Slug != candidate {
			if err := db.Unscoped().Model(product).Update("Slug", candidate).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func truncateRunes(value string, length int) string {
	runes := []rune(value)
	if len(runes) <= length {
		return value
	}
	return string(runes[:length])
}

func legacySlug(value string) string {
	var slug strings.Builder
	lastHyphen := false
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			slug.WriteRune(r)
			lastHyphen = false
		} else if slug.Len() > 0 && !lastHyphen {
			slug.WriteByte('-')
			lastHyphen = true
		}
	}
	return strings.Trim(slug.String(), "-")
}

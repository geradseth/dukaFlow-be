package management

import (
	"context"
	"errors"
	"fmt"
	"strings"

	sharedmodel "github.com/geradseth/dukaFlow/core/shared-model"
	"github.com/geradseth/dukaFlow/uaa/user"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const SeedAdminEmail = "mteuletech@ilundo.com"

var seedPermissionNames = []string{
	"users.read",
	"users.create",
	"users.update",
	"users.deactivate",
	"users.assign_role",
	"shops.read",
	"shops.create",
	"shops.update",
	"shops.deactivate",
	"shops.assign_role",
	"shops.manage_permissions",
	"stores.read",
	"stores.create",
	"stores.update",
	"stores.deactivate",
	"stores.assign_role",
	"stores.manage_permissions",
	"products.read",
	"products.create",
	"products.update",
	"products.deactivate",
	"products.price.update",
	"products.price.approve",
	"keepers.performance.read",
	"keepers.transfer",
	"reports.read",
	"inventory.read",
	"inventory.adjust",
	"stock_movements.read",
	"stock_movements.create",
	"sales.read",
	"sales.create",
	"sales.cancel",
}

var seedOwnerPermissionNames = map[string]struct{}{
	"users.read":                {},
	"users.create":              {},
	"users.update":              {},
	"users.deactivate":          {},
	"users.assign_role":         {},
	"shops.read":                {},
	"shops.create":              {},
	"shops.update":              {},
	"shops.deactivate":          {},
	"shops.assign_role":         {},
	"shops.manage_permissions":  {},
	"stores.read":               {},
	"stores.create":             {},
	"stores.update":             {},
	"stores.deactivate":         {},
	"stores.assign_role":        {},
	"stores.manage_permissions": {},
	"products.read":             {},
	"products.create":           {},
	"products.update":           {},
	"products.deactivate":       {},
	"products.price.update":     {},
	"products.price.approve":    {},
	"keepers.performance.read":  {},
	"keepers.transfer":          {},
	"reports.read":              {},
	"inventory.read":            {},
	"inventory.adjust":          {},
	"stock_movements.read":      {},
	"stock_movements.create":    {},
	"sales.read":                {},
	"sales.create":              {},
	"sales.cancel":              {},
}

func SeedInitialData(ctx context.Context, db *gorm.DB, adminPassword string) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, name := range seedPermissionNames {
			permission := Permission{
				ID:          uuid.New(),
				Name:        name,
				DisplayName: permissionDisplayName(name),
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "name"}},
				DoNothing: true,
			}).Create(&permission).Error; err != nil {
				return fmt.Errorf("seed permission %q: %w", name, err)
			}
		}

		var admin user.User
		err := tx.Where("email = ?", SeedAdminEmail).First(&admin).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			if len(adminPassword) < 12 || len(adminPassword) > 72 {
				return errors.New("ADMIN_SEED_PASSWORD must be between 12 and 72 bytes when the seed admin is absent")
			}
			passwordHash, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
			if err != nil {
				return fmt.Errorf("hash seed admin password: %w", err)
			}
			admin = user.User{
				BaseEntity:         sharedmodel.BaseEntity{ID: uuid.New()},
				Email:              SeedAdminEmail,
				FullName:           "System Administrator",
				PasswordHash:       passwordHash,
				MustChangePassword: true,
				UserType:           user.AdminUserType,
				Role:               user.AdminUserRole,
			}
			if err := tx.Create(&admin).Error; err != nil {
				return fmt.Errorf("create seed admin: %w", err)
			}
		case err != nil:
			return fmt.Errorf("check seed admin: %w", err)
		}

		var permissions []Permission
		if err := tx.Order("name ASC").Find(&permissions).Error; err != nil {
			return fmt.Errorf("load permissions for global roles: %w", err)
		}
		for _, permission := range permissions {
			if err := seedRolePermission(tx, user.AdminUserRole, permission); err != nil {
				return fmt.Errorf("grant admin permission %q: %w", permission.Name, err)
			}
			if _, shouldGrant := seedOwnerPermissionNames[permission.Name]; shouldGrant {
				if err := seedRolePermission(tx, user.OwnerUserRole, permission); err != nil {
					return fmt.Errorf("grant owner permission %q: %w", permission.Name, err)
				}
			}
		}
		return nil
	})
}

func seedRolePermission(tx *gorm.DB, role user.UserRole, permission Permission) error {
	rolePermission := RolePermission{
		ID:           uuid.New(),
		Role:         role,
		PermissionID: permission.ID,
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "role"}, {Name: "permission_id"}},
		DoNothing: true,
	}).Create(&rolePermission).Error
}

func permissionDisplayName(name string) string {
	parts := strings.SplitN(name, ".", 2)
	if len(parts) != 2 {
		return name
	}
	resource := strings.ReplaceAll(parts[0], "_", " ")
	action := parts[1]
	switch action {
	case "read":
		return "Read " + resource
	case "create":
		return "Create " + resource
	case "update":
		return "Update " + resource
	case "deactivate":
		return "Deactivate " + resource
	case "adjust":
		return "Adjust " + resource
	case "cancel":
		return "Cancel " + resource
	case "assign_role":
		return "Assign roles to " + resource
	case "manage_permissions":
		return "Manage " + resource + " permissions"
	case "approve":
		return "Approve " + resource
	default:
		return strings.ToUpper(name[:1]) + strings.ReplaceAll(name[1:], ".", " ")
	}
}

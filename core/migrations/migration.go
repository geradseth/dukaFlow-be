package migrations

import (
	"fmt"

	"github.com/geradseth/dukaFlow/uaa/management"
	"github.com/geradseth/dukaFlow/uaa/user"
	"gorm.io/gorm"
)

func Run(db *gorm.DB) error {
	err := db.AutoMigrate(
		&user.User{},
		&user.AuthSession{},
		&management.Shop{},
		&management.Store{},
		&management.Permission{},
		&management.RolePermission{},
		&management.ShopRoleAssignment{},
		&management.StoreRoleAssignment{},
		&management.ShopRolePermission{},
		&management.StoreRolePermission{},
	)
	if err != nil {
		return fmt.Errorf("failed to run database auto-migrations: %w", err)
	}

	return nil
}

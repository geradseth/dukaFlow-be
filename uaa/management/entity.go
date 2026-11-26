package management

import (
	"time"

	"github.com/geradseth/dukaFlow/uaa/user"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ShopType string
type LocationStatus string

const (
	ShopTypeShop        ShopType = "shop"
	ShopTypeWholesaler  ShopType = "wholesaler"
	ShopTypeSupermarket ShopType = "supermarket"

	LocationStatusActive   LocationStatus = "active"
	LocationStatusInactive LocationStatus = "inactive"
)

type Shop struct {
	ID        uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID   uuid.UUID      `gorm:"type:uuid;not null;index;uniqueIndex:idx_shop_owner_name" json:"ownerId"`
	Owner     *user.User     `gorm:"belongsTo;foreignKey:OwnerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	Name      string         `gorm:"type:varchar(150);not null;uniqueIndex:idx_shop_owner_name" json:"name"`
	Type      ShopType       `gorm:"type:varchar(40);not null" json:"type"`
	Address   *string        `gorm:"type:varchar(300)" json:"address,omitempty"`
	Phone     *string        `gorm:"type:varchar(30)" json:"phone,omitempty"`
	Email     *string        `gorm:"type:varchar(150)" json:"email,omitempty"`
	Status    LocationStatus `gorm:"type:varchar(20);not null;default:'active'" json:"status"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

type Store struct {
	ID        uuid.UUID      `gorm:"type:uuid;primaryKey" json:"id"`
	OwnerID   uuid.UUID      `gorm:"type:uuid;not null;index" json:"ownerId"`
	Owner     *user.User     `gorm:"belongsTo;foreignKey:OwnerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	Active    bool           `gorm:"not null;default:true" json:"active"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

type ShopRoleAssignment struct {
	ID         uuid.UUID     `gorm:"type:uuid;primaryKey" json:"id"`
	ShopID     uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:idx_shop_user_role" json:"shopId"`
	Shop       *Shop         `gorm:"belongsTo;foreignKey:ShopID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	UserID     uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:idx_shop_user_role;index" json:"userId"`
	User       *user.User    `gorm:"belongsTo;foreignKey:UserID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	Role       user.UserRole `gorm:"type:varchar(50);not null" json:"role"`
	AssignedBy uuid.UUID     `gorm:"type:uuid;not null" json:"assignedBy"`
	Assigner   *user.User    `gorm:"belongsTo;foreignKey:AssignedBy;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	AssignedAt time.Time     `gorm:"not null" json:"assignedAt"`
}

type StoreRoleAssignment struct {
	ID         uuid.UUID     `gorm:"type:uuid;primaryKey" json:"id"`
	StoreID    uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:idx_store_user_role" json:"storeId"`
	Store      *Store        `gorm:"belongsTo;foreignKey:StoreID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	UserID     uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:idx_store_user_role;index" json:"userId"`
	User       *user.User    `gorm:"belongsTo;foreignKey:UserID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	Role       user.UserRole `gorm:"type:varchar(50);not null" json:"role"`
	AssignedBy uuid.UUID     `gorm:"type:uuid;not null" json:"assignedBy"`
	Assigner   *user.User    `gorm:"belongsTo;foreignKey:AssignedBy;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	AssignedAt time.Time     `gorm:"not null" json:"assignedAt"`
}

type ShopRolePermission struct {
	ID          uuid.UUID     `gorm:"type:uuid;primaryKey" json:"id"`
	ShopID      uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:idx_shop_role_permission" json:"shopId"`
	Shop        *Shop         `gorm:"belongsTo;foreignKey:ShopID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	Role        user.UserRole `gorm:"type:varchar(50);not null;uniqueIndex:idx_shop_role_permission" json:"role"`
	Name        string        `gorm:"type:varchar(100);not null;uniqueIndex:idx_shop_role_permission" json:"name"`
	DisplayName string        `gorm:"type:varchar(150);not null" json:"displayName"`
	Permission  *Permission   `gorm:"belongsTo;foreignKey:Name;references:Name;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
}

type StoreRolePermission struct {
	ID          uuid.UUID     `gorm:"type:uuid;primaryKey" json:"id"`
	StoreID     uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:idx_store_role_permission" json:"storeId"`
	Store       *Store        `gorm:"belongsTo;foreignKey:StoreID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
	Role        user.UserRole `gorm:"type:varchar(50);not null;uniqueIndex:idx_store_role_permission" json:"role"`
	Name        string        `gorm:"type:varchar(100);not null;uniqueIndex:idx_store_role_permission" json:"name"`
	DisplayName string        `gorm:"type:varchar(150);not null" json:"displayName"`
	Permission  *Permission   `gorm:"belongsTo;foreignKey:Name;references:Name;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
}

type Permission struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	Name        string    `gorm:"type:varchar(100);not null;uniqueIndex" json:"name"`
	DisplayName string    `gorm:"type:varchar(150);not null" json:"displayName"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type RolePermission struct {
	ID           uuid.UUID     `gorm:"type:uuid;primaryKey" json:"id"`
	Role         user.UserRole `gorm:"type:varchar(50);not null;uniqueIndex:idx_role_permission" json:"role"`
	PermissionID uuid.UUID     `gorm:"type:uuid;not null;uniqueIndex:idx_role_permission;index" json:"permissionId"`
	Permission   *Permission   `gorm:"belongsTo;foreignKey:PermissionID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT" json:"-"`
}

type ShopAccess struct {
	Shop        Shop              `json:"shop"`
	Role        user.UserRole     `json:"role"`
	AssignedBy  *uuid.UUID        `json:"assignedBy,omitempty"`
	AssignedAt  *time.Time        `json:"assignedAt,omitempty"`
	Permissions []PermissionInput `json:"permissions"`
}

type StoreAccess struct {
	Store       Store             `json:"store"`
	Role        user.UserRole     `json:"role"`
	AssignedBy  *uuid.UUID        `json:"assignedBy,omitempty"`
	AssignedAt  *time.Time        `json:"assignedAt,omitempty"`
	Permissions []PermissionInput `json:"permissions"`
}

type PermissionInput struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
}

func IsAssignableRole(role user.UserRole) bool {
	switch role {
	case user.ShopKeeperUserRole, user.StoreKeeperUserRole, user.ManagerUserRole:
		return true
	default:
		return false
	}
}

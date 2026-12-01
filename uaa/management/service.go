package management

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	sharedmodel "github.com/geradseth/dukaFlow/core/shared-model"
	"github.com/geradseth/dukaFlow/uaa/user"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrForbidden = errors.New("owner access required")
	ErrNotFound  = errors.New("resource not found")
	ErrInvalid   = errors.New("invalid management input")
	ErrConflict  = errors.New("resource already exists")
)

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

type CreateUserInput struct {
	Email       string     `json:"email"`
	FullName    string     `json:"fullName"`
	PhoneNumber string     `json:"phoneNumber"`
	Password    string     `json:"password"`
	OwnerID     *uuid.UUID `json:"ownerId,omitempty"`
}

type CreateShopInput struct {
	Name    string     `json:"name"`
	Type    ShopType   `json:"type"`
	Address *string    `json:"address,omitempty"`
	Phone   *string    `json:"phone,omitempty"`
	Email   *string    `json:"email,omitempty"`
	OwnerID *uuid.UUID `json:"ownerId,omitempty"`
}

type CreateStoreInput struct {
	OwnerID *uuid.UUID `json:"ownerId,omitempty"`
}

type UpdateUserInput struct {
	Email       *string `json:"email,omitempty"`
	FullName    *string `json:"fullName,omitempty"`
	PhoneNumber *string `json:"phoneNumber,omitempty"`
	Password    *string `json:"password,omitempty"`
}

type UpdateShopInput struct {
	Name    *string   `json:"name,omitempty"`
	Type    *ShopType `json:"type,omitempty"`
	Address *string   `json:"address,omitempty"`
	Phone   *string   `json:"phone,omitempty"`
	Email   *string   `json:"email,omitempty"`
}

func (s *Service) ownerID(ctx context.Context, actorID uuid.UUID) (uuid.UUID, error) {
	var actor user.User
	err := s.db.WithContext(ctx).
		Where("id = ? AND active = ?", actorID, true).
		First(&actor).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return uuid.Nil, ErrForbidden
	}
	if err != nil {
		return uuid.Nil, err
	}
	if actor.MustChangePassword {
		return uuid.Nil, ErrForbidden
	}
	if s.isAdmin(actor) {
		return actor.ID, nil
	}
	if actor.Role != user.OwnerUserRole || actor.OwnerID != nil {
		return uuid.Nil, ErrForbidden
	}
	return actor.ID, nil
}

func (s *Service) isAdmin(actor user.User) bool {
	return actor.UserType == user.AdminUserType && actor.Role == user.AdminUserRole && actor.OwnerID == nil
}

func (s *Service) CanManage(ctx context.Context, actorID uuid.UUID, permissionName string) (bool, error) {
	var actor user.User
	err := s.db.WithContext(ctx).Where("id = ? AND active = ?", actorID, true).First(&actor).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if actor.MustChangePassword {
		return false, nil
	}
	if actor.Role == user.OwnerUserRole && actor.OwnerID == nil {
		return true, nil
	}
	if s.isAdmin(actor) {
		return s.hasRolePermission(ctx, user.AdminUserRole, permissionName)
	}
	return false, nil
}

func (s *Service) hasRolePermission(ctx context.Context, role user.UserRole, name string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&RolePermission{}).
		Joins("JOIN permissions ON permissions.id = role_permissions.permission_id").
		Where("role_permissions.role = ? AND permissions.name = ?", role, name).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) activeOwner(ctx context.Context, ownerID uuid.UUID) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&user.User{}).
		Where("id = ? AND owner_id IS NULL AND role = ? AND active = ?", ownerID, user.OwnerUserRole, true).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) ownerScopedQuery(ctx context.Context, query *gorm.DB, ownerID uuid.UUID) (*gorm.DB, error) {
	var scope user.User
	if err := s.db.WithContext(ctx).Where("id = ?", ownerID).First(&scope).Error; err != nil {
		return nil, err
	}
	if s.isAdmin(scope) {
		return query, nil
	}
	return query.Where("owner_id = ?", ownerID), nil
}

func (s *Service) ownedUser(ctx context.Context, ownerID, targetID uuid.UUID) error {
	if ownerID == targetID {
		return ErrInvalid
	}
	var target user.User
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	err = query.Where("id = ? AND active = ?", targetID, true).First(&target).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func (s *Service) userBelongsToOwner(ctx context.Context, ownerID, targetID uuid.UUID) error {
	if ownerID == targetID {
		return ErrInvalid
	}
	var target user.User
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	err = query.Where("id = ?", targetID).First(&target).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func (s *Service) userBelongsToTenant(ctx context.Context, tenantID, targetID uuid.UUID) error {
	var target user.User
	err := s.db.WithContext(ctx).
		Where("id = ? AND owner_id = ? AND active = ?", targetID, tenantID, true).
		First(&target).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func (s *Service) requestedOwnerID(ctx context.Context, actorID, defaultOwnerID uuid.UUID, requested *uuid.UUID) (uuid.UUID, error) {
	var actor user.User
	if err := s.db.WithContext(ctx).Where("id = ? AND active = ?", actorID, true).First(&actor).Error; err != nil {
		return uuid.Nil, err
	}
	if !s.isAdmin(actor) {
		return defaultOwnerID, nil
	}
	if requested == nil {
		return uuid.Nil, ErrInvalid
	}
	var owner user.User
	err := s.db.WithContext(ctx).
		Where("id = ? AND owner_id IS NULL AND role = ? AND user_type = ? AND active = ?", *requested, user.OwnerUserRole, user.NormalUserType, true).
		First(&owner).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	return owner.ID, nil
}

func (s *Service) CreateUser(ctx context.Context, actorID uuid.UUID, input CreateUserInput) (*user.User, error) {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	ownerID, err = s.requestedOwnerID(ctx, actorID, ownerID, input.OwnerID)
	if err != nil {
		return nil, err
	}

	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.FullName = strings.TrimSpace(input.FullName)
	input.PhoneNumber = strings.TrimSpace(input.PhoneNumber)
	if input.Email == "" || input.FullName == "" || input.PhoneNumber == "" || input.Password == "" || len(input.Password) > 72 {
		return nil, ErrInvalid
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	account := &user.User{
		BaseEntity:         sharedmodel.BaseEntity{ID: uuid.New()},
		OwnerID:            &ownerID,
		Email:              input.Email,
		FullName:           input.FullName,
		PhoneNumber:        input.PhoneNumber,
		PasswordHash:       hash,
		MustChangePassword: true,
		UserType:           user.NormalUserType,
		Role:               "",
	}
	if err := s.db.WithContext(ctx).Create(account).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return account, nil
}

func (s *Service) ListUsers(ctx context.Context, actorID uuid.UUID) ([]user.User, error) {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	var accounts []user.User
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return nil, err
	}
	err = query.Order("created_at ASC").Find(&accounts).Error
	return accounts, err
}

func (s *Service) DeactivateUser(ctx context.Context, actorID, targetID uuid.UUID) error {
	return s.SetUserActive(ctx, actorID, targetID, false)
}

func (s *Service) SetUserActive(ctx context.Context, actorID, targetID uuid.UUID, active bool) error {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	if err := s.userBelongsToOwner(ctx, ownerID, targetID); err != nil {
		return err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx).Model(&user.User{}), ownerID)
	if err != nil {
		return err
	}
	return query.Where("id = ?", targetID).Update("active", active).Error
}

func (s *Service) UpdateUser(ctx context.Context, actorID, targetID uuid.UUID, input UpdateUserInput) error {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	if err := s.ownedUser(ctx, ownerID, targetID); err != nil {
		return err
	}
	updates := make(map[string]any)
	if input.Email != nil {
		email := strings.ToLower(strings.TrimSpace(*input.Email))
		if email == "" {
			return ErrInvalid
		}
		updates["email"] = email
	}
	if input.FullName != nil {
		name := strings.TrimSpace(*input.FullName)
		if name == "" {
			return ErrInvalid
		}
		updates["full_name"] = name
	}
	if input.PhoneNumber != nil {
		phone := strings.TrimSpace(*input.PhoneNumber)
		if phone == "" {
			return ErrInvalid
		}
		updates["phone_number"] = phone
	}
	if input.Password != nil {
		if *input.Password == "" || len(*input.Password) > 72 {
			return ErrInvalid
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*input.Password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		updates["password_hash"] = hash
		updates["must_change_password"] = true
	}
	if len(updates) == 0 {
		return ErrInvalid
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx).Model(&user.User{}), ownerID)
	if err != nil {
		return err
	}
	err = query.Where("id = ?", targetID).Updates(updates).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrConflict
	}
	return err
}

func validShopType(value ShopType) bool {
	switch value {
	case ShopTypeShop, ShopTypeWholesaler, ShopTypeSupermarket:
		return true
	default:
		return false
	}
}

func (s *Service) CreateShop(ctx context.Context, actorID uuid.UUID, input CreateShopInput) (*Shop, error) {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	ownerID, err = s.requestedOwnerID(ctx, actorID, ownerID, input.OwnerID)
	if err != nil {
		return nil, err
	}
	input.Name = strings.TrimSpace(input.Name)
	fmt.Println(input.Type)
	if input.Name == "" || !validShopType(input.Type) {
		return nil, ErrInvalid
	}
	shop := &Shop{
		ID:      uuid.New(),
		OwnerID: ownerID,
		Name:    input.Name,
		Type:    input.Type,
		Address: input.Address,
		Phone:   input.Phone,
		Email:   input.Email,
		Status:  LocationStatusActive,
	}
	if err := s.db.WithContext(ctx).Create(shop).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrConflict
		}
		return nil, err
	}
	return shop, nil
}

func (s *Service) ListShops(ctx context.Context, actorID uuid.UUID) ([]Shop, error) {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	var shops []Shop
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return nil, err
	}
	err = query.Order("created_at ASC").Find(&shops).Error
	return shops, err
}

func (s *Service) MyShopAccess(ctx context.Context, actorID uuid.UUID) ([]ShopAccess, error) {
	var account user.User
	err := s.db.WithContext(ctx).Where("id = ? AND active = ?", actorID, true).First(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrForbidden
	}
	if err != nil {
		return nil, err
	}

	if s.isAdmin(account) {
		allowed, err := s.hasRolePermission(ctx, user.AdminUserRole, "shops.read")
		if err != nil {
			return nil, err
		}
		if !allowed {
			return []ShopAccess{}, nil
		}
		var shops []Shop
		if err := s.db.WithContext(ctx).
			Where("status = ?", LocationStatusActive).
			Order("created_at ASC").Find(&shops).Error; err != nil {
			return nil, err
		}
		permissions, err := s.globalPermissions(ctx, user.AdminUserRole)
		if err != nil {
			return nil, err
		}
		access := make([]ShopAccess, 0, len(shops))
		for _, shop := range shops {
			access = append(access, ShopAccess{Shop: shop, Role: user.AdminUserRole, Permissions: permissions})
		}
		return access, nil
	}

	if account.Role == user.OwnerUserRole && account.OwnerID == nil {
		var shops []Shop
		if err := s.db.WithContext(ctx).
			Where("owner_id = ? AND status = ?", account.ID, LocationStatusActive).
			Order("created_at ASC").Find(&shops).Error; err != nil {
			return nil, err
		}
		permissions, err := s.globalPermissions(ctx, user.OwnerUserRole)
		if err != nil {
			return nil, err
		}
		access := make([]ShopAccess, 0, len(shops))
		for _, shop := range shops {
			access = append(access, ShopAccess{Shop: shop, Role: user.OwnerUserRole, Permissions: permissions})
		}
		return access, nil
	}
	if account.OwnerID == nil {
		return nil, ErrForbidden
	}
	activeOwner, err := s.activeOwner(ctx, *account.OwnerID)
	if err != nil {
		return nil, err
	}
	if !activeOwner {
		return nil, ErrForbidden
	}

	var assignments []ShopRoleAssignment
	if err := s.db.WithContext(ctx).Where("user_id = ?", actorID).Order("assigned_at ASC").Find(&assignments).Error; err != nil {
		return nil, err
	}
	access := make([]ShopAccess, 0, len(assignments))
	for _, assignment := range assignments {
		var shop Shop
		err := s.db.WithContext(ctx).
			Where("id = ? AND owner_id = ? AND status = ?", assignment.ShopID, *account.OwnerID, LocationStatusActive).
			First(&shop).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var permissions []ShopRolePermission
		if err := s.db.WithContext(ctx).
			Where("shop_id = ? AND role = ?", shop.ID, assignment.Role).
			Order("name ASC").Find(&permissions).Error; err != nil {
			return nil, err
		}
		items := make([]PermissionInput, 0, len(permissions))
		for _, permission := range permissions {
			items = append(items, PermissionInput{Name: permission.Name, DisplayName: permission.DisplayName})
		}
		assignedBy, assignedAt := assignment.AssignedBy, assignment.AssignedAt
		access = append(access, ShopAccess{
			Shop: shop, Role: assignment.Role, AssignedBy: &assignedBy,
			AssignedAt: &assignedAt, Permissions: items,
		})
	}
	return access, nil
}

func (s *Service) MyStoreAccess(ctx context.Context, actorID uuid.UUID) ([]StoreAccess, error) {
	var account user.User
	err := s.db.WithContext(ctx).Where("id = ? AND active = ?", actorID, true).First(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrForbidden
	}
	if err != nil {
		return nil, err
	}

	if s.isAdmin(account) {
		allowed, err := s.hasRolePermission(ctx, user.AdminUserRole, "stores.read")
		if err != nil {
			return nil, err
		}
		if !allowed {
			return []StoreAccess{}, nil
		}
		var stores []Store
		if err := s.db.WithContext(ctx).
			Where("active = ?", true).
			Order("created_at ASC").Find(&stores).Error; err != nil {
			return nil, err
		}
		permissions, err := s.globalPermissions(ctx, user.AdminUserRole)
		if err != nil {
			return nil, err
		}
		access := make([]StoreAccess, 0, len(stores))
		for _, store := range stores {
			access = append(access, StoreAccess{Store: store, Role: user.AdminUserRole, Permissions: permissions})
		}
		return access, nil
	}

	if account.Role == user.OwnerUserRole && account.OwnerID == nil {
		var stores []Store
		if err := s.db.WithContext(ctx).
			Where("owner_id = ? AND active = ?", account.ID, true).
			Order("created_at ASC").Find(&stores).Error; err != nil {
			return nil, err
		}
		permissions, err := s.globalPermissions(ctx, user.OwnerUserRole)
		if err != nil {
			return nil, err
		}
		access := make([]StoreAccess, 0, len(stores))
		for _, store := range stores {
			access = append(access, StoreAccess{Store: store, Role: user.OwnerUserRole, Permissions: permissions})
		}
		return access, nil
	}
	if account.OwnerID == nil {
		return nil, ErrForbidden
	}
	activeOwner, err := s.activeOwner(ctx, *account.OwnerID)
	if err != nil {
		return nil, err
	}
	if !activeOwner {
		return nil, ErrForbidden
	}

	var assignments []StoreRoleAssignment
	if err := s.db.WithContext(ctx).Where("user_id = ?", actorID).Order("assigned_at ASC").Find(&assignments).Error; err != nil {
		return nil, err
	}
	access := make([]StoreAccess, 0, len(assignments))
	for _, assignment := range assignments {
		var store Store
		err := s.db.WithContext(ctx).
			Where("id = ? AND owner_id = ? AND active = ?", assignment.StoreID, *account.OwnerID, true).
			First(&store).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var permissions []StoreRolePermission
		if err := s.db.WithContext(ctx).
			Where("store_id = ? AND role = ?", store.ID, assignment.Role).
			Order("name ASC").Find(&permissions).Error; err != nil {
			return nil, err
		}
		items := make([]PermissionInput, 0, len(permissions))
		for _, permission := range permissions {
			items = append(items, PermissionInput{Name: permission.Name, DisplayName: permission.DisplayName})
		}
		assignedBy, assignedAt := assignment.AssignedBy, assignment.AssignedAt
		access = append(access, StoreAccess{
			Store: store, Role: assignment.Role, AssignedBy: &assignedBy,
			AssignedAt: &assignedAt, Permissions: items,
		})
	}
	return access, nil
}

func (s *Service) globalPermissions(ctx context.Context, role user.UserRole) ([]PermissionInput, error) {
	var grants []RolePermission
	err := s.db.WithContext(ctx).Preload("Permission").
		Where("role = ?", role).Find(&grants).Error
	if err != nil {
		return nil, err
	}
	permissions := make([]PermissionInput, 0, len(grants))
	for _, grant := range grants {
		if grant.Permission != nil {
			permissions = append(permissions, PermissionInput{
				Name: grant.Permission.Name, DisplayName: grant.Permission.DisplayName,
			})
		}
	}
	return permissions, nil
}

func (s *Service) UpdateShop(ctx context.Context, actorID, shopID uuid.UUID, input UpdateShopInput) error {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	updates := make(map[string]any)
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" {
			return ErrInvalid
		}
		updates["name"] = name
	}
	if input.Type != nil {
		if !validShopType(*input.Type) {
			return ErrInvalid
		}
		updates["type"] = *input.Type
	}
	if input.Address != nil {
		updates["address"] = strings.TrimSpace(*input.Address)
	}
	if input.Phone != nil {
		updates["phone"] = strings.TrimSpace(*input.Phone)
	}
	if input.Email != nil {
		updates["email"] = strings.ToLower(strings.TrimSpace(*input.Email))
	}
	if len(updates) == 0 {
		return ErrInvalid
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	var ownedShop Shop
	if err := query.Where("id = ?", shopID).First(&ownedShop).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	query, err = s.ownerScopedQuery(ctx, s.db.WithContext(ctx).Model(&Shop{}), ownerID)
	if err != nil {
		return err
	}
	result := query.Where("id = ?", shopID).Updates(updates)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrDuplicatedKey) {
			return ErrConflict
		}
		return result.Error
	}
	return nil
}

func (s *Service) SetShopStatus(ctx context.Context, actorID, shopID uuid.UUID, status LocationStatus) error {
	if status != LocationStatusActive && status != LocationStatusInactive {
		return ErrInvalid
	}
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	var ownedShop Shop
	if err := query.Where("id = ?", shopID).First(&ownedShop).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	query, err = s.ownerScopedQuery(ctx, s.db.WithContext(ctx).Model(&Shop{}), ownerID)
	if err != nil {
		return err
	}
	result := query.Where("id = ?", shopID).Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	return nil
}

func (s *Service) CreateStore(ctx context.Context, actorID uuid.UUID, input CreateStoreInput) (*Store, error) {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	ownerID, err = s.requestedOwnerID(ctx, actorID, ownerID, input.OwnerID)
	if err != nil {
		return nil, err
	}
	store := &Store{ID: uuid.New(), OwnerID: ownerID, Active: true}
	if err := s.db.WithContext(ctx).Create(store).Error; err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Service) ListStores(ctx context.Context, actorID uuid.UUID) ([]Store, error) {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	var stores []Store
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return nil, err
	}
	err = query.Order("created_at ASC").Find(&stores).Error
	return stores, err
}

func (s *Service) SetStoreActive(ctx context.Context, actorID, storeID uuid.UUID, active bool) error {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	var ownedStore Store
	if err := query.Where("id = ?", storeID).First(&ownedStore).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	query, err = s.ownerScopedQuery(ctx, s.db.WithContext(ctx).Model(&Store{}), ownerID)
	if err != nil {
		return err
	}
	result := query.Where("id = ?", storeID).Update("active", active)
	if result.Error != nil {
		return result.Error
	}
	return nil
}

func (s *Service) AssignShopRole(ctx context.Context, actorID, shopID, targetID uuid.UUID, role user.UserRole) error {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	if !validLocationRole(ShopLocation, role) {
		return ErrInvalid
	}
	if err := s.ownedUser(ctx, ownerID, targetID); err != nil {
		return err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	var shop Shop
	if err := query.Where("id = ? AND status = ?", shopID, LocationStatusActive).First(&shop).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if err := s.userBelongsToTenant(ctx, shop.OwnerID, targetID); err != nil {
		return err
	}
	now := time.Now().UTC()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target user.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", targetID, shop.OwnerID, true).First(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if err := lockOwnedLocation(tx, shop.OwnerID, ShopLocation, shopID); err != nil {
			return err
		}
		assignment := ShopRoleAssignment{
			ID: uuid.New(), ShopID: shopID, UserID: targetID, Role: role,
			AssignedBy: actorID, AssignedAt: now,
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "shop_id"}, {Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"role", "assigned_by", "assigned_at"}),
		}).Create(&assignment).Error
	})
}

func (s *Service) AssignStoreRole(ctx context.Context, actorID, storeID, targetID uuid.UUID, role user.UserRole) error {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	if !validLocationRole(StoreLocation, role) {
		return ErrInvalid
	}
	if err := s.ownedUser(ctx, ownerID, targetID); err != nil {
		return err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	var store Store
	if err := query.Where("id = ? AND active = ?", storeID, true).First(&store).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if err := s.userBelongsToTenant(ctx, store.OwnerID, targetID); err != nil {
		return err
	}
	now := time.Now().UTC()
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target user.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", targetID, store.OwnerID, true).First(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if err := lockOwnedLocation(tx, store.OwnerID, StoreLocation, storeID); err != nil {
			return err
		}
		assignment := StoreRoleAssignment{
			ID: uuid.New(), StoreID: storeID, UserID: targetID, Role: role,
			AssignedBy: actorID, AssignedAt: now,
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "store_id"}, {Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"role", "assigned_by", "assigned_at"}),
		}).Create(&assignment).Error
	})
}

func (s *Service) ShopAssignments(ctx context.Context, actorID, shopID uuid.UUID) ([]ShopRoleAssignment, error) {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return nil, err
	}
	if err := query.Where("id = ?", shopID).First(&Shop{}).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	var assignments []ShopRoleAssignment
	err = s.db.WithContext(ctx).Where("shop_id = ?", shopID).Order("assigned_at ASC").Find(&assignments).Error
	return assignments, err
}

func (s *Service) StoreAssignments(ctx context.Context, actorID, storeID uuid.UUID) ([]StoreRoleAssignment, error) {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return nil, err
	}
	if err := query.Where("id = ?", storeID).First(&Store{}).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	var assignments []StoreRoleAssignment
	err = s.db.WithContext(ctx).Where("store_id = ?", storeID).Order("assigned_at ASC").Find(&assignments).Error
	return assignments, err
}

func normalizePermissions(input []PermissionInput) ([]PermissionInput, error) {
	seen := make(map[string]struct{}, len(input))
	result := make([]PermissionInput, 0, len(input))
	for _, permission := range input {
		permission.Name = strings.TrimSpace(permission.Name)
		if permission.Name == "" || len(permission.Name) > 100 {
			return nil, ErrInvalid
		}
		if _, exists := seen[permission.Name]; exists {
			return nil, ErrInvalid
		}
		seen[permission.Name] = struct{}{}
		result = append(result, permission)
	}
	return result, nil
}

func (s *Service) normalizeCatalogPermissions(ctx context.Context, input []PermissionInput) ([]PermissionInput, error) {
	input, err := normalizePermissions(input)
	if err != nil || len(input) == 0 {
		return input, err
	}
	names := make([]string, 0, len(input))
	for _, permission := range input {
		names = append(names, permission.Name)
	}
	var catalog []Permission
	if err := s.db.WithContext(ctx).Where("name IN ?", names).Find(&catalog).Error; err != nil {
		return nil, err
	}
	if len(catalog) != len(input) {
		return nil, ErrInvalid
	}
	displayNames := make(map[string]string, len(catalog))
	for _, permission := range catalog {
		displayNames[permission.Name] = permission.DisplayName
	}
	for i := range input {
		input[i].DisplayName = displayNames[input[i].Name]
	}
	return input, nil
}

func (s *Service) SetShopPermissions(ctx context.Context, actorID, shopID uuid.UUID, role user.UserRole, input []PermissionInput) error {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	if !validLocationRole(ShopLocation, role) {
		return ErrInvalid
	}
	input, err = s.normalizeCatalogPermissions(ctx, input)
	if err != nil {
		return err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	if err := query.Where("id = ?", shopID).First(&Shop{}).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("shop_id = ? AND role = ?", shopID, role).Delete(&ShopRolePermission{}).Error; err != nil {
			return err
		}
		rows := make([]ShopRolePermission, 0, len(input))
		for _, permission := range input {
			rows = append(rows, ShopRolePermission{
				ID: uuid.New(), ShopID: shopID, Role: role,
				Name: permission.Name, DisplayName: permission.DisplayName,
			})
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
}

func (s *Service) SetStorePermissions(ctx context.Context, actorID, storeID uuid.UUID, role user.UserRole, input []PermissionInput) error {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	if !validLocationRole(StoreLocation, role) {
		return ErrInvalid
	}
	input, err = s.normalizeCatalogPermissions(ctx, input)
	if err != nil {
		return err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	if err := query.Where("id = ?", storeID).First(&Store{}).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("store_id = ? AND role = ?", storeID, role).Delete(&StoreRolePermission{}).Error; err != nil {
			return err
		}
		rows := make([]StoreRolePermission, 0, len(input))
		for _, permission := range input {
			rows = append(rows, StoreRolePermission{
				ID: uuid.New(), StoreID: storeID, Role: role,
				Name: permission.Name, DisplayName: permission.DisplayName,
			})
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
}

func (s *Service) ShopPermissions(ctx context.Context, actorID, shopID uuid.UUID, role user.UserRole) ([]ShopRolePermission, error) {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if !validLocationRole(ShopLocation, role) {
		return nil, ErrInvalid
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return nil, err
	}
	if err := query.Where("id = ?", shopID).First(&Shop{}).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	var permissions []ShopRolePermission
	err = s.db.WithContext(ctx).Where("shop_id = ? AND role = ?", shopID, role).Order("name ASC").Find(&permissions).Error
	return permissions, err
}

func (s *Service) StorePermissions(ctx context.Context, actorID, storeID uuid.UUID, role user.UserRole) ([]StoreRolePermission, error) {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return nil, err
	}
	if !validLocationRole(StoreLocation, role) {
		return nil, ErrInvalid
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return nil, err
	}
	if err := query.Where("id = ?", storeID).First(&Store{}).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	var permissions []StoreRolePermission
	err = s.db.WithContext(ctx).Where("store_id = ? AND role = ?", storeID, role).Order("name ASC").Find(&permissions).Error
	return permissions, err
}

func (s *Service) CanShop(ctx context.Context, userID, shopID uuid.UUID, permissionName string) (bool, error) {
	var account user.User
	err := s.db.WithContext(ctx).Where("id = ? AND active = ?", userID, true).First(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if account.MustChangePassword {
		return false, nil
	}
	if s.isAdmin(account) {
		var count int64
		err := s.db.WithContext(ctx).Model(&Shop{}).
			Where("id = ? AND status = ?", shopID, LocationStatusActive).
			Count(&count).Error
		if err != nil || count == 0 {
			return false, err
		}
		return s.hasRolePermission(ctx, user.AdminUserRole, permissionName)
	}
	if account.Role == user.OwnerUserRole && account.OwnerID == nil {
		return s.shopBelongsToOwner(ctx, shopID, account.ID)
	}
	if account.OwnerID == nil {
		return false, nil
	}
	activeOwner, err := s.activeOwner(ctx, *account.OwnerID)
	if err != nil || !activeOwner {
		return false, err
	}
	var shop Shop
	err = s.db.WithContext(ctx).Where("id = ? AND owner_id = ? AND status = ?", shopID, *account.OwnerID, LocationStatusActive).First(&shop).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var assignment ShopRoleAssignment
	err = s.db.WithContext(ctx).Where("shop_id = ? AND user_id = ?", shopID, userID).First(&assignment).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var count int64
	err = s.db.WithContext(ctx).Model(&ShopRolePermission{}).
		Where("shop_id = ? AND role = ? AND name = ?", shopID, assignment.Role, permissionName).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) CanStore(ctx context.Context, userID, storeID uuid.UUID, permissionName string) (bool, error) {
	var account user.User
	err := s.db.WithContext(ctx).Where("id = ? AND active = ?", userID, true).First(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if account.MustChangePassword {
		return false, nil
	}
	if s.isAdmin(account) {
		var count int64
		err := s.db.WithContext(ctx).Model(&Store{}).
			Where("id = ? AND active = ?", storeID, true).
			Count(&count).Error
		if err != nil || count == 0 {
			return false, err
		}
		return s.hasRolePermission(ctx, user.AdminUserRole, permissionName)
	}
	if account.Role == user.OwnerUserRole && account.OwnerID == nil {
		return s.storeBelongsToOwner(ctx, storeID, account.ID)
	}
	if account.OwnerID == nil {
		return false, nil
	}
	activeOwner, err := s.activeOwner(ctx, *account.OwnerID)
	if err != nil || !activeOwner {
		return false, err
	}
	var store Store
	err = s.db.WithContext(ctx).Where("id = ? AND owner_id = ? AND active = ?", storeID, *account.OwnerID, true).First(&store).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var assignment StoreRoleAssignment
	err = s.db.WithContext(ctx).Where("store_id = ? AND user_id = ?", storeID, userID).First(&assignment).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var count int64
	err = s.db.WithContext(ctx).Model(&StoreRolePermission{}).
		Where("store_id = ? AND role = ? AND name = ?", storeID, assignment.Role, permissionName).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) shopBelongsToOwner(ctx context.Context, shopID, ownerID uuid.UUID) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&Shop{}).
		Where("id = ? AND owner_id = ? AND status = ?", shopID, ownerID, LocationStatusActive).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) storeBelongsToOwner(ctx context.Context, storeID, ownerID uuid.UUID) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&Store{}).
		Where("id = ? AND owner_id = ? AND active = ?", storeID, ownerID, true).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) RemoveShopRole(ctx context.Context, actorID, shopID, targetID uuid.UUID) error {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	if err := s.userBelongsToOwner(ctx, ownerID, targetID); err != nil {
		return err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	var shop Shop
	if err := query.Where("id = ?", shopID).First(&shop).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if err := s.userBelongsToTenant(ctx, shop.OwnerID, targetID); err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target user.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", targetID, shop.OwnerID, true).First(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		result := tx.Where("shop_id = ? AND user_id = ?", shopID, targetID).Delete(&ShopRoleAssignment{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		now := time.Now().UTC()
		if err := tx.Where("owner_id = ? AND user_id = ? AND location_type = ? AND location_id = ?",
			shop.OwnerID, targetID, ShopLocation, shopID).Delete(&ProductPricePermission{}).Error; err != nil {
			return err
		}
		return tx.Model(&PriceChangeRequest{}).
			Where("owner_id = ? AND requested_by = ? AND location_type = ? AND location_id = ? AND status = ?",
				shop.OwnerID, targetID, ShopLocation, shopID, PriceRequestPending).
			Updates(map[string]any{
				"status": PriceRequestRejected, "reviewed_by": actorID, "reviewed_at": now,
				"review_note": "staff assignment removed",
			}).Error
	})
}

func (s *Service) RemoveStoreRole(ctx context.Context, actorID, storeID, targetID uuid.UUID) error {
	ownerID, err := s.ownerID(ctx, actorID)
	if err != nil {
		return err
	}
	if err := s.userBelongsToOwner(ctx, ownerID, targetID); err != nil {
		return err
	}
	query, err := s.ownerScopedQuery(ctx, s.db.WithContext(ctx), ownerID)
	if err != nil {
		return err
	}
	var store Store
	if err := query.Where("id = ?", storeID).First(&store).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if err := s.userBelongsToTenant(ctx, store.OwnerID, targetID); err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var target user.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND owner_id = ? AND active = ?", targetID, store.OwnerID, true).First(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		result := tx.Where("store_id = ? AND user_id = ?", storeID, targetID).Delete(&StoreRoleAssignment{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		now := time.Now().UTC()
		if err := tx.Where("owner_id = ? AND user_id = ? AND location_type = ? AND location_id = ?",
			store.OwnerID, targetID, StoreLocation, storeID).Delete(&ProductPricePermission{}).Error; err != nil {
			return err
		}
		return tx.Model(&PriceChangeRequest{}).
			Where("owner_id = ? AND requested_by = ? AND location_type = ? AND location_id = ? AND status = ?",
				store.OwnerID, targetID, StoreLocation, storeID, PriceRequestPending).
			Updates(map[string]any{
				"status": PriceRequestRejected, "reviewed_by": actorID, "reviewed_at": now,
				"review_note": "staff assignment removed",
			}).Error
	})
}

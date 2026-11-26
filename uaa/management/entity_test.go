package management

import (
	"sync"
	"testing"

	"github.com/geradseth/dukaFlow/uaa/user"
	"gorm.io/gorm/schema"
)

func TestLocationOwnerRelationsBelongToUser(t *testing.T) {
	tests := []struct {
		model        any
		relationName string
		table        string
		foreignKey   string
		referenceKey string
	}{
		{&Shop{}, "Owner", "users", "owner_id", "id"},
		{&Store{}, "Owner", "users", "owner_id", "id"},
		{&ShopRoleAssignment{}, "Shop", "shops", "shop_id", "id"},
		{&ShopRoleAssignment{}, "User", "users", "user_id", "id"},
		{&ShopRoleAssignment{}, "Assigner", "users", "assigned_by", "id"},
		{&StoreRoleAssignment{}, "Store", "stores", "store_id", "id"},
		{&StoreRoleAssignment{}, "User", "users", "user_id", "id"},
		{&StoreRoleAssignment{}, "Assigner", "users", "assigned_by", "id"},
		{&ShopRolePermission{}, "Shop", "shops", "shop_id", "id"},
		{&ShopRolePermission{}, "Permission", "permissions", "name", "name"},
		{&StoreRolePermission{}, "Store", "stores", "store_id", "id"},
		{&StoreRolePermission{}, "Permission", "permissions", "name", "name"},
		{&RolePermission{}, "Permission", "permissions", "permission_id", "id"},
	}

	for _, test := range tests {
		parsed, err := schema.Parse(test.model, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatalf("parse %T schema: %v", test.model, err)
		}
		relation, ok := parsed.Relationships.Relations[test.relationName]
		if !ok {
			t.Fatalf("%T has no %s relation", test.model, test.relationName)
		}
		if relation.Type != schema.BelongsTo {
			t.Errorf("%T %s relation type = %v, want belongs-to", test.model, test.relationName, relation.Type)
		}
		if relation.FieldSchema.Table != test.table {
			t.Errorf("%T %s relation references table %q, want %s", test.model, test.relationName, relation.FieldSchema.Table, test.table)
		}
		if len(relation.References) != 1 {
			t.Fatalf("%T %s relation has %d references, want 1", test.model, test.relationName, len(relation.References))
		}
		reference := relation.References[0]
		if reference.ForeignKey.DBName != test.foreignKey || reference.PrimaryKey.DBName != test.referenceKey {
			t.Errorf("%T %s relation maps %s to %s, want %s to %s", test.model, test.relationName, reference.ForeignKey.DBName, reference.PrimaryKey.DBName, test.foreignKey, test.referenceKey)
		}
	}
}

func TestIsAssignableRoleExcludesOwner(t *testing.T) {
	for _, role := range []user.UserRole{
		user.ShopKeeperUserRole,
		user.StoreKeeperUserRole,
		user.ManagerUserRole,
	} {
		if !IsAssignableRole(role) {
			t.Errorf("IsAssignableRole(%q) = false; want true", role)
		}
	}
	if IsAssignableRole(user.OwnerUserRole) {
		t.Fatal("owners must not be assigned as staff roles")
	}
}

func TestNormalizePermissionsRejectsDuplicateNames(t *testing.T) {
	_, err := normalizePermissions([]PermissionInput{
		{Name: "inventory.adjust", DisplayName: "Adjust inventory"},
		{Name: "inventory.adjust", DisplayName: "Adjust stock"},
	})
	if err == nil {
		t.Fatal("expected duplicate permission names to be rejected")
	}
}

package app

import (
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"path/filepath"
	"sslplatform/internal/platform/auth"
	"testing"
)

func TestRevokedBuiltinPermissionsStayRevoked(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "rbac.db")))
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := db.DB()
	defer conn.Close()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(db.AutoMigrate(&auth.Permission{}, &auth.Role{}, &auth.RolePermission{}))
	must(ensurePermissions(db))
	role := auth.Role{TenantID: 1, Code: auth.RoleViewer, BuiltIn: true, Name: "只读"}
	must(db.Create(&role).Error)
	must(syncBuiltinGrants(db))
	repo := auth.NewRepository(db)
	initial, err := repo.PermissionsOfRole(t.Context(), role.ID)
	must(err)
	if len(initial) < 2 {
		t.Fatal("初始授权缺失")
	}
	must(repo.ReplaceRolePermissions(t.Context(), role.ID, []uint{initial[0].ID}))
	must(syncBuiltinGrants(db))
	got, err := repo.PermissionsOfRole(t.Context(), role.ID)
	must(err)
	if len(got) != 1 || got[0].ID != initial[0].ID {
		t.Fatal("已撤销的权限被重新授予")
	}
}

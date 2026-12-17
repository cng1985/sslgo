package app

import (
	"encoding/json"
	"errors"
	"log/slog"
	"sslplatform/internal/modules/remote"
	"sslplatform/internal/platform/activity"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"sslplatform/internal/modules/certificate"
	"sslplatform/internal/modules/datasource"
	"sslplatform/internal/modules/monitor"
	"sslplatform/internal/modules/notify"
	"sslplatform/internal/modules/schedule"
	"sslplatform/internal/modules/task"
	"sslplatform/internal/platform/auth"
	"sslplatform/internal/platform/config"
	"sslplatform/internal/platform/database"
)

const schemaVersion = "0004"

// Bootstrap 迁移表结构并幂等初始化权限和管理员。构造函数不负责这件事。
func Bootstrap(db *gorm.DB, cfg *config.Config) (database.Ready, error) {
	if err := database.AutoMigrate(db, []any{
		&auth.Tenant{}, &remote.Server{},
		&auth.User{},
		&auth.LoginLog{}, &activity.Entry{},
		&monitor.Monitor{},
		&notify.Channel{}, &notify.Delivery{},
		&auth.Role{},
		&auth.Permission{},
		&auth.UserRole{},
		&auth.RolePermission{},
		&datasource.DataSource{},
		&certificate.Certificate{}, &certificate.Version{},
		&certificate.ETLJob{},
		&task.Task{},
		&schedule.Schedule{},
	}); err != nil {
		return database.Ready{}, err
	}
	if err := database.EncryptLegacy(db); err != nil {
		return database.Ready{}, err
	}
	var applied int64
	if err := db.Table("schema_migrations").Where("version=?", schemaVersion).Count(&applied).Error; err != nil {
		return database.Ready{}, err
	}
	if applied == 0 {
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := certificate.MigrateVersions(tx); err != nil {
				return err
			}
			return database.MarkSchema(tx, schemaVersion)
		}); err != nil {
			return database.Ready{}, err
		}
	}
	if err := task.RecoverInterrupted(db); err != nil {
		return database.Ready{}, err
	}
	slog.Info("数据库迁移完成")
	if err := ensurePermissions(db); err != nil {
		return database.Ready{}, err
	}
	if err := syncBuiltinGrants(db); err != nil {
		return database.Ready{}, err
	}
	var users int64
	if err := db.Model(&auth.User{}).Count(&users).Error; err != nil {
		return database.Ready{}, err
	}
	if users == 0 {
		if err := seedAdmin(db, cfg); err != nil {
			return database.Ready{}, err
		}
	}
	if cfg.Seed.BootstrapNginx {
		if err := bootstrapNginx(db, cfg); err != nil {
			return database.Ready{}, err
		}
	}
	return database.Ready{}, nil
}

func ensurePermissions(db *gorm.DB) error {
	for _, item := range auth.PermissionCatalog() {
		var existing auth.Permission
		err := db.Where("resource = ? AND action = ?", item.Resource, item.Action).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := db.Create(&item).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func syncBuiltinGrants(db *gorm.DB) error {
	var roles []auth.Role
	if err := db.Where("built_in = ?", true).Find(&roles).Error; err != nil {
		return err
	}
	var perms []auth.Permission
	if err := db.Find(&perms).Error; err != nil {
		return err
	}
	byKey := map[string]uint{}
	for _, perm := range perms {
		byKey[perm.Key()] = perm.ID
	}
	for _, role := range roles {
		if role.CustomGrants && role.Code != auth.RoleAdmin {
			continue
		}
		var existing []auth.RolePermission
		if err := db.Where("role_id = ?", role.ID).Find(&existing).Error; err != nil {
			return err
		}
		have := map[uint]struct{}{}
		for _, item := range existing {
			have[item.PermissionID] = struct{}{}
		}
		for key := range auth.BuiltinGrants(role.Code) {
			pid, ok := byKey[key]
			if !ok {
				continue
			}
			if _, ok := have[pid]; ok {
				continue
			}
			if err := db.Create(&auth.RolePermission{RoleID: role.ID, PermissionID: pid}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func seedAdmin(db *gorm.DB, cfg *config.Config) error {
	return db.Transaction(func(tx *gorm.DB) error {
		tenant := auth.Tenant{Name: "默认租户", Code: "default", Status: auth.StatusActive}
		if err := tx.Create(&tenant).Error; err != nil {
			return err
		}
		var perms []auth.Permission
		if err := tx.Find(&perms).Error; err != nil {
			return err
		}
		byKey := map[string]uint{}
		for _, p := range perms {
			byKey[p.Key()] = p.ID
		}
		roles := []auth.Role{
			{TenantID: tenant.ID, Code: auth.RoleAdmin, Name: "管理员", Description: "当前租户全部权限", BuiltIn: true},
			{TenantID: tenant.ID, Code: auth.RoleOperator, Name: "运维", Description: "单独申请或部署证书，并管理调度", BuiltIn: true},
			{TenantID: tenant.ID, Code: auth.RoleViewer, Name: "只读", Description: "查看证书、任务和流水线", BuiltIn: true},
		}
		for i := range roles {
			if err := tx.Create(&roles[i]).Error; err != nil {
				return err
			}
			grants := auth.BuiltinGrants(roles[i].Code)
			for key := range grants {
				pid, ok := byKey[key]
				if !ok {
					continue
				}
				if err := tx.Create(&auth.RolePermission{RoleID: roles[i].ID, PermissionID: pid}).Error; err != nil {
					return err
				}
			}
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(cfg.Seed.AdminPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		user := auth.User{
			TenantID:           tenant.ID,
			Username:           cfg.Seed.AdminUser,
			PasswordHash:       string(hash),
			DisplayName:        "管理员",
			Status:             auth.StatusActive,
			MustChangePassword: true,
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		if err := tx.Create(&auth.UserRole{UserID: user.ID, RoleID: roles[0].ID}).Error; err != nil {
			return err
		}
		slog.Info("已初始化默认租户和管理员", "username", user.Username, "tenant", tenant.Code)
		return nil
	})
}

func bootstrapNginx(db *gorm.DB, cfg *config.Config) error {
	var n int64
	if err := db.Model(&datasource.DataSource{}).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var tenant auth.Tenant
	if err := db.Where("code = ?", "default").First(&tenant).Error; err != nil {
		return err
	}
	acmeRaw, _ := json.Marshal(datasource.ACMEConfig{
		Email:        cfg.Seed.ACMEEmail,
		DirectoryURL: cfg.ACME.DirectoryURL,
	})
	nginxRaw, _ := json.Marshal(datasource.NginxConfig{
		NginxBin:       "/usr/sbin/nginx",
		ServiceManager: "signal",
		ServiceName:    "nginx",
		Action:         "restart",
		Webroot:        "/var/www/acme",
		CertDir:        "/usr/local/nginx/conf/certs",
		TestBefore:     true,
	})
	rows := []datasource.DataSource{
		{TenantID: tenant.ID, Name: "Let's Encrypt", Type: datasource.TypeACME, Description: "容器内默认 ACME 账户", ConfigJSON: string(acmeRaw), Status: datasource.StatusActive},
		{TenantID: tenant.ID, Name: "本机 Nginx", Type: datasource.TypeNginx, Description: "按域名覆盖证书文件后重启 Nginx，不修改配置", ConfigJSON: string(nginxRaw), Status: datasource.StatusActive},
	}
	return db.Create(&rows).Error
}

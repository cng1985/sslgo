package database

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	"gorm.io/gorm"
)

const prefix = "sealed:v1:"

type Cipher struct{ cipher.AEAD }

func (*Cipher) Name() string              { return "ssl-material" }
func (*Cipher) Initialize(*gorm.DB) error { return nil }

// 每个数据库独立密钥。已有密文时不得自动生成替代密钥。
func InstallKey(db *gorm.DB, path string) error {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if db.Migrator().HasTable("schema_migrations") {
			var n int64
			if e := db.Table("schema_migrations").Where("version = ?", "0004").Count(&n).Error; e != nil {
				return e
			}
			if n > 0 {
				return errors.New("缺少材料密钥，请恢复对应的 .material-key 文件")
			}
		}
		raw = make([]byte, 32)
		if _, err = rand.Read(raw); err != nil {
			return err
		}
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, err = f.Write(raw)
		if e = f.Close(); e != nil {
			return e
		}
	}
	if err != nil {
		return err
	}
	if len(raw) != 32 {
		return errors.New("材料密钥长度错误")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return err
	}
	a, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return err
	}
	return db.Use(&Cipher{a})
}
func material(db *gorm.DB, tenant uint, kind string) (*Cipher, []byte, error) {
	a, ok := db.Config.Plugins["ssl-material"].(*Cipher)
	if !ok || tenant == 0 {
		return nil, nil, errors.New("缺少材料密钥或租户")
	}
	return a, []byte(fmt.Sprintf("%d/%s", tenant, kind)), nil
}
func Seal(db *gorm.DB, tenant uint, kind string, s *string) error {
	if *s == "" {
		return nil
	}
	a, aad, e := material(db, tenant, kind)
	if e != nil {
		return e
	}
	*s = prefix + base64.StdEncoding.EncodeToString(a.Seal(nil, nil, []byte(*s), aad))
	return nil
}
func Unseal(db *gorm.DB, tenant uint, kind string, s *string) error {
	if *s == "" {
		return nil
	}
	a, aad, e := material(db, tenant, kind)
	if e != nil {
		return e
	}
	if !strings.HasPrefix(*s, prefix) {
		return errors.New("未迁移的明文材料")
	}
	data, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(*s, prefix))
	if e != nil {
		return e
	}
	raw, e := a.Open(nil, nil, data, aad)
	if e != nil {
		return errors.New("材料解密失败，请检查密钥")
	}
	*s = string(raw)
	return nil
}

func EncryptLegacy(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, v := range []struct{ table, col, kind string }{{"certificates", "key_pem", "certificate"}, {"datasources", "config_json", "datasource"}} {
			var rows []struct {
				ID, TenantID uint
				Value        string
			}
			if err := tx.Table(v.table).Select("id,tenant_id," + v.col + " AS value").Where(v.col + " <> ''").Find(&rows).Error; err != nil {
				return err
			}
			for _, r := range rows {
				if strings.HasPrefix(r.Value, prefix) {
					if err := Unseal(tx, r.TenantID, v.kind, &r.Value); err != nil {
						return err
					}
					continue
				}
				if err := Seal(tx, r.TenantID, v.kind, &r.Value); err != nil {
					return err
				}
				if err := tx.Table(v.table).Where("tenant_id=? AND id=?", r.TenantID, r.ID).UpdateColumn(v.col, r.Value).Error; err != nil {
					return err
				}
			}
		}
		for _, v := range []struct{ table, col, kind string }{{"versions", "key_pem", "version"}, {"remote_servers", "private_key", "ssh"}} {
			if !tx.Migrator().HasTable(v.table) {
				continue
			}
			rows, err := tx.Table(v.table).Select("tenant_id," + v.col).Rows()
			if err != nil {
				return err
			}
			for rows.Next() {
				var tenant uint
				var sealed string
				if err := rows.Scan(&tenant, &sealed); err != nil {
					rows.Close()
					return err
				}
				if err := Unseal(tx, tenant, v.kind, &sealed); err != nil {
					rows.Close()
					return err
				}
			}
			if err := rows.Close(); err != nil {
				return err
			}
			if err := rows.Err(); err != nil {
				return err
			}
		}
		return nil
	})
}

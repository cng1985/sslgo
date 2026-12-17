package app_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"
	"os"
	"sslplatform/internal/modules/certificate"
	"strings"
	"testing"
)

func verifyOperations(t *testing.T, db *gorm.DB, base, admin, viewer, other string, job, nginx any, bin string) {
	t.Helper()
	type M = map[string]any
	post := func(path, token string, in M, code int) M {
		t.Helper()
		return mustPost(t, base, "/api/v1/"+path, token, in, code)
	}
	var count int64
	if err := db.Table("schedules").Where("etl_job_id=? AND enabled=1 AND cron=?", job, "15 3 * * *").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("自动续期计划 %d %v", count, err)
	}
	for _, path := range []string{"audit/list", "delivery/list", "remote/list", "certificate/import", "certificate/rollback"} {
		post(path, viewer, M{}, 403)
	}
	post("delivery/list", admin, M{}, 200)
	cert1, key1, err := certificate.MintSelfSigned([]string{"demo.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	cert2, key2, err := certificate.MintSelfSigned([]string{"demo.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	in := M{"name": "demo", "certPem": cert1, "keyPem": key2, "nginxDataSourceId": nginx}
	post("certificate/import", admin, in, 400)
	in["keyPem"] = key1
	first := decodeData(t, post("certificate/import", admin, in, 200))
	id := M{"id": first["id"]}
	post("certificate/apply", admin, id, 400)
	post("certificate/deploy", admin, id, 200)
	in["id"], in["certPem"], in["keyPem"] = first["id"], cert2, key2
	post("certificate/import", other, in, 404)
	second := decodeData(t, post("certificate/import", admin, in, 200))
	if second["fingerprint"] == first["fingerprint"] {
		t.Fatal("版本未更新")
	}
	rows := post("certificate/versions", admin, id, 200)["data"].([]any)
	if len(rows) != 2 || strings.Contains(mustJSON(rows), "PRIVATE KEY") {
		t.Fatal("版本列表异常")
	}
	post("certificate/versions", other, id, 404)
	old := M{"id": first["id"], "versionId": rows[1].(M)["id"], "format": "nginx"}
	post("certificate/rollback", other, old, 404)
	archive := decodeData(t, post("certificate/download", admin, old, 200))
	if !bytes.Equal(unzipDownload(t, archive)["demo.example.com.pem"], []byte(cert1)) {
		t.Fatal("下载版本不正确")
	}
	post("certificate/import", admin, M{"name": "zip", "format": "zip", "content": archive["contentBase64"]}, 200)
	out := decodeData(t, post("certificate/rollback", admin, old, 200))
	if out["fingerprint"] != first["fingerprint"] {
		t.Fatal("回滚失败")
	}
	pfx := unzipDownload(t, decodeData(t, post("certificate/download", admin, M{"id": first["id"], "format": "iis", "password": "localTest123"}, 200)))
	p := M{"name": "pfx", "format": "pfx", "content": base64.StdEncoding.EncodeToString(pfx["certificate.pfx"])}
	post("certificate/import", admin, p, 400)
	p["password"] = "localTest123"
	post("certificate/import", admin, p, 200)
	for table, col := range map[string]string{"certificates": "key_pem", "versions": "key_pem", "datasources": "config_json"} {
		var value string
		if err := db.Table(table).Select(col).Where(col + " <> ''").Row().Scan(&value); err != nil || !strings.HasPrefix(value, "sealed:v1:") {
			t.Fatalf("%s 材料未加密 %v", table, err)
		}
	}
	log := post("audit/list", admin, M{"keyword": "certificate/rollback", "success": true}, 200)
	if log["total"] != float64(1) || strings.Contains(mustJSON(log), "PRIVATE KEY") {
		t.Fatal(log)
	}
	if post("audit/list", other, M{"keyword": "certificate/rollback", "success": true}, 200)["total"] != float64(0) {
		t.Fatal("跨租户日志")
	}
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := ssh.MarshalPrivateKey(private, "test")
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	remote := M{"host": "127.0.0.1", "site": "other.example.com", "port": 22, "name": "test", "privateKey": string(pem.EncodeToMemory(encoded)), "user": "deploy", "fingerprint": ssh.FingerprintSHA256(sshPub)}
	post("remote/save", admin, remote, 400)
	remote["host"] = "8.8.8.8"
	saved := decodeData(t, post("remote/save", admin, remote, 200))
	if strings.Contains(mustJSON(saved), "PRIVATE KEY") {
		t.Fatal("不应回显 SSH 私钥")
	}
	remote["id"] = saved["id"]
	delete(remote, "privateKey")
	remote["name"] = "changed"
	post("remote/save", admin, remote, 200)
	post("remote/save", other, remote, 404)
	post("remote/delete", other, remote, 404)
	post("remote/deploy", admin, M{"id": saved["id"], "certificateId": first["id"]}, 400)
	remote["port"] = 2022
	post("remote/save", admin, remote, 400)
	var secret string
	if err = db.Table("remote_servers").Select("private_key").Row().Scan(&secret); err != nil || !strings.HasPrefix(secret, "sealed:v1:") {
		t.Fatal("SSH 私钥未加密")
	}
	post("remote/delete", admin, remote, 200)
	var before int64
	if err = db.Table("versions").Where("certificate_id=(SELECT certificate_id FROM etl_jobs WHERE id=?)", job).Count(&before).Error; err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	failed := decodeData(t, post("etlJob/execute", admin, M{"id": job, "force": true, "deploy": true}, 200))
	if waitTask(t, base, admin, failed["id"])["status"] != "failed" {
		t.Fatal("未识别部署失败")
	}
	var n int64
	if err = db.Table("versions").Where("certificate_id=(SELECT certificate_id FROM etl_jobs WHERE id=?)", job).Count(&n).Error; err != nil || n != before+1 {
		t.Fatal(n, err)
	}
}

package app_test

import "testing"

func checkRBAC(t *testing.T, base, admin, viewer, other string) {
	type M = map[string]any
	post := func(path, token string, params M, want int) M {
		t.Helper()
		return mustPost(t, base, "/api/v1/"+path, token, params, want)
	}
	ids := M{}
	for _, item := range post("role/permissionList", admin, M{}, 200)["data"].([]any) {
		p := item.(M)
		ids[p["resource"].(string)+":"+p["action"].(string)] = p["id"]
	}
	builtin := M{}
	for _, item := range post("role/list", admin, M{}, 200)["data"].([]any) {
		r := item.(M)
		builtin[r["code"].(string)] = r["id"]
	}
	self := decodeData(t, post("auth/profile", admin, M{}, 200))["user"].(M)["id"]
	post("user/assignRole", admin, M{"userId": self, "roleIds": []any{}}, 400)
	post("role/delete", admin, M{"id": builtin["viewer"]}, 400)
	post("role/grant", admin, M{"roleId": builtin["admin"], "permissionIds": []any{}}, 400)
	post("role/create", viewer, M{"code": "rbac", "name": "test"}, 403)
	create := func(code string) any {
		return decodeData(t, post("role/create", admin, M{"code": code, "name": code}, 200))["id"]
	}
	limited := create("limited")
	extra := create("extra")
	post("role/update", admin, M{"id": limited, "name": "任务管理"}, 200)
	post("role/delete", other, M{"id": limited}, 404)
	grant := func(token string, id any, want int, keys ...string) {
		p := []any{}
		for _, k := range keys {
			if ids[k] == nil {
				t.Fatalf("缺少权限 %s", k)
			}
			p = append(p, ids[k])
		}
		post("role/grant", token, M{"roleId": id, "permissionIds": p}, want)
	}
	grant(other, limited, 404, "task:list")
	grant(admin, limited, 200, "task:list", "task:list", "user:assignRole", "user:create", "user:update", "role:grant", "query:list")
	grant(admin, extra, 200, "monitor:list")
	post("role/grant", admin, M{"roleId": limited, "permissionIds": []int{0}}, 400)
	post("role/grant", admin, M{"roleId": limited}, 400)
	post("role/grant", admin, M{"roleId": limited, "permissionIds": []int{999999}}, 400)
	account := M{"username": "rbacTest", "password": "TestRole123!"}
	post("user/create", other, M{"username": "outsider", "password": "TestRole123!", "roleIds": []any{limited}}, 400)
	uid := decodeData(t, post("user/create", admin, M{"username": account["username"], "password": account["password"], "roleIds": []any{limited, extra, limited}}, 200))["id"]
	token := decodeData(t, post("auth/login", "", account, 200))["token"].(string)
	post("monitor/list", token, M{}, 200)
	post("task/list", token, M{}, 200)
	post("query/list", token, M{"model": "pageTask"}, 200)
	post("query/list", token, M{"model": "pageUser"}, 403)
	post("role/delete", admin, M{"id": limited}, 409)
	post("user/assignRole", token, M{"userId": uid, "roleIds": []any{builtin["admin"]}}, 403)
	post("user/assignRole", token, M{"userId": self, "roleIds": []any{limited}}, 403)
	post("user/update", token, M{"id": self, "displayName": "denied"}, 403)
	post("user/create", token, M{"username": "denied", "password": "TestRole123!", "roleIds": []any{builtin["admin"]}}, 403)
	grant(token, limited, 403, "certificate:download")
	grant(token, builtin["operator"], 403, "task:list")
	grant(admin, extra, 200)
	post("monitor/list", token, M{}, 403)
	post("task/list", token, M{}, 200)
	post("user/assignRole", admin, M{"userId": uid, "roleIds": []any{}}, 200)
	post("task/list", token, M{}, 403)
	post("auth/profile", token, M{}, 200)
	post("role/delete", admin, M{"id": limited}, 200)
	post("role/detail", admin, M{"id": limited}, 404)
	post("role/delete", admin, M{"id": extra}, 200)
}

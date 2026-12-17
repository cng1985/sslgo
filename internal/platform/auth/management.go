package auth

import (
	"context"

	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
	"sslplatform/internal/platform/response"
)

// 将授权范围校验和变更放在同一事务，避免并发移除最后一名管理员。
func manage[T any](s *Resource, ctx context.Context, scope domain.Scope, key string, fn func(*Resource) (*T, error)) (*T, error) {
	var result *T
	err := s.repo.transaction(ctx, func(repo *Repository) error {
		owned, admin, err := repo.PermissionKeys(ctx, scope.UserID)
		if err != nil {
			return err
		}
		if _, ok := owned[key]; !admin && !ok {
			return apperror.New(403, "没有操作权限")
		}
		worker := &Resource{repo: repo, cfg: s.cfg, access: &authority{owned, admin}}
		result, err = fn(worker)
		return err
	})
	return result, err
}

type authority struct {
	owned map[string]struct{}
	admin bool
}

func (a *authority) checkPermissions(perms []Permission) error {
	if a.admin {
		return nil
	}
	for _, p := range perms {
		if _, ok := a.owned[p.Key()]; !ok {
			return apperror.New(403, "只能管理本人权限范围内的授权")
		}
	}
	return nil
}

func (s *Resource) checkRoles(ctx context.Context, roles []Role) error {
	if s.access.admin {
		return nil
	}
	for _, role := range roles {
		if role.Code == RoleAdmin {
			return apperror.New(403, "只有管理员可管理管理员角色或账号")
		}
		perms, err := s.repo.PermissionsOfRole(ctx, role.ID)
		if err != nil {
			return err
		}
		if err = s.access.checkPermissions(perms); err != nil {
			return err
		}
	}
	return nil
}

func (s *Resource) checkTarget(ctx context.Context, id uint) error {
	roles, err := s.repo.RolesOfUser(ctx, id)
	if err != nil {
		return err
	}
	return s.checkRoles(ctx, roles)
}

type RoleDeleteRequest struct {
	ID uint `json:"id"`
}

func (s *Resource) DeleteRole(ctx context.Context, in *RoleDeleteRequest) (response.Response[Deleted], error) {
	var empty response.Response[Deleted]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	if in == nil || in.ID == 0 {
		return empty, apperror.New(400, "缺少角色编号")
	}
	out, err := manage(s, ctx, scope, "role:delete", func(tx *Resource) (*Deleted, error) {
		role, err := tx.repo.GetRole(ctx, scope.TenantID, in.ID)
		if err != nil {
			return nil, err
		}
		if role.BuiltIn || isBuiltIn(role.Code) {
			return nil, apperror.New(400, "内置角色不可删除")
		}
		if err = tx.checkRoles(ctx, []Role{*role}); err != nil {
			return nil, err
		}
		return &Deleted{ID: in.ID}, tx.repo.deleteRole(ctx, scope.TenantID, in.ID)
	})
	if err != nil {
		return empty, err
	}
	return response.Success(*out), nil
}

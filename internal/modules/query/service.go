package query

import (
	"context"

	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
	"sslplatform/internal/platform/middleware"
)

type Resource struct {
	repo     *Repository
	identity middleware.Identity
}

func NewResource(repo *Repository, identity middleware.Identity) *Resource {
	return &Resource{repo: repo, identity: identity}
}

// 通用查询必须同时具备目标资源的读取权限，别名走同一检查。
func (s *Resource) authorize(ctx context.Context, model string) error {
	scope, err := domain.Must(ctx)
	if err != nil {
		return err
	}
	key := canonicalModel(model)
	if _, ok := s.repo.specs[key]; !ok {
		return apperror.New(400, "不支持的查询模型")
	}
	allowed, err := s.identity.Allowed(ctx, scope.UserID, key, "list")
	if err != nil {
		return err
	}
	if !allowed {
		return apperror.New(403, "无权查看该资源")
	}
	return nil
}

func (s *Resource) search(ctx context.Context, tenantID uint, req SearchRequest) ([]map[string]any, int, int, int64, error) {
	if err := s.authorize(ctx, req.Model); err != nil {
		return nil, 0, 0, 0, err
	}
	return s.repo.Search(ctx, tenantID, req)
}

func (s *Resource) list(ctx context.Context, tenantID uint, req ListRequest) ([]map[string]any, int, int, int64, error) {
	if err := s.authorize(ctx, req.Model); err != nil {
		return nil, 0, 0, 0, err
	}
	return s.repo.List(ctx, tenantID, req)
}

func (s *Resource) one(ctx context.Context, tenantID uint, req OneRequest) (map[string]any, error) {
	if err := s.authorize(ctx, req.Model); err != nil {
		return nil, err
	}
	return s.repo.One(ctx, tenantID, req)
}

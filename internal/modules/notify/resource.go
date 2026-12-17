package notify

import (
	"context"
	"errors"
	"time"

	"sslplatform/internal/platform/config"
	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
	"sslplatform/internal/platform/response"
)

type Resource struct {
	repo    *Repository
	keys    vault
	deliver func(context.Context, Channel, credentials, Event) error
}

func NewResource(r *Repository, cfg *config.Config) *Resource {
	return &Resource{repo: r, keys: vault{path: cfg.Database.Path + ".notify-key"}, deliver: send}
}

func (s *Resource) List(ctx context.Context, _ *Request) (response.Response[[]Channel], error) {
	scope, err := domain.Must(ctx)
	if err != nil {
		return response.Response[[]Channel]{}, err
	}
	rows, err := s.repo.list(ctx, scope.TenantID)
	return response.Success(rows), err
}

func (s *Resource) Save(ctx context.Context, in *Request) (response.Response[Channel], error) {
	var empty response.Response[Channel]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	if in == nil {
		return empty, apperror.New(400, "请求不能为空")
	}
	row := Channel{TenantID: scope.TenantID}
	var cred credentials
	if in.ID != 0 {
		row, err = s.repo.get(ctx, scope.TenantID, in.ID)
		if err != nil {
			return empty, err
		}
		cred, err = s.keys.open(row)
		if err != nil {
			return empty, apperror.New(500, "无法解密，请检查通知密钥文件")
		}
	}
	if err = configure(&row, in, &cred); err != nil {
		return empty, err
	}
	row.Ciphertext, err = s.keys.seal(row, cred)
	if err != nil {
		return empty, apperror.New(500, "无法加密，请检查通知密钥文件")
	}
	if err = s.repo.save(ctx, &row); err != nil {
		return empty, err
	}
	return response.Success(row), nil
}

func (s *Resource) Delete(ctx context.Context, in *Request) (response.Response[uint], error) {
	scope, err := domain.Must(ctx)
	if err != nil {
		return response.Response[uint]{}, err
	}
	if in == nil || in.ID == 0 {
		return response.Response[uint]{}, apperror.New(400, "缺少渠道 ID")
	}
	return response.Success(in.ID), s.repo.remove(ctx, scope.TenantID, in.ID)
}

func (s *Resource) Test(ctx context.Context, in *Request) (response.Response[uint], error) {
	var empty response.Response[uint]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	if in == nil || in.ID == 0 {
		return empty, apperror.New(400, "缺少渠道 ID")
	}
	row, err := s.repo.get(ctx, scope.TenantID, in.ID)
	if err != nil {
		return empty, err
	}
	err = s.dispatch(ctx, row, Event{Status: "test", CheckedAt: time.Now(), Message: "通知渠道连通性测试"})
	if err != nil {
		return empty, apperror.New(502, err.Error())
	}
	return response.Success(in.ID), nil
}

func (s *Resource) dispatch(ctx context.Context, c Channel, e Event) error {
	cred, err := s.keys.open(c)
	if err == nil {
		err = s.deliver(ctx, c, cred, e)
	} else {
		err = errors.New("无法解密通知渠道")
	}
	result := "已发送"
	if err != nil {
		result = err.Error()
	}
	if e.Status == "test" {
		result = "测试：" + result
	}
	if dbErr := s.repo.record(ctx, c, result, e, err == nil); dbErr != nil && err == nil {
		return errors.New("发送成功，但保存结果失败")
	}
	return err
}

package monitor

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
	"sslplatform/internal/platform/netguard"
	"sslplatform/internal/platform/response"
)

type Resource struct {
	repo   *Repository
	probe  func(context.Context, Settings) Result
	slots  chan struct{}
	active sync.Map
}

func NewResource(repo *Repository) *Resource {
	return &Resource{repo: repo, probe: inspect, slots: make(chan struct{}, 4)}
}

func (s *Resource) List(ctx context.Context, in *Search) (response.PageResponse[Monitor], error) {
	scope, err := domain.Must(ctx)
	if err != nil {
		return response.PageResponse[Monitor]{}, err
	}
	if in == nil {
		in = &Search{}
	}
	return s.repo.list(ctx, scope.TenantID, *in)
}

func (s *Resource) Save(ctx context.Context, in *Request) (response.Response[Monitor], error) {
	var empty response.Response[Monitor]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	if in == nil {
		return empty, apperror.New(400, "请求不能为空")
	}
	cfg := in.Settings
	cfg.Host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(cfg.Host), "."))
	if !netguard.ValidHost(cfg.Host) {
		return empty, apperror.New(400, "请输入完整公网域名，不含协议、端口或路径")
	}
	if cfg.WarnDays < 1 || cfg.WarnDays > 365 || cfg.IntervalMinutes < 5 || cfg.IntervalMinutes > 1440 {
		return empty, apperror.New(400, "提醒天数应为 1–365，检查间隔应为 5–1440 分钟")
	}
	row := Monitor{TenantID: scope.TenantID}
	if in.ID != 0 {
		row, err = s.repo.get(ctx, scope.TenantID, in.ID)
		if err != nil {
			return empty, err
		}
	}
	previous := row.Status
	row.Settings = cfg
	row.Result = Result{Status: "disabled"}
	row.CheckedAt = nil
	row.NextCheck = nil
	if cfg.Enabled {
		now := time.Now()
		row.Status = "pending"
		row.NextCheck = &now
	}
	if in.ID == 0 {
		err = s.repo.create(ctx, &row)
	} else {
		err = s.repo.update(ctx, &row, previous)
	}
	if err != nil {
		return empty, err
	}
	return response.Success(row), nil
}

func (s *Resource) Delete(ctx context.Context, in *Request) (response.Response[uint], error) {
	scope, err := domain.Must(ctx)
	if in == nil || in.ID == 0 {
		return response.Response[uint]{}, apperror.New(400, "需要监控 ID")
	}
	if err == nil {
		err = s.repo.remove(ctx, scope.TenantID, in.ID)
	}
	if err != nil {
		return response.Response[uint]{}, err
	}
	return response.Success(in.ID), nil
}

func (s *Resource) Check(ctx context.Context, in *Request) (response.Response[Monitor], error) {
	var empty response.Response[Monitor]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	if in == nil || in.ID == 0 {
		return empty, apperror.New(400, "需要监控 ID")
	}
	row, err := s.repo.get(ctx, scope.TenantID, in.ID)
	if err != nil {
		return empty, err
	}
	if err = s.run(ctx, &row); err != nil {
		return empty, err
	}
	return response.Success(row), nil
}

func (s *Resource) run(ctx context.Context, row *Monitor) error {
	if !row.Enabled {
		return apperror.New(400, "请先启用监控")
	}
	if _, busy := s.active.LoadOrStore(row.ID, true); busy {
		return apperror.New(409, "正在检查，请稍后刷新")
	}
	defer s.active.Delete(row.ID)
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	previous := row.Status
	row.Result = s.probe(ctx, row.Settings)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	now := time.Now()
	next := now.Add(time.Duration(row.IntervalMinutes) * time.Minute)
	row.CheckedAt = &now
	row.NextCheck = &next
	return s.repo.update(ctx, row, previous)
}

func (s *Resource) sweep(ctx context.Context) {
	rows, err := s.repo.due(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("读取证书监控失败", "err", err)
		}
		return
	}
	var wg sync.WaitGroup
	for i := range rows {
		wg.Add(1)
		go func() {
			defer wg.Done()
			row := &rows[i]
			if err := s.run(ctx, row); err != nil && ctx.Err() == nil && !apperror.IsCode(err, 409) {
				slog.Error("证书监控执行失败", "id", row.ID, "err", err)
			}
		}()
	}
	wg.Wait()
}

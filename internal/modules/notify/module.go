package notify

import (
	"context"
	"log/slog"
	"time"

	"go.uber.org/fx"

	"sslplatform/internal/platform/database"
	"sslplatform/internal/platform/errors"
)

var Module = fx.Module("notify", fx.Provide(NewRepository, NewResource), fx.Invoke(RegisterRouter, start))

func (s *Resource) process(ctx context.Context) (bool, error) {
	job, found, err := s.repo.claim(ctx)
	if err != nil || !found {
		return false, err
	}
	c, err := s.repo.get(ctx, job.TenantID, job.ChannelID)
	if err == nil && c.Enabled {
		err = s.dispatch(ctx, c, job.Event)
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	retry := err != nil && !apperror.IsCode(err, 404)
	return true, s.repo.finish(ctx, job, retry)
}

func start(lc fx.Lifecycle, s *Resource, _ database.Ready) {
	var cancel context.CancelFunc
	done := make(chan struct{})
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			var channels []Channel
			if err := s.repo.db.Find(&channels).Error; err != nil {
				return err
			}
			for _, row := range channels {
				if _, err := s.keys.open(row); err != nil {
					return apperror.New(500, "通知凭据解密失败，请恢复匹配的 .notify-key 文件")
				}
			}
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.Background())
			go func() {
				defer close(done)
				ticker := time.NewTicker(3 * time.Second)
				defer ticker.Stop()
				for ctx.Err() == nil {
					found, err := s.process(ctx)
					if err != nil && ctx.Err() == nil {
						slog.Error("处理通知队列失败", "err", err)
					}
					if found && err == nil {
						continue
					}
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
					}
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			cancel()
			select {
			case <-done:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	})
}

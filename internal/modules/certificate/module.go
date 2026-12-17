package certificate

import (
	"context"
	"go.uber.org/fx"
	"log/slog"
	"sslplatform/internal/platform/database"
	"time"
)

var Module = fx.Module(
	"etl",
	fx.Provide(
		NewRepository,
		NewIssuer,
		NewDeployer,
		NewResource,
		NewController,
	),
	fx.Invoke(
		RegisterRouter, startRetries,
	),
)

func startRetries(lc fx.Lifecycle, s *Resource, _ database.Ready) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lc.Append(fx.Hook{OnStart: func(context.Context) error {
		go func() {
			defer close(done)
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					ids, err := s.repo.retryDue(ctx)
					if err != nil {
						slog.Error("读取续期重试失败", "err", err)
						continue
					}
					for _, id := range ids {
						go s.finish(id)
					}
				}
			}
		}()
		return nil
	}, OnStop: func(stop context.Context) error {
		cancel()
		select {
		case <-done:
			return nil
		case <-stop.Done():
			return stop.Err()
		}
	}})
}

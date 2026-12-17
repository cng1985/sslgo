package monitor

import (
	"context"
	"time"

	"go.uber.org/fx"

	"sslplatform/internal/platform/database"
)

var Module = fx.Module("monitor", fx.Provide(NewRepository, NewResource), fx.Invoke(RegisterRouter, start))

func start(lc fx.Lifecycle, s *Resource, _ database.Ready) {
	var cancel context.CancelFunc
	done := make(chan struct{})
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			var ctx context.Context
			ctx, cancel = context.WithCancel(context.Background())
			go func() {
				defer close(done)
				ticker := time.NewTicker(15 * time.Second)
				defer ticker.Stop()
				for {
					s.sweep(ctx)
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

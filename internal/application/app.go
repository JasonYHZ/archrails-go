package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	noteactions "go-framework/internal/containers/notes/actions"
	notetasks "go-framework/internal/containers/notes/tasks"
	notehttp "go-framework/internal/containers/notes/ui/http"
	inboundhttp "go-framework/internal/infrastructure/adapters/inbound/http"
	"go-framework/internal/infrastructure/adapters/outbound/memory"
	"go-framework/internal/infrastructure/adapters/outbound/system"
	pgadapter "go-framework/internal/infrastructure/persistence/postgres/adapter"
	"go-framework/internal/ship/contracts/ports"
)

// App 持有完整装配后的 HTTP 服务与底层资源关闭回调。
type App struct {
	cfg     Config
	logger  *slog.Logger
	handler stdhttp.Handler
	cleanup func()
}

// NewApp 完成全链路显式依赖装配；PostgreSQL 连接池采用延迟建连，启动时不执行迁移或业务写入。
func NewApp(ctx context.Context, cfg Config, logger *slog.Logger) (*App, error) {
	if logger == nil {
		logger = slog.Default()
	}

	store, probe, cleanup, err := wireStorage(ctx, cfg)
	if err != nil {
		return nil, err
	}

	clock := system.NewClock()
	ids := system.NewRandomIDGenerator()

	prepareTask := notetasks.NewPrepareNoteTask(clock, ids)
	createNote := noteactions.NewCreateNoteAction(prepareTask, store)
	getNote := noteactions.NewGetNoteAction(store)
	listNotes := noteactions.NewListNotesAction(store)
	archiveNote := noteactions.NewArchiveNoteAction(store, clock)

	router, api := inboundhttp.NewRouterAndAPI(
		"Go Framework 示例 API",
		"0.1.0",
		"基于 Porto 架构与强 CI 门禁的 Go 工程模板接口文档。",
	)

	healthHandler := inboundhttp.NewHealthHandler(probe)
	healthHandler.RegisterRoutes(api)

	noteHandler := notehttp.NewNoteHandler(createNote, getNote, listNotes, archiveNote, inboundhttp.MapError)
	noteHandler.RegisterRoutes(api)

	return &App{
		cfg:     cfg,
		logger:  logger,
		handler: router,
		cleanup: cleanup,
	}, nil
}

func wireStorage(ctx context.Context, cfg Config) (ports.NoteStore, ports.HealthProbe, func(), error) {
	if cfg.StorageMode == StorageModeMemory {
		store := memory.NewNoteStore()
		probe := system.NewStaticHealthProbe([]ports.ComponentHealth{{
			Name:   "memory-store",
			Up:     true,
			Detail: "isolated in-memory mode",
		}})
		return store, probe, func() {}, nil
	}

	poolCfg, err := pgxpool.ParseConfig(cfg.PostgresDSN)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("parse postgres dsn: %w", err)
	}
	poolCfg.MinConns = 0

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("create postgres pool: %w", err)
	}

	store := pgadapter.NewPostgresNoteStore(pool)
	probe := system.NewPostgresHealthProbe(pool, cfg.HealthTimeout)
	return store, probe, pool.Close, nil
}

// Handler 返回装配好的根 HTTP Handler，便于集成测试复用。
func (a *App) Handler() stdhttp.Handler {
	return a.handler
}

// Close 释放已装配的基础设施资源。
func (a *App) Close() {
	if a.cleanup != nil {
		a.cleanup()
	}
}

// Run 启动 HTTP 服务并在上下文取消时执行优雅停机。
func (a *App) Run(ctx context.Context) error {
	defer a.Close()

	srv := &stdhttp.Server{
		Addr:              a.cfg.HTTPAddr,
		Handler:           a.handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		a.logger.Info("http server listening", "addr", a.cfg.HTTPAddr, "storageMode", a.cfg.StorageMode)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, stdhttp.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.ShutdownTimeout)
		defer cancel()
		a.logger.Info("shutting down http server")
		return srv.Shutdown(shutdownCtx)
	}
}

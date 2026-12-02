package http

import (
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// NewRouterAndAPI 创建带基础安全/恢复中间件的 chi 路由器及中文 OpenAPI 3.1 Huma API。
func NewRouterAndAPI(title, version, description string) (*chi.Mux, huma.API) {
	router := chi.NewMux()
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)
	router.Use(middleware.Timeout(30 * time.Second))

	cfg := huma.DefaultConfig(title, version)
	cfg.Info.Description = description
	api := humachi.New(router, cfg)
	return router, api
}

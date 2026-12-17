package thirdpartyapi

import (
	"context"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

// Server 是第三方信息交换域 HTTP 接口层（第 2b 步自 internal/httpapi
// 搬出）。本域无独立 store/service 层、无旧版兼容入口，handler 直连
// integration.ThirdPartyExchangeClient 适配器；currentUserFromToken/logger
// 由装配方注入，签名与原 httpapi.Server 方法一致。
type Server struct {
	client               integration.ThirdPartyExchangeClient
	currentUserFromToken func(context.Context, string) (model.User, bool)
	logger               *zap.Logger
}

// New 构造第三方信息交换 API 服务；client 为 nil 时使用禁用适配器
// （与原 httpapi normalizedAdapters 语义一致，返回外部系统不可用），
// currentUserFromToken/logger 为 nil 时使用安全默认。
func New(client integration.ThirdPartyExchangeClient, currentUserFromToken func(context.Context, string) (model.User, bool), logger *zap.Logger) *Server {
	if client == nil {
		client = integration.NewDisabledAdapters().ThirdParty
	}
	if currentUserFromToken == nil {
		currentUserFromToken = func(context.Context, string) (model.User, bool) { return model.User{}, false }
	}
	return &Server{client: client, currentUserFromToken: currentUserFromToken, logger: logger}
}

// RegisterProjectRoutes 注册项目级第三方信息交换路由（原
// registerThirdPartyExchangeRoutes，挂在 /api/v1/projects/{projectId}
// 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerThirdPartyExchangeRoutes(project)
}

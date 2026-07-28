// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：not_menu_iframe_print.go
// 功能说明：负责非菜单内嵌页面打印相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// registerNotMenuIframePrintRoutes 注册非菜单内嵌页面打印相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerNotMenuIframePrintRoutes(project chi.Router) {
	// 路由 /not-menu-iframe-print/capability：由内嵌页面打印能力状态处理，并按请求方法分派查询或变更操作。
	project.Handle("/not-menu-iframe-print/capability", http.HandlerFunc(s.apiProjectIframePrintCapability))
}

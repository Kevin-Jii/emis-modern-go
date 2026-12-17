package equipmentapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/equipment"
	"emis-unified-go/internal/model"
)

// Server 是设备域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// currentUser/audit 由装配方注入，签名与原 httpapi.Server 方法一致。
type Server struct {
	service     *equipment.Service
	currentUser func(*http.Request) (model.User, bool)
	audit       func(*http.Request, model.User, string, string, string)
}

// New 构造设备 API 服务；currentUser/audit 为 nil 时使用安全默认
// （currentUser 恒返回未登录，audit 空操作）。
func New(service *equipment.Service, currentUser func(*http.Request) (model.User, bool), audit func(*http.Request, model.User, string, string, string)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	if audit == nil {
		audit = func(*http.Request, model.User, string, string, string) {}
	}
	return &Server{service: service, currentUser: currentUser, audit: audit}
}

// RegisterProjectRoutes 注册项目级设备路由（原 httpapi/router.go 内联 9 条，
// 挂在 /api/v1/projects/{projectId} 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	project.Handle("/equipment/devices", http.HandlerFunc(s.apiProjectEquipmentDevices))
	project.Handle("/equipment/devices/{deviceId}", http.HandlerFunc(s.apiProjectEquipmentDevices))
	project.Handle("/equipment/devices/{deviceId}/loans", http.HandlerFunc(s.apiProjectEquipmentDeviceLoans))
	project.Handle("/equipment/devices/{deviceId}/loans/{loanId}/return", http.HandlerFunc(s.apiProjectEquipmentLoanReturn))
	project.Handle("/equipment/loans", http.HandlerFunc(s.apiProjectEquipmentLoans))
	project.Handle("/equipment/devices/{deviceId}/repairs", http.HandlerFunc(s.apiProjectEquipmentDeviceRepairs))
	project.Handle("/equipment/devices/{deviceId}/repairs/{repairId}/complete", http.HandlerFunc(s.apiProjectEquipmentRepairComplete))
	project.Handle("/equipment/repairs", http.HandlerFunc(s.apiProjectEquipmentRepairs))
	project.Handle("/equipment/borrower-lookup", http.HandlerFunc(s.apiProjectEquipmentBorrowerLookup))
}

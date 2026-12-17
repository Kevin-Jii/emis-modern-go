package coordinationapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/model"
	"io"
	"net/http"
)

// 公共 helper 转发 internal/httpresponse；域特有 helper 留本包。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	httpresponse.WriteJSON(w, status, value)
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	httpresponse.WriteAPIError(w, status, errorCode, message)
}

func decodeStrictJSON(r *http.Request, target any) error {
	return httpresponse.DecodeStrictJSON(r, target)
}

func decodeStrictJSONReader(reader io.Reader, target any) error {
	return httpresponse.DecodeStrictJSONReader(reader, target)
}

// 患者模块编码与 patientapi/roomapi 同名常量保持一致（域拆分过渡期各包一份）。
const patientModuleCode = "PATIENT"

var massCasualtyPermissionModules = []string{"PRE_TRIAGE_INJURY", "TRIAGE_ROOM_INJURY"}

func optionalPositiveInt64(raw string) (int64, error) {
	return httpresponse.OptionalPositiveInt64(raw)
}

func (s *Server) requireMassCasualtyPermission(w http.ResponseWriter, user model.User, projectID int64, method string) bool {
	bit := apihelper.RegistrationPermissionBit(method)
	for _, module := range massCasualtyPermissionModules {
		if authz.HasBusinessPermission(user, projectID, module, bit) {
			return true
		}
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区群伤事件的操作权限")
	return false
}

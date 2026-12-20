package firstaidapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/firstaid"
)

func (s *Server) apiProjectFirstAidEncounterEvents(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.firstAidRequestContext(w, r)
	if !ok {
		return
	}
	if !s.requireFirstAidPermission(w, user, projectID, firstaid.FirstAidPatientModule, authz.PermQuery) {
		return
	}
	encounterID, err := positiveInt64(chi.URLParam(r, "encounterId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "encounterId 格式无效")
		return
	}
	events, err := s.service.ListEncounterEvents(r.Context(), projectID, user, encounterID)
	if err != nil {
		s.writeFirstAidError(w, err, "查询急救就诊时间轴失败")
		return
	}
	if events == nil {
		events = []firstaid.FirstAidEncounterEvent{}
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": events})
}

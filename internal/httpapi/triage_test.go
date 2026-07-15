package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestTriageTimeoutPermissionAcceptsEitherReminderModule(t *testing.T) {
	server := &Server{}
	preTriageUser := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, "PRE_TRIAGE_REMINDER", authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
	}}
	if !server.requireTriageTimeoutPermission(httptest.NewRecorder(), preTriageUser, 12, http.MethodGet) {
		t.Fatal("pre-triage reminder query permission should read the shared resource")
	}
	roomUser := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, "TRIAGE_ROOM_REMINDER", authz.PermissionMaskCode(authz.PermUpdate))},
	}}
	if !server.requireTriageTimeoutPermission(httptest.NewRecorder(), roomUser, 12, http.MethodPut) {
		t.Fatal("triage-room reminder update permission should update the shared resource")
	}
}

func TestTriageTimeoutPermissionDoesNotCrossProjectsOrBits(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, "PRE_TRIAGE_REMINDER", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	for _, test := range []struct {
		projectID int64
		method    string
	}{
		{projectID: 13, method: http.MethodGet},
		{projectID: 12, method: http.MethodPut},
	} {
		response := httptest.NewRecorder()
		if server.requireTriageTimeoutPermission(response, user, test.projectID, test.method) {
			t.Fatalf("unexpected permission for project=%d method=%s", test.projectID, test.method)
		}
		if response.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", response.Code)
		}
	}
}

func TestTriageReminderQueryPermissionAcceptsEitherReminderModule(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, "TRIAGE_ROOM_REMINDER", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireTriageReminderQueryPermission(httptest.NewRecorder(), user, 12) {
		t.Fatal("triage-room reminder query permission should read timeout patients")
	}
}

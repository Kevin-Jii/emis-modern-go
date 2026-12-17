package httpapi

import (
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestRegistrationPagePathsMapLegacyMenus 验证登记页面旧版兼容菜单的预期行为、异常边界和回归约束。
func TestRegistrationPagePathsMapLegacyMenus(t *testing.T) {
	tests := map[string]string{
		"/registration/dog-injection":     model.RegistrationVaccination,
		"/registration/dog-outpatient":    model.RegistrationDogInjury,
		"/registration/general-patients":  model.RegistrationGeneral,
		"/registration/triage-fever":      model.RegistrationFever,
		"/registration/triage-infectious": model.RegistrationInfectious,
	}
	for path, resource := range tests {
		if got := registrationPageResource(path); got != resource || !isRegistrationPagePath(path) {
			t.Fatalf("unexpected page mapping for %q: %q", path, got)
		}
		legacyPath := strings.TrimPrefix(path, "/")
		if got, ok := registrationResourceFromMenuPath(legacyPath); !ok || got != resource {
			t.Fatalf("unexpected menu mapping for %q: %q, %v", legacyPath, got, ok)
		}
		if got := registrationPagePath(resource, 12); !strings.Contains(got, "project_id=12") {
			t.Fatalf("page path lost project scope: %q", got)
		}
	}
	if isRegistrationPagePath("/registration/unknown") {
		t.Fatal("unknown registration page should not be routable")
	}
}

package model

import "testing"

func TestNotThirdLoginRejectsAllClientSuppliedFields(t *testing.T) {
	if err := ValidateNotThirdLoginClientFields(nil); err != nil {
		t.Fatalf("empty entry request should be valid: %v", err)
	}
	for _, field := range []string{"employeeNo", "ygdm", "systemId", "hospitalCode", "CanShuZ", "password", "token", "patient", "redirectUrl"} {
		if err := ValidateNotThirdLoginClientFields([]string{field}); err == nil {
			t.Fatalf("client field %q must be rejected", field)
		}
	}
}

func TestNotThirdLoginAuditEventCannotClaimUnsafeSuccess(t *testing.T) {
	valid := NotThirdLoginAuditEvent{
		ProjectID:      101,
		Outcome:        NotThirdLoginOutcomeContractUnavailable,
		IdentitySource: "authenticated_session",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("safe audit event rejected: %v", err)
	}

	for name, invalid := range map[string]NotThirdLoginAuditEvent{
		"project":         {Outcome: NotThirdLoginOutcomeContractUnavailable, IdentitySource: "authenticated_session"},
		"outcome":         {ProjectID: 101, Outcome: "success", IdentitySource: "authenticated_session"},
		"identity source": {ProjectID: 101, Outcome: NotThirdLoginOutcomeContractUnavailable, IdentitySource: "client_payload"},
		"client identity": {ProjectID: 101, Outcome: NotThirdLoginOutcomeContractUnavailable, IdentitySource: "authenticated_session", ClientIdentityAccepted: true},
		"target":          {ProjectID: 101, Outcome: NotThirdLoginOutcomeContractUnavailable, IdentitySource: "authenticated_session", TargetReturned: true},
	} {
		t.Run(name, func(t *testing.T) {
			if err := invalid.Validate(); err == nil {
				t.Fatal("unsafe audit event should be rejected")
			}
		})
	}
}

package httpapi

import (
	"net/http"
	"testing"
)

func TestCoordinationPathUsesNestedRESTMethods(t *testing.T) {
	if !coordinationPathAllowsMethod(0, http.MethodGet) || !coordinationPathAllowsMethod(0, http.MethodPost) {
		t.Fatal("coordination collection must support GET and POST")
	}
	if !coordinationPathAllowsMethod(7, http.MethodPut) || !coordinationPathAllowsMethod(7, http.MethodDelete) {
		t.Fatal("coordination detail must support PUT and DELETE")
	}
	if coordinationPathAllowsMethod(7, http.MethodPost) || coordinationPathAllowsMethod(0, http.MethodDelete) {
		t.Fatal("legacy all-POST behavior must not leak into nested REST")
	}
}

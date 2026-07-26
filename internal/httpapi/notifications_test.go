package httpapi

import (
	"net/http/httptest"
	"testing"
)

func TestNotificationQueryDefaultsToUnreadAndSupportsCategory(t *testing.T) {
	request := httptest.NewRequest("GET", "/api/v1/notifications?category=CONSULTATION&pageSize=50", nil)
	query, err := notificationQuery(request)
	if err != nil {
		t.Fatal(err)
	}
	if !query.UnreadOnly || query.Category != "CONSULTATION" || query.PageNum != 1 || query.PageSize != 50 {
		t.Fatalf("unexpected notification query: %+v", query)
	}
}

func TestNotificationQueryRejectsUnknownStatusAndCategory(t *testing.T) {
	for _, target := range []string{
		"/api/v1/notifications?status=archived",
		"/api/v1/notifications?category=OTHER",
		"/api/v1/notifications?pageSize=101",
	} {
		if _, err := notificationQuery(httptest.NewRequest("GET", target, nil)); err == nil {
			t.Fatalf("invalid notification query accepted: %s", target)
		}
	}
}

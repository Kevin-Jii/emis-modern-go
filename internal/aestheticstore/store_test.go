package aestheticstore

import (
	"context"
	"strings"
	"testing"
)

func TestPingContextRejectsUninitializedStore(t *testing.T) {
	var store *Store
	if err := store.PingContext(context.Background()); err == nil || !strings.Contains(err.Error(), "not initialized") {
		t.Fatalf("PingContext() error = %v", err)
	}
}

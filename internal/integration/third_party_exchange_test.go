package integration

import (
	"context"
	"errors"
	"testing"
)

func TestDisabledThirdPartyExchangeReturnsStructuredUnavailableError(t *testing.T) {
	_, err := NewDisabledAdapters().ThirdParty.AuthorizeAndExchange(context.Background(), ThirdPartyExchangeRequest{})
	var externalError *Error
	if !errors.As(err, &externalError) || externalError.Kind != ErrorUnavailable || externalError.System != "THIRD_PARTY" {
		t.Fatalf("unexpected disabled third-party error: %v", err)
	}
}

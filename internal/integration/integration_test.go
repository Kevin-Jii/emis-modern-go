package integration

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestDisabledAdaptersReturnStructuredUnavailableError(t *testing.T) {
	adapters := NewDisabledAdapters()
	_, err := adapters.MPI.GetPatientByCard(context.Background(), "CARD-1")
	if err == nil {
		t.Fatal("disabled MPI adapter must not return fake patient data")
	}
	if HTTPStatus(err) != http.StatusServiceUnavailable || PublicErrorCode(err) != string(ErrorUnavailable) {
		t.Fatalf("unexpected disabled adapter mapping: %v", err)
	}
}

func TestDisabledHISInfusionLabelOperationsNeverReturnSyntheticData(t *testing.T) {
	his := NewDisabledAdapters().HIS
	page, err := his.ListInfusionLabels(context.Background(), InfusionLabelQuery{ProjectID: 12, PageNumber: 1, PageSize: 15})
	if err == nil || len(page.Rows) != 0 || HTTPStatus(err) != http.StatusServiceUnavailable {
		t.Fatalf("disabled HIS label query must fail without synthetic rows: page=%#v err=%v", page, err)
	}
	if err := his.UpdateInfusionLabelSort(context.Background(), InfusionLabelSortRequest{ProjectID: 12, PrescriptionNumber: "RX-1"}); err == nil {
		t.Fatal("disabled HIS sort mutation must fail explicitly")
	}
	if err := his.MarkInfusionLabelsPrinted(context.Background(), InfusionLabelsPrintedRequest{ProjectID: 12, PrescriptionNumbers: []string{"RX-1"}}); err == nil {
		t.Fatal("disabled HIS print-state mutation must fail explicitly")
	}
}

func TestDoRetriesOnlyIdempotentOperations(t *testing.T) {
	attempts := 0
	err := Do(context.Background(), RetryPolicy{MaxRetries: 2}, true, func(context.Context) error {
		attempts++
		return errors.New("upstream failed")
	})
	if err == nil || attempts != 3 {
		t.Fatalf("idempotent operation should make three attempts: attempts=%d err=%v", attempts, err)
	}

	attempts = 0
	err = Do(context.Background(), RetryPolicy{MaxRetries: 5}, false, func(context.Context) error {
		attempts++
		return errors.New("mutation failed")
	})
	if err == nil || attempts != 1 {
		t.Fatalf("mutating operation must not retry: attempts=%d err=%v", attempts, err)
	}
}

func TestDoStopsWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Do(ctx, RetryPolicy{MaxRetries: 2, Delay: time.Second}, true, func(context.Context) error {
		return errors.New("upstream failed")
	})
	if err == nil || HTTPStatus(err) != http.StatusGatewayTimeout {
		t.Fatalf("cancelled retry should return a timeout error: %v", err)
	}
}

package aestheticstore

import (
	"errors"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/aesthetic"
)

func TestShanghaiBusinessDateUsesLocalMidnightBoundaries(t *testing.T) {
	_, start, end, err := shanghaiBusinessDateRange("2026-08-16")
	if err != nil {
		t.Fatal(err)
	}
	wantStart := time.Date(2026, 8, 15, 16, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2026, 8, 16, 16, 0, 0, 0, time.UTC)
	if !start.Equal(wantStart) || !end.Equal(wantEnd) {
		t.Fatalf("range = [%s,%s), want [%s,%s)", start, end, wantStart, wantEnd)
	}
	date, err := shanghaiDate(time.Date(2026, 8, 15, 17, 0, 0, 0, time.UTC))
	if err != nil || date != "2026-08-16" {
		t.Fatalf("Shanghai business date = %q, %v", date, err)
	}
}

func TestAppointmentSlotsDetectOverlappingDiscreteBookings(t *testing.T) {
	start := time.Date(2026, 8, 16, 1, 10, 0, 0, time.UTC)
	first := materializeSlots(start, start.Add(20*time.Minute), 30)
	second := materializeSlots(start.Add(10*time.Minute), start.Add(40*time.Minute), 30)
	if len(first) == 0 || len(second) == 0 || !first[0].Start.Equal(second[0].Start) {
		t.Fatalf("overlap did not map to the same protected slot: first=%+v second=%+v", first, second)
	}
	duplicate := &mysql.MySQLError{Number: 1062, Message: "duplicate appointment resource slot"}
	if !isDuplicate(duplicate) {
		t.Fatal("MySQL unique-slot conflict was not recognized")
	}
}

func TestPaymentIdempotencyHashIsStableAndPayloadSensitive(t *testing.T) {
	request := struct {
		OrderID int64
		Input   aesthetic.OfflinePaymentInput
	}{7, aesthetic.OfflinePaymentInput{Amount: "100.00", Method: "CASH", ReferenceNo: "R-1"}}
	first, err := requestHash(request)
	if err != nil {
		t.Fatal(err)
	}
	second, err := requestHash(request)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("same payment request produced different hashes: %s != %s", first, second)
	}
	request.Input.Amount = "100.01"
	changed, err := requestHash(request)
	if err != nil {
		t.Fatal(err)
	}
	if changed == first {
		t.Fatal("different payment payload reused the same request hash")
	}
	if err := aesthetic.RequireIdempotencyKey(""); !errors.Is(err, aesthetic.ErrInvalidInput) {
		t.Fatalf("missing idempotency key error = %v", err)
	}
}

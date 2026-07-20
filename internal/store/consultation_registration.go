package store

import (
	"context"
	"errors"

	"emis-unified-go/internal/model"
)

// ErrConsultationRegistrationUnavailable is returned until the legacy
// consultation source and its table/transaction contract are verified.
var ErrConsultationRegistrationUnavailable = errors.New("consultation registration source contract is unavailable")

// ListConsultationRegistrations intentionally has no fallback data path. The
// old endpoint reads an external/legacy consultation queue, but this service
// has no verified source or project-isolation contract for it yet.
func (s *Store) ListConsultationRegistrations(context.Context, int64, model.User, model.ConsultationRegistrationListQuery) ([]model.ConsultationRegistrationRow, error) {
	return nil, ErrConsultationRegistrationUnavailable
}

// SignConsultationRegistrations intentionally remains an explicit boundary;
// acknowledging a consultation without the legacy transaction contract could
// create a clinical state change that cannot be audited or rolled back.
func (s *Store) SignConsultationRegistrations(context.Context, int64, model.User, model.ConsultationRegistrationSignInput) error {
	return ErrConsultationRegistrationUnavailable
}

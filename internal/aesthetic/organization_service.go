package aesthetic

import "context"

// OrganizationService exposes the store, ownership, reception, and workforce
// scheduling use cases without leaking persistence details to HTTP handlers.
type OrganizationService interface {
	ListOrganization(context.Context, int64, string, PageQuery) (Page, error)
	CustomerTimeline(context.Context, int64, int64) (CustomerTimeline, error)
	CreateAestheticStore(context.Context, Actor, AestheticStoreInput) (AestheticStore, error)
	UpdateAestheticStore(context.Context, Actor, int64, int64, AestheticStoreInput) (AestheticStore, error)
	CreateCustomerOwnership(context.Context, Actor, CustomerOwnershipInput) (CustomerOwnership, error)
	UpdateCustomerOwnership(context.Context, Actor, int64, int64, CustomerOwnershipInput) (CustomerOwnership, error)
	CreateCustomerServiceRelation(context.Context, Actor, CustomerServiceRelationInput) (CustomerServiceRelation, error)
	UpdateCustomerServiceRelation(context.Context, Actor, int64, int64, CustomerServiceRelationInput) (CustomerServiceRelation, error)
	CreateVisitReception(context.Context, Actor, VisitReceptionInput) (VisitReception, error)
	UpdateVisitReception(context.Context, Actor, int64, int64, VisitReceptionInput) (VisitReception, error)
	CreateShiftDefinition(context.Context, Actor, ShiftDefinitionInput) (ShiftDefinition, error)
	UpdateShiftDefinition(context.Context, Actor, int64, int64, ShiftDefinitionInput) (ShiftDefinition, error)
	CreateEmployeeSchedule(context.Context, Actor, EmployeeScheduleInput) (EmployeeSchedule, error)
	UpdateEmployeeSchedule(context.Context, Actor, int64, int64, EmployeeScheduleInput) (EmployeeSchedule, error)
}

var _ OrganizationService = (*Service)(nil)

func (s *Service) ListOrganization(ctx context.Context, projectID int64, resource string, query PageQuery) (Page, error) {
	return s.repository.List(ctx, projectID, resource, query)
}

func (s *Service) CustomerTimeline(ctx context.Context, projectID, customerID int64) (CustomerTimeline, error) {
	return s.repository.CustomerTimeline(ctx, projectID, customerID)
}

func (s *Service) CreateAestheticStore(ctx context.Context, actor Actor, input AestheticStoreInput) (AestheticStore, error) {
	return s.repository.CreateAestheticStore(ctx, actor, input)
}

func (s *Service) UpdateAestheticStore(ctx context.Context, actor Actor, id, version int64, input AestheticStoreInput) (AestheticStore, error) {
	return s.repository.UpdateAestheticStore(ctx, actor, id, version, input)
}

func (s *Service) CreateCustomerOwnership(ctx context.Context, actor Actor, input CustomerOwnershipInput) (CustomerOwnership, error) {
	return s.repository.CreateCustomerOwnership(ctx, actor, input)
}

func (s *Service) UpdateCustomerOwnership(ctx context.Context, actor Actor, id, version int64, input CustomerOwnershipInput) (CustomerOwnership, error) {
	return s.repository.UpdateCustomerOwnership(ctx, actor, id, version, input)
}

func (s *Service) CreateCustomerServiceRelation(ctx context.Context, actor Actor, input CustomerServiceRelationInput) (CustomerServiceRelation, error) {
	return s.repository.CreateCustomerServiceRelation(ctx, actor, input)
}

func (s *Service) UpdateCustomerServiceRelation(ctx context.Context, actor Actor, id, version int64, input CustomerServiceRelationInput) (CustomerServiceRelation, error) {
	return s.repository.UpdateCustomerServiceRelation(ctx, actor, id, version, input)
}

func (s *Service) CreateVisitReception(ctx context.Context, actor Actor, input VisitReceptionInput) (VisitReception, error) {
	return s.repository.CreateVisitReception(ctx, actor, input)
}

func (s *Service) UpdateVisitReception(ctx context.Context, actor Actor, id, version int64, input VisitReceptionInput) (VisitReception, error) {
	return s.repository.UpdateVisitReception(ctx, actor, id, version, input)
}

func (s *Service) CreateShiftDefinition(ctx context.Context, actor Actor, input ShiftDefinitionInput) (ShiftDefinition, error) {
	return s.repository.CreateShiftDefinition(ctx, actor, input)
}

func (s *Service) UpdateShiftDefinition(ctx context.Context, actor Actor, id, version int64, input ShiftDefinitionInput) (ShiftDefinition, error) {
	return s.repository.UpdateShiftDefinition(ctx, actor, id, version, input)
}

func (s *Service) CreateEmployeeSchedule(ctx context.Context, actor Actor, input EmployeeScheduleInput) (EmployeeSchedule, error) {
	return s.repository.CreateEmployeeSchedule(ctx, actor, input)
}

func (s *Service) UpdateEmployeeSchedule(ctx context.Context, actor Actor, id, version int64, input EmployeeScheduleInput) (EmployeeSchedule, error) {
	return s.repository.UpdateEmployeeSchedule(ctx, actor, id, version, input)
}

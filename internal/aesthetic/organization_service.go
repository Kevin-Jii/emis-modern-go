package aesthetic

import "context"

// OrganizationService exposes the store, ownership, reception, and workforce
// scheduling use cases without leaking persistence details to HTTP handlers.
type OrganizationService interface {
	ListOrganization(context.Context, int64, string, PageQuery) (Page, error)
	CustomerTimeline(context.Context, int64, int64) (CustomerTimeline, error)
	CreateAestheticStore(context.Context, Actor, AestheticStoreInput) (AestheticStore, error)
	UpdateAestheticStore(context.Context, Actor, int64, int64, AestheticStoreInput) (AestheticStore, error)
	CreatePlatformStoreMapping(context.Context, Actor, PlatformStoreMappingInput) (PlatformStoreMapping, error)
	UpdatePlatformStoreMapping(context.Context, Actor, int64, int64, PlatformStoreMappingInput) (PlatformStoreMapping, error)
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
	CreateOrganization(context.Context, Actor, OrganizationInput) (Organization, error)
	UpdateOrganization(context.Context, Actor, int64, int64, OrganizationInput) (Organization, error)
	CreateAestheticDepartment(context.Context, Actor, AestheticDepartmentInput) (AestheticDepartment, error)
	UpdateAestheticDepartment(context.Context, Actor, int64, int64, AestheticDepartmentInput) (AestheticDepartment, error)
	CreateAestheticEmployee(context.Context, Actor, AestheticEmployeeInput) (AestheticEmployee, error)
	UpdateAestheticEmployee(context.Context, Actor, int64, int64, AestheticEmployeeInput) (AestheticEmployee, error)
	CreateCustomerServiceAssignment(context.Context, Actor, CustomerServiceAssignmentInput) (CustomerServiceAssignment, error)
	UpdateCustomerServiceAssignment(context.Context, Actor, int64, int64, CustomerServiceAssignmentInput) (CustomerServiceAssignment, error)
	CreateDepartmentSchedule(context.Context, Actor, DepartmentScheduleInput) (DepartmentSchedule, error)
	UpdateDepartmentSchedule(context.Context, Actor, int64, int64, DepartmentScheduleInput) (DepartmentSchedule, error)
	TransferCustomerOwnership(context.Context, Actor, CustomerOwnershipTransferInput) (CustomerOwnershipTransfer, error)
	TransferCustomerServiceAssignments(context.Context, Actor, string, CustomerServiceAssignmentTransferInput) (CustomerServiceAssignmentTransfer, error)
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

func (s *Service) CreatePlatformStoreMapping(ctx context.Context, actor Actor, input PlatformStoreMappingInput) (PlatformStoreMapping, error) {
	return s.repository.CreatePlatformStoreMapping(ctx, actor, input)
}

func (s *Service) UpdatePlatformStoreMapping(ctx context.Context, actor Actor, id, version int64, input PlatformStoreMappingInput) (PlatformStoreMapping, error) {
	return s.repository.UpdatePlatformStoreMapping(ctx, actor, id, version, input)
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

func (s *Service) CreateOrganization(ctx context.Context, actor Actor, input OrganizationInput) (Organization, error) {
	return s.repository.CreateOrganization(ctx, actor, input)
}

func (s *Service) UpdateOrganization(ctx context.Context, actor Actor, id, version int64, input OrganizationInput) (Organization, error) {
	return s.repository.UpdateOrganization(ctx, actor, id, version, input)
}

func (s *Service) CreateAestheticDepartment(ctx context.Context, actor Actor, input AestheticDepartmentInput) (AestheticDepartment, error) {
	return s.repository.CreateAestheticDepartment(ctx, actor, input)
}

func (s *Service) UpdateAestheticDepartment(ctx context.Context, actor Actor, id, version int64, input AestheticDepartmentInput) (AestheticDepartment, error) {
	return s.repository.UpdateAestheticDepartment(ctx, actor, id, version, input)
}

func (s *Service) CreateAestheticEmployee(ctx context.Context, actor Actor, input AestheticEmployeeInput) (AestheticEmployee, error) {
	return s.repository.CreateAestheticEmployee(ctx, actor, input)
}

func (s *Service) UpdateAestheticEmployee(ctx context.Context, actor Actor, id, version int64, input AestheticEmployeeInput) (AestheticEmployee, error) {
	return s.repository.UpdateAestheticEmployee(ctx, actor, id, version, input)
}

func (s *Service) CreateCustomerServiceAssignment(ctx context.Context, actor Actor, input CustomerServiceAssignmentInput) (CustomerServiceAssignment, error) {
	return s.repository.CreateCustomerServiceAssignment(ctx, actor, input)
}

func (s *Service) UpdateCustomerServiceAssignment(ctx context.Context, actor Actor, id, version int64, input CustomerServiceAssignmentInput) (CustomerServiceAssignment, error) {
	return s.repository.UpdateCustomerServiceAssignment(ctx, actor, id, version, input)
}

func (s *Service) CreateDepartmentSchedule(ctx context.Context, actor Actor, input DepartmentScheduleInput) (DepartmentSchedule, error) {
	return s.repository.CreateDepartmentSchedule(ctx, actor, input)
}

func (s *Service) UpdateDepartmentSchedule(ctx context.Context, actor Actor, id, version int64, input DepartmentScheduleInput) (DepartmentSchedule, error) {
	return s.repository.UpdateDepartmentSchedule(ctx, actor, id, version, input)
}

func (s *Service) TransferCustomerOwnership(ctx context.Context, actor Actor, input CustomerOwnershipTransferInput) (CustomerOwnershipTransfer, error) {
	return s.repository.TransferCustomerOwnership(ctx, actor, input)
}

func (s *Service) TransferCustomerServiceAssignments(ctx context.Context, actor Actor, key string, input CustomerServiceAssignmentTransferInput) (CustomerServiceAssignmentTransfer, error) {
	return s.repository.TransferCustomerServiceAssignments(ctx, actor, key, input)
}

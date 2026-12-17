package aestheticapi

import (
	"context"
	"emis-unified-go/internal/aesthetic"
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) list(resource string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := s.requestPrincipal(w, r)
		if !ok || !s.repositoryAvailable(w) {
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
		customerID, _ := strconv.ParseInt(r.URL.Query().Get("customerId"), 10, 64)
		storeID, _ := strconv.ParseInt(r.URL.Query().Get("aestheticStoreId"), 10, 64)
		departmentID, _ := strconv.ParseInt(r.URL.Query().Get("aestheticDepartmentId"), 10, 64)
		employeeID, _ := strconv.ParseInt(r.URL.Query().Get("aestheticEmployeeId"), 10, 64)
		organizationID, _ := strconv.ParseInt(r.URL.Query().Get("organizationId"), 10, 64)
		var storeScope *aesthetic.StoreAccessScope
		if organizationScopedResource(resource) {
			scope, allowed := s.storeAccessScope(w, r.Context(), principal)
			if !allowed {
				return
			}
			if !scope.Unrestricted() {
				storeScope = &scope
			}
		}
		value, err := s.service.ListOrganization(r.Context(), principal.projectID, resource, aesthetic.PageQuery{
			Page: page, PageSize: pageSize, Query: r.URL.Query().Get("q"), Status: r.URL.Query().Get("status"),
			Source: r.URL.Query().Get("source"), StartDate: r.URL.Query().Get("startDate"), EndDate: r.URL.Query().Get("endDate"), CustomerID: customerID,
			AestheticStoreID: storeID, AestheticDepartmentID: departmentID, AestheticEmployeeID: employeeID, OrganizationID: organizationID, StoreScope: storeScope,
		})
		value.Permissions = permissionsForModule(principal.user, principal.projectID, moduleForResource(resource), false)
		s.writeResult(w, http.StatusOK, value, 0, err)
	}
}

func (s *Server) createOrganizationResource(resource string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := s.requestPrincipal(w, r)
		if !ok || !s.repositoryAvailable(w) {
			return
		}
		actor := principal.actor
		switch resource {
		case "organizations":
			if !s.authorizeOrganizationWrite(w, r.Context(), principal) {
				return
			}
			var input aesthetic.OrganizationInput
			if !decodeRequest(w, r, &input) {
				return
			}
			value, err := s.service.CreateOrganization(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "stores":
			var input aesthetic.AestheticStoreInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeOrganizationWrite(w, r.Context(), principal) {
				return
			}
			value, err := s.service.CreateAestheticStore(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "platform-store-mappings":
			var input aesthetic.PlatformStoreMappingInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreatePlatformStoreMapping(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "customer-ownerships":
			var input aesthetic.CustomerOwnershipInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateCustomerOwnership(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "customer-service-relations":
			var input aesthetic.CustomerServiceRelationInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.ServiceStoreID, input.OwnershipStoreID) {
				return
			}
			value, err := s.service.CreateCustomerServiceRelation(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "visit-receptions":
			var input aesthetic.VisitReceptionInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.ServiceStoreID) {
				return
			}
			value, err := s.service.CreateVisitReception(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "shift-definitions":
			var input aesthetic.ShiftDefinitionInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateShiftDefinition(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "employee-schedules":
			var input aesthetic.EmployeeScheduleInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateEmployeeSchedule(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "departments":
			var input aesthetic.AestheticDepartmentInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateAestheticDepartment(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "employees":
			var input aesthetic.AestheticEmployeeInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateAestheticEmployee(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "customer-service-assignments":
			var input aesthetic.CustomerServiceAssignmentInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.OwnershipStoreID) {
				return
			}
			value, err := s.service.CreateCustomerServiceAssignment(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		case "department-schedules":
			var input aesthetic.DepartmentScheduleInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.CreateDepartmentSchedule(r.Context(), actor, input)
			s.writeResult(w, http.StatusCreated, value, value.Version, err)
		default:
			writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "资源不存在")
		}
	}
}

func (s *Server) updateOrganizationResource(resource, idKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := s.requestPrincipal(w, r)
		if !ok || !s.repositoryAvailable(w) {
			return
		}
		actor := principal.actor
		id, ok := pathID(w, r, idKey)
		if !ok {
			return
		}
		version, ok := ifMatch(w, r)
		if !ok {
			return
		}
		switch resource {
		case "organizations":
			if !s.authorizeOrganizationWrite(w, r.Context(), principal) {
				return
			}
			var input aesthetic.OrganizationInput
			if !decodeRequest(w, r, &input) {
				return
			}
			value, err := s.service.UpdateOrganization(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "stores":
			if !s.authorizeStoreWrite(w, r.Context(), principal, id) {
				return
			}
			var input aesthetic.AestheticStoreInput
			if !decodeRequest(w, r, &input) {
				return
			}
			value, err := s.service.UpdateAestheticStore(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "platform-store-mappings":
			var input aesthetic.PlatformStoreMappingInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdatePlatformStoreMapping(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "customer-ownerships":
			var input aesthetic.CustomerOwnershipInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateCustomerOwnership(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "customer-service-relations":
			var input aesthetic.CustomerServiceRelationInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.ServiceStoreID, input.OwnershipStoreID) {
				return
			}
			value, err := s.service.UpdateCustomerServiceRelation(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "visit-receptions":
			var input aesthetic.VisitReceptionInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.ServiceStoreID) {
				return
			}
			value, err := s.service.UpdateVisitReception(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "shift-definitions":
			var input aesthetic.ShiftDefinitionInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateShiftDefinition(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "employee-schedules":
			var input aesthetic.EmployeeScheduleInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateEmployeeSchedule(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "departments":
			var input aesthetic.AestheticDepartmentInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateAestheticDepartment(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "employees":
			var input aesthetic.AestheticEmployeeInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateAestheticEmployee(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "customer-service-assignments":
			var input aesthetic.CustomerServiceAssignmentInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.OwnershipStoreID) {
				return
			}
			value, err := s.service.UpdateCustomerServiceAssignment(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		case "department-schedules":
			var input aesthetic.DepartmentScheduleInput
			if !decodeRequest(w, r, &input) {
				return
			}
			if !s.authorizeStoreWrite(w, r.Context(), principal, input.AestheticStoreID) {
				return
			}
			value, err := s.service.UpdateDepartmentSchedule(r.Context(), actor, id, version, input)
			s.writeResult(w, http.StatusOK, value, value.Version, err)
		default:
			writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "资源不存在")
		}
	}
}

func (s *Server) transferCustomerOwnership(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	var input aesthetic.CustomerOwnershipTransferInput
	if !decodeRequest(w, r, &input) {
		return
	}
	resolver, ok := s.service.Repository().(aesthetic.CustomerOwnershipStoreResolver)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "SCOPE_RESOLVER_UNAVAILABLE", "客户归属范围服务暂时不可用")
		return
	}
	sourceStoreID, err := resolver.ResolveCustomerOwnershipStore(r.Context(), principal.projectID, input.CurrentOwnershipID)
	if err != nil {
		s.handleError(w, err)
		return
	}
	if !s.authorizeStoreWrite(w, r.Context(), principal, sourceStoreID, input.DestinationStoreID) {
		return
	}
	value, err := s.service.TransferCustomerOwnership(r.Context(), principal.actor, input)
	s.writeResult(w, http.StatusCreated, value, value.Current.Version, err)
}

func (s *Server) transferCustomerServiceAssignments(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.requestPrincipal(w, r)
	if !ok || !s.repositoryAvailable(w) {
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	var input aesthetic.CustomerServiceAssignmentTransferInput
	if !decodeRequest(w, r, &input) {
		return
	}
	if !s.authorizeStoreWrite(w, r.Context(), principal, input.OwnershipStoreID) {
		return
	}
	value, err := s.service.TransferCustomerServiceAssignments(r.Context(), principal.actor, key, input)
	status := http.StatusCreated
	if value.IdempotentReplay {
		status = http.StatusOK
	}
	s.writeResult(w, status, value, value.Version, err)
}

func organizationScopedResource(resource string) bool {
	switch resource {
	case "customers", "organizations", "stores", "platform-store-mappings", "departments", "employees", "customer-ownerships", "customer-service-relations", "customer-service-assignments", "visit-receptions", "shift-definitions", "employee-schedules", "department-schedules", "resources", "work-schedules", "appointments":
		return true
	default:
		return false
	}
}

func (s *Server) storeAccessScope(w http.ResponseWriter, ctx context.Context, principal requestPrincipal) (aesthetic.StoreAccessScope, bool) {
	if principal.user.ProjectAdmins[0] || principal.user.ProjectAdmins[principal.projectID] {
		return aesthetic.StoreAccessScope{}, true
	}
	// Older platform tokens did not carry data-scope claims. Preserve their
	// existing project-level behavior; once the claim map is present, even an
	// empty project grant is intentionally deny-by-default.
	if principal.user.ProjectDataScopes == nil {
		return aesthetic.StoreAccessScope{}, true
	}
	lookup := aesthetic.StoreScopeLookup{PlatformUserID: principal.user.ID}
	for _, grant := range principal.user.ProjectDataScopes[principal.projectID] {
		switch strings.ToUpper(strings.TrimSpace(grant.Scope)) {
		case "ALL":
			return aesthetic.StoreAccessScope{}, true
		case "SELF":
			lookup.IncludeSelf = true
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			lookup.PlatformDepartmentIDs = append(lookup.PlatformDepartmentIDs, grant.DepartmentIDs...)
			if len(grant.DepartmentIDs) == 0 && principal.user.DeptID > 0 {
				lookup.PlatformDepartmentIDs = append(lookup.PlatformDepartmentIDs, principal.user.DeptID)
			}
		}
	}
	resolver, ok := s.service.Repository().(aesthetic.StoreScopeResolver)
	if !ok {
		writeError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "无法解析当前用户的门店数据范围")
		return aesthetic.StoreAccessScope{}, false
	}
	scope, err := resolver.ResolveStoreAccessScope(ctx, principal.projectID, lookup)
	if err != nil {
		s.handleError(w, err)
		return aesthetic.StoreAccessScope{}, false
	}
	return scope, true
}

func (s *Server) authorizeOrganizationWrite(w http.ResponseWriter, ctx context.Context, principal requestPrincipal) bool {
	scope, ok := s.storeAccessScope(w, ctx, principal)
	if !ok {
		return false
	}
	if !scope.Unrestricted() {
		writeError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前数据范围不能维护机构或新增门店")
		return false
	}
	return true
}

func (s *Server) authorizeStoreWrite(w http.ResponseWriter, ctx context.Context, principal requestPrincipal, storeIDs ...int64) bool {
	scope, ok := s.storeAccessScope(w, ctx, principal)
	if !ok {
		return false
	}
	for _, storeID := range storeIDs {
		if storeID > 0 && !scope.Allows(storeID) {
			writeError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "目标门店不在当前数据权限范围内")
			return false
		}
	}
	return true
}

func (s *Server) authorizeAppointmentWrite(w http.ResponseWriter, ctx context.Context, principal requestPrincipal, appointmentID int64) bool {
	scope, ok := s.storeAccessScope(w, ctx, principal)
	if !ok {
		return false
	}
	if scope.Unrestricted() {
		return true
	}
	resolver, ok := s.service.Repository().(aesthetic.AppointmentStoreResolver)
	if !ok {
		writeError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "无法解析预约所属门店")
		return false
	}
	storeID, err := resolver.ResolveAppointmentStore(ctx, principal.projectID, appointmentID)
	if err != nil {
		s.handleError(w, err)
		return false
	}
	if !scope.Allows(storeID) {
		writeError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "预约不在当前门店数据权限范围内")
		return false
	}
	return true
}

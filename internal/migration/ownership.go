package migration

// Table ownership after the independent-database split.
// Platform historical migrations in the repository root may still create
// leftover business tables in emis_auth for backward compatibility; those
// tables are no longer the system of record once a service points at its
// own database.

// PlatformTables are owned by emis-platform and stay in the platform database
// (locally named emis_auth by default).
var PlatformTables = []string{
	"audit_logs",
	"auth_tokens",
	"campus_projects",
	"campuses",
	"configs",
	"department_campuses",
	"departments",
	"dict_data",
	"dict_types",
	"emis_module",
	"emis_route",
	"files",
	"permissions",
	"platform_menus",
	"project_business_application_menu_buttons",
	"project_business_application_menus",
	"project_business_applications",
	"project_dictionary_items",
	"project_dictionary_types",
	"project_menu_campuses",
	"project_menus",
	"projects",
	"role_campuses",
	"role_delegations",
	"role_departments",
	"role_menu_permissions",
	"role_permissions",
	"roles",
	"user_campuses",
	"user_notifications",
	"user_roles",
	"users",
	"department_knowledge_bases",
	"knowledge_base_node_options",
	"knowledge_base_nodes",
	"knowledge_bases",
}

// EmergencySchemaTables is the full emergency Goose baseline, including a
// service-local audit_logs table used for new emergency audit writes.
var EmergencySchemaTables = []string{
	"audit_logs",
	"patients",
	"registration_records",
	"general_registration_details",
	"dog_injury_details",
	"dog_vaccinations",
	"fever_registration_details",
	"infectious_registration_details",
	"epidemiology_surveys",
	"triage_timeout_rules",
	"mass_casualty_events",
	"mass_casualty_coordinations",
	"mass_casualty_members",
	"equipment_devices",
	"equipment_loans",
	"equipment_repairs",
	"nurse_workstation_records",
	"document_templates",
	"document_template_permissions",
	"documents",
	"document_render_jobs",
	"gradeform_records",
	"base_data_models",
	"base_data_model_fields",
	"base_data_records",
	"personnel_staff_profiles",
	"personnel_shifts",
	"personnel_week_schedules",
	"personnel_handovers",
	"personnel_morning_meetings",
	"quality_indicator_reports",
	"quality_indicator_rules",
	"registration_edit_details",
	"registration_outcomes",
	"room_observation_beds",
	"consultation_registrations",
	"pre_triage_form_parameters",
	"patient_health_education_items",
	"patient_health_education_records",
	"patient_print_jobs",
	"medications",
	"doctor_order_catalog_items",
	"emergency_coordination_records",
	"emergency_coordination_events",
	"timeline_definitions",
}

// EmergencyDataTables are copied from a shared database into emis_emergency.
// Historical audit_logs stay on the platform database and are not copied.
var EmergencyDataTables = append([]string{}, EmergencySchemaTables[1:]...)

// FirstAidSchemaTables is the full first-aid Goose baseline.
var FirstAidSchemaTables = []string{
	"audit_logs",
	"first_aid_dynamic_forms",
	"first_aid_dynamic_form_records",
	"first_aid_patients",
	"first_aid_encounters",
	"first_aid_encounter_events",
}

// FirstAidDataTables are copied from a shared database into emis_firstaid.
var FirstAidDataTables = append([]string{}, FirstAidSchemaTables[1:]...)

// FormsSchemaTables is the dynamic-forms service baseline (emis_forms).
// Table names keep the historical first_aid_ prefix so rows copy
// table-for-table from emis_firstaid; the firstaid copies stay until
// the data migration completes (rollback), then are dropped there.
var FormsSchemaTables = []string{
	"audit_logs",
	"first_aid_dynamic_forms",
	"first_aid_dynamic_form_records",
}

// FormsDataTables are copied from emis_firstaid into emis_forms
// (audit_logs is local to the forms service and starts empty).
var FormsDataTables = append([]string{}, FormsSchemaTables[1:]...)

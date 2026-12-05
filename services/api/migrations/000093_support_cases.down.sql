DROP TRIGGER IF EXISTS entitlement_service_credits_no_mutation ON entitlement_service_credits;
DROP TRIGGER IF EXISTS support_case_events_no_mutation ON support_case_events;
DROP FUNCTION IF EXISTS support_append_only();
DROP TABLE IF EXISTS entitlement_service_credits;
DROP TABLE IF EXISTS support_actions;
DROP TABLE IF EXISTS support_case_events;
DROP TABLE IF EXISTS support_cases;

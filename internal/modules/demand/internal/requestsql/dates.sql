-- name: AutomationDates :many
select element_id, desired_date::timestamptz as at from ext_demand where desired_date is not null;

-- name: DeadlineDates :many
select element_id, regulatory_deadline as v from ext_demand where regulatory_deadline is not null;

-- name: DesiredDates :many
select element_id, desired_date as v from ext_demand where desired_date is not null;

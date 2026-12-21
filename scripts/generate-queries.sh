#!/bin/sh
# Una configurazione sola evita che il tipo di uno stesso parametro cambi fra pacchetti.
set -eu
cd "$(dirname "$0")/.."
: "${PILOT_URL:?}"
test "$(sqlc version)" = v1.30.0 || { echo 'sqlc v1.30.0' >&2; exit 1; }
check=false
if [ "${1:-}" = --check ]; then
    check=true
    shift
fi
if [ "$#" -eq 0 ]; then
    set -- requestsql campaignsql planningsql visibilitysql itemssql suppliersql changesql projectsql \
        allocsql budgetsql structuresql approvalsql policysql processsql controlsql \
        fieldsql elementsql \
        notifysql webhooksql \
        timesql boardsql \
        reportsql portalsql \
        incidentsql risksql
fi
# Verificare anche i file rimasti dopo la rimozione di una query. In modalità
# di controllo si confronta il codice senza riscrivere il worktree.
tmp=$(mktemp -d ./.queries.XXXXXXXX)
config="$tmp/sqlc.yaml"
trap 'rm -rf "$tmp"' EXIT
for name do
    case "$name" in
        requestsql|campaignsql|planningsql) dir="internal/modules/demand/internal/$name" ;;
        itemssql|suppliersql|changesql|projectsql) dir="internal/modules/projects/internal/$name" ;;
        allocsql|budgetsql|structuresql) dir="internal/modules/finance/internal/$name" ;;
        visibilitysql|processsql|controlsql|fieldsql|elementsql) dir="internal/engine/internal/$name" ;;
        notifysql) dir="internal/engine/notify/internal/$name" ;;
        webhooksql) dir="internal/engine/webhooks/internal/$name" ;;
        timesql|boardsql) dir="internal/modules/work/internal/$name" ;;
        reportsql|portalsql) dir="internal/modules/report/internal/$name" ;;
        incidentsql|risksql) dir="internal/modules/risk/internal/$name" ;;
        approvalsql|policysql) dir="internal/engine/approval/internal/$name" ;;
        *) echo "$name" >&2; exit 1 ;;
    esac
    export_queries=false
    if [ "$name" = requestsql ]; then
        # Il nucleo inserisce le viste sulle date in un piano SQL più ampio.
        export_queries=true
    fi
    cat > "$config" <<YAML
version: "2"
sql:
  - engine: "postgresql"
    schema: "../migrations"
    queries: "../$dir"
    database:
      uri: "\${PILOT_URL}"
    rules:
      - sqlc/db-prepare
    gen:
      go:
        package: "$name"
        out: "$name"
        sql_package: "pgx/v5"
        emit_pointers_for_null_types: true
        emit_empty_slices: true
        emit_exported_queries: $export_queries
        omit_unused_structs: true
        overrides:
          - db_type: "uuid"
            go_type: "string"
          - db_type: "uuid"
            nullable: true
            go_type:
              type: "string"
              pointer: true
          - db_type: "pg_catalog.timestamptz"
            nullable: false
            go_type:
              import: "time"
              type: "Time"
              pointer: false
          - db_type: "pg_catalog.timestamptz"
            nullable: true
            go_type:
              import: "time"
              type: "Time"
              pointer: true
          - db_type: "date"
            nullable: false
            go_type:
              import: "time"
              type: "Time"
              pointer: false
          - db_type: "date"
            nullable: true
            go_type:
              import: "time"
              type: "Time"
              pointer: true
          - column: "element_values.v_num"
            go_type:
              type: "float64"
              pointer: true
          - column: "member_absences.hours_per_day"
            go_type:
              type: "float64"
              pointer: true
          - column: "indicators.target"
            go_type:
              type: "float64"
              pointer: true
          - column: "indicators.warn"
            go_type:
              type: "float64"
              pointer: true
          - column: "indicators.alert"
            go_type:
              type: "float64"
              pointer: true
          - column: "indicator_values.numerator"
            go_type:
              type: "float64"
              pointer: true
          - column: "indicator_values.denominator"
            go_type:
              type: "float64"
              pointer: true
          - column: "indicator_values.value"
            go_type:
              type: "float64"
              pointer: true
          - column: "assignments.estimate_effort_days"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_sprint.committed"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_incident.clients_affected"
            go_type:
              type: "int"
              pointer: true
          - column: "ext_incident.downtime_minutes"
            go_type:
              type: "int"
              pointer: true
          - column: "ext_incident.member_states"
            go_type:
              type: "int"
              pointer: true
          - column: "ext_incident.clients_affected_pct"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_application.rto_minutes"
            go_type:
              type: "int"
              pointer: true
          - column: "regulatory_notifications.ordinal"
            go_type:
              type: "int"
              pointer: false
          - column: "regulatory_notification_drafts.version"
            go_type:
              type: "int"
              pointer: false
          - column: "portal_draft_files.width"
            go_type:
              type: "int"
              pointer: true
          - column: "portal_draft_files.height"
            go_type:
              type: "int"
              pointer: true
          - column: "attachments.width"
            go_type:
              type: "int"
              pointer: true
          - column: "attachments.height"
            go_type:
              type: "int"
              pointer: true
          - column: "portal_drafts.step"
            go_type:
              type: "int"
              pointer: false
          - column: "portal_entries.position"
            go_type:
              type: "int"
              pointer: false
          - column: "exchange_rates.rate_to_base"
            go_type:
              type: "float64"
              pointer: false
          - column: "ev_snapshots.percent_complete"
            go_type:
              type: "float64"
              pointer: false
          - column: "cost_entries.fx_rate"
            go_type:
              type: "float64"
              pointer: true
          - column: "ev_snapshots.cpi"
            go_type:
              type: "float64"
              pointer: true
          - column: "ev_snapshots.spi"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_demand.score"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_demand.estimate_effort_days"
            go_type:
              type: "float64"
              pointer: true
          - column: "portfolio_baseline_items.score"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_work_package.estimate_effort_days"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_work_package.weight"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_plan_activity.estimate_effort_days"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_progress_claim.percent"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_project.tolerance_budget_pct"
            go_type:
              type: "float64"
              pointer: true
          - column: "plan_baseline_items.estimate_effort_days"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_change_request.budget_pct"
            go_type:
              type: "float64"
              pointer: true
          - column: "delivery_impacts.estimate_effort_days"
            go_type:
              type: "float64"
              pointer: true
          - column: "ext_plan_progress.percent"
            go_type:
              type: "float64"
              pointer: false
          - column: "ext_plan_activity.percent"
            go_type:
              type: "float64"
              pointer: false
          - column: "ext_project.percent_complete"
            go_type:
              type: "float64"
              pointer: false
          - column: "ext_change_request.tolerance_budget_pct"
            go_type:
              type: "float64"
              pointer: false
          - column: "project_settings.tolerance_budget_pct"
            go_type:
              type: "float64"
              pointer: false
YAML
    sqlc generate -f "$config"
    sqlc vet -f "$config"
    if "$check"; then
        for file in "$tmp/$name/"*.go; do
            diff -u "$dir/${file##*/}" "$file"
        done
    else
        cp "$tmp/$name/"*.go "$dir/"
    fi
    for file in "$dir/"*.go; do
        if [ ! -f "$tmp/$name/${file##*/}" ]; then
            echo "File estraneo alla generazione: $file" >&2
            exit 1
        fi
    done
done

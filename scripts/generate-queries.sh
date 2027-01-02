#!/usr/bin/env bash
# Una configurazione sola evita che il tipo di uno stesso parametro cambi fra pacchetti.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${PILOT_URL:?}"
test "$(sqlc version)" = v1.30.0 || { echo 'sqlc v1.30.0' >&2; exit 1; }
check=false
if [ "${1:-}" = --check ]; then
    check=true
    shift
fi
if [ "$#" -eq 0 ]; then
    set -- requestsql campaignsql planningsql visibilitysql itemssql suppliersql changesql projectsql oversightsql \
        allocsql budgetsql structuresql fundsql asksql approvalsql policysql processsql controlsql \
        fieldsql elementsql \
        notifysql webhooksql \
        timesql boardsql \
        reportsql portalsql \
        incidentsql risksql \
        grcsql \
        knowledgesql \
        importsql \
        sandboxsql \
        testsql \
        govsql \
        reqsql \
        archsql \
        reviewsql \
        membersql rolesql idpsql \
        demosql authsql \
        tenantsql \
        modulesql \
        aisql \
        wikisql \
        problemsql \
        emergencysql \
        changemodelsql \
        changemgmtsql \
        discoverysql \
        reorgsql \
        programsql \
        setupsql \
        portfoliosql \
        privacysql \
        vendorsql \
        sectestsql \
        continuitysql \
        docplansql \
        accesssql \
        todosql \
        identityrulessql \
        assignmentssql \
        guidedsql \
        demandprojectsql \
        viewssql \
        sendbacksql \
        handoversql \
        collabsql \
        planboardsql \
        deadlinessql \
        externalsql \
        responsibilitiessql \
        processmapsql \
        regulatedsql \
        auditsql calendarsql separationsql rbacsql i18nsql \
        almsql giteasql \
        gitlabsql servicenowsql sonarsql exploitedsql \
        scenariosql githubsql \
        gatesql \
        plansql opssql \
        deploysql coresql \
        vulnsql \
        remedysql posturesql hostingsql connectsql \
        releasesql \
        pipelinesql devboardsql metricssql
fi
# Verificare anche i file rimasti dopo la rimozione di una query. In modalità
# di controllo si confronta il codice senza riscrivere il worktree.
tmp=$(mktemp -d ./.queries.XXXXXXXX)
trap 'rm -rf "$tmp"' EXIT

run_one() {
    local name="$1" dir export_queries config file build_tags=""
    case "$name" in
        requestsql|campaignsql|planningsql) dir="internal/modules/demand/internal/$name" ;;
        fundsql) dir="internal/modules/finance/funds/internal/$name" ;;
        asksql) dir="internal/modules/finance/asks/internal/$name" ;;
        itemssql|suppliersql|changesql|projectsql|oversightsql) dir="internal/modules/projects/internal/$name" ;;
        allocsql|budgetsql|structuresql) dir="internal/modules/finance/internal/$name" ;;
        visibilitysql|processsql|controlsql|fieldsql|elementsql) dir="internal/engine/internal/$name" ;;
        notifysql) dir="internal/engine/notify/internal/$name" ;;
        webhooksql) dir="internal/engine/webhooks/internal/$name" ;;
        timesql|boardsql) dir="internal/modules/work/internal/$name" ;;
        reportsql|portalsql) dir="internal/modules/report/internal/$name" ;;
        incidentsql|risksql) dir="internal/modules/risk/internal/$name" ;;
        grcsql) dir="internal/modules/grc/internal/$name" ;;
        knowledgesql) dir="internal/modules/knowledge/internal/$name" ;;
        importsql) dir="internal/modules/importer/internal/$name" ;;
        sandboxsql) dir="internal/modules/sandbox/internal/$name" ;;
        testsql) dir="internal/modules/testmgmt/internal/$name" ;;
        govsql) dir="internal/modules/governance/internal/$name" ;;
        reqsql) dir="internal/modules/requirements/internal/$name" ;;
        archsql) dir="internal/modules/architecture/internal/$name" ;;
        reviewsql) dir="internal/modules/reviews/internal/$name" ;;
        membersql|rolesql|idpsql) dir="internal/platform/admin/internal/$name" ;;
        demosql) dir="internal/devtools/demo/internal/$name"; build_tags="devtools" ;;
        authsql) dir="internal/platform/auth/internal/$name" ;;
        tenantsql) dir="internal/platform/tenant/internal/$name" ;;
        modulesql) dir="internal/platform/modules/internal/$name" ;;
        auditsql) dir="internal/platform/audit/internal/$name" ;;
        calendarsql) dir="internal/platform/calendar/internal/$name" ;;
        separationsql) dir="internal/platform/separation/internal/$name" ;;
        rbacsql) dir="internal/platform/rbac/internal/$name" ;;
        i18nsql) dir="internal/platform/i18n/internal/$name" ;;
        aisql) dir="internal/ai/internal/$name" ;;
        wikisql) dir="internal/ai/wiki/internal/$name" ;;
        problemsql) dir="internal/modules/problems/internal/$name" ;;
        emergencysql) dir="internal/modules/emergency/internal/$name" ;;
        changemodelsql) dir="internal/modules/changemodel/internal/$name" ;;
        changemgmtsql) dir="internal/modules/change/internal/$name" ;;
        discoverysql) dir="internal/modules/discovery/internal/$name" ;;
        reorgsql) dir="internal/modules/reorg/internal/$name" ;;
        programsql) dir="internal/modules/programs/internal/$name" ;;
        setupsql) dir="internal/modules/setup/internal/$name" ;;
        portfoliosql) dir="internal/modules/portfolio/internal/$name" ;;
        privacysql) dir="internal/modules/privacy/internal/$name" ;;
        vendorsql) dir="internal/modules/suppliers/internal/$name" ;;
        sectestsql) dir="internal/modules/sectest/internal/$name" ;;
        continuitysql) dir="internal/modules/continuity/internal/$name" ;;
        docplansql) dir="internal/modules/docplan/internal/$name" ;;
        accesssql) dir="internal/modules/access/internal/$name" ;;
        todosql) dir="internal/modules/todo/internal/$name" ;;
        identityrulessql) dir="internal/modules/identityrules/internal/$name" ;;
        assignmentssql) dir="internal/modules/assignments/internal/$name" ;;
        guidedsql) dir="internal/modules/guided/internal/$name" ;;
        demandprojectsql) dir="internal/modules/demandproject/internal/$name" ;;
        viewssql) dir="internal/modules/views/internal/$name" ;;
        sendbacksql) dir="internal/modules/sendback/internal/$name" ;;
        handoversql) dir="internal/modules/handover/internal/$name" ;;
        collabsql) dir="internal/modules/collab/internal/$name" ;;
        planboardsql) dir="internal/modules/planning/internal/$name" ;;
        deadlinessql) dir="internal/modules/deadlines/internal/$name" ;;
        externalsql) dir="internal/modules/externals/internal/$name" ;;
        responsibilitiessql) dir="internal/modules/responsibilities/internal/$name" ;;
        processmapsql) dir="internal/modules/processmap/internal/$name" ;;
        regulatedsql) dir="internal/modules/regulated/internal/$name" ;;
        almsql) dir="internal/modules/devsecops/connectors/alm/internal/$name" ;;
        giteasql) dir="internal/modules/devsecops/connectors/gitea/internal/$name" ;;
        gitlabsql) dir="internal/modules/devsecops/connectors/gitlab/internal/$name" ;;
        servicenowsql) dir="internal/modules/devsecops/connectors/servicenow/internal/$name" ;;
        sonarsql) dir="internal/modules/devsecops/connectors/sonar/internal/$name" ;;
        exploitedsql) dir="internal/modules/devsecops/connectors/exploited/internal/$name" ;;
        scenariosql) dir="internal/modules/devsecops/scenarios/internal/$name" ;;
        githubsql) dir="internal/modules/devsecops/connectors/github/internal/$name" ;;
        gatesql) dir="internal/modules/devsecops/internal/$name" ;;
        plansql|opssql) dir="internal/modules/devsecops/internal/$name" ;;
        deploysql|coresql) dir="internal/modules/devsecops/internal/$name" ;;
        vulnsql) dir="internal/modules/devsecops/internal/$name" ;;
        remedysql|posturesql|hostingsql|connectsql) dir="internal/modules/devsecops/internal/$name" ;;
        releasesql) dir="internal/modules/devsecops/internal/$name" ;;
        pipelinesql|devboardsql|metricssql) dir="internal/modules/devsecops/internal/$name" ;;
        approvalsql|policysql) dir="internal/engine/approval/internal/$name" ;;
        *) echo "$name" >&2; exit 1 ;;
    esac
    export_queries=false
    if [ "$name" = requestsql ]; then
        # Il nucleo inserisce le viste sulle date in un piano SQL più ampio.
        export_queries=true
    fi
    config="$tmp/$name.yaml"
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
        build_tags: "$build_tags"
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
          - column: "ext_impact.estimate_effort_days"
            go_type:
              type: "float64"
              pointer: true
          - column: "ai_calls.input_tokens"
            go_type:
              type: "int64"
              pointer: true
          - column: "ai_calls.output_tokens"
            go_type:
              type: "int64"
              pointer: true
          - column: "ai_calls.duration_ms"
            go_type:
              type: "int64"
              pointer: true
          - column: "ai_calls.cache_read_tokens"
            go_type:
              type: "int64"
              pointer: false
          - column: "ai_calls.cache_write_tokens"
            go_type:
              type: "int64"
              pointer: false
          - column: "story_ai_proposals.points"
            go_type:
              type: "float64"
              pointer: true
          - column: "ai_calls.cost_usd"
            go_type:
              type: "float64"
              pointer: false
          - column: "ai_settings.monthly_budget_usd"
            go_type:
              type: "float64"
              pointer: true
          - column: "ai_providers.price_input_usd"
            go_type:
              type: "float64"
              pointer: true
          - column: "ai_providers.price_output_usd"
            go_type:
              type: "float64"
              pointer: true
          - column: "wiki_pages.version"
            go_type:
              type: "int"
              pointer: false
          - column: "wiki_revisions.version"
            go_type:
              type: "int"
              pointer: false
          - column: "wiki_revisions.added"
            go_type:
              type: "int"
              pointer: false
          - column: "wiki_revisions.removed"
            go_type:
              type: "int"
              pointer: false
          - column: "wiki_revisions.restored_version"
            go_type:
              type: "int"
              pointer: true
          - column: "wiki_state.last_pages"
            go_type:
              type: "int"
              pointer: false
          - column: "scorecard_results.total"
            go_type:
              type: "float64"
          - column: "value_plans.baseline"
            go_type:
              type: "float64"
              pointer: true
          - column: "value_plans.target"
            go_type:
              type: "float64"
              pointer: true
          - column: "value_observations.actual"
            go_type:
              type: "float64"
              pointer: true
          - column: "code_quality.coverage"
            go_type:
              type: "float64"
              pointer: true
          - column: "code_quality.duplications"
            go_type:
              type: "float64"
              pointer: true
          - column: "code_quality.bugs"
            go_type:
              type: "int"
              pointer: true
          - column: "code_quality.vulnerabilities"
            go_type:
              type: "int"
              pointer: true
          - column: "code_quality.hotspots"
            go_type:
              type: "int"
              pointer: true
          - column: "code_quality.code_smells"
            go_type:
              type: "int"
              pointer: true
          - column: "code_quality.lines_of_code"
            go_type:
              type: "int"
              pointer: true
          - column: "gate_evidence_map.valid_days"
            go_type:
              type: "int"
              pointer: true
          - column: "environments.ordinal"
            go_type:
              type: "int"
              pointer: false
          - column: "fix_attempts.coverage_before"
            go_type:
              type: "float64"
              pointer: true
          - column: "fix_attempts.coverage_after"
            go_type:
              type: "float64"
              pointer: true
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
    local start=$SECONDS generated
    sqlc generate -f "$config"
    generated=$SECONDS
    sqlc vet -f "$config"
    printf '%s generate=%ss vet=%ss\n' "$name" "$((generated-start))" "$((SECONDS-generated))"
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
}

# La coda assegna il prossimo pacchetto al primo processo libero. A parità di storico
# si dà precedenza ai pacchetti con più SQL per non lasciare i più pesanti alla fine.
jobs=${SQLC_JOBS:-4}
[[ "$jobs" =~ ^[1-9][0-9]*$ ]] || exit 2
export tmp check
worker=$(declare -f run_one)
python3 - "$@" <<'PYTHON' > "$tmp/order"
from collections import Counter
from pathlib import Path
import sys
weights = Counter()
for path in Path("internal").rglob("*.sql"):
    weights[path.parent.name] += path.stat().st_size
for name in sorted(sys.argv[1:], key=lambda key: -weights[key]):
    print(name)
PYTHON
xargs -n 1 -P "$jobs" bash -euo pipefail -c "$worker"$'\n''run_one "$1"' _ < "$tmp/order"

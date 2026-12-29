// Package report è l'avanzamento del demand: status report periodici con semafori precompilati dai dati, dashboard
// di portafoglio con numeri che portano alla query corrispondente, portale del richiedente.
//
// Riservatezza: il modulo legge solo aggregati del budget e dei costi (budget approvati,
// cost_rollups, fotografie dell'earned value). Le transazioni non aprono mai app.finance:
// tariffe e singole voci restano invisibili anche se il codice sbagliasse una query.
// Il dettaglio per categoria e per richiesta del cruscotto si mostra solo a chi ha
// finance.read; i totali a tutti.
package report

import (
	"time"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/planning"
	"regia/internal/modules/report/core"
)

// Register crea il servizio e registra i campi di query del cruscotto sul motore.
// Va chiamato una sola volta per motore.
func Register(eng *engine.Service) *Service {
	s := New(eng)
	registerQueryFields(eng)
	eng.OnPhasesRenamed(s.phasesRenamed)
	return s
}

// New crea il servizio senza registrare nulla (per i job).
func New(eng *engine.Service) *Service {
	s := newService()
	*s.coreService = core.Service{Eng: eng, Plan: planning.New(eng), Fin: finance.New(eng, nil), Now: time.Now, MeasuresList: &core.MeasureCatalog{M: map[string]core.Measure{}}}
	s.RegisterBuiltinMeasures()
	return s
}

// ---------------------------------------------------------------------------
// Campi di query del cruscotto: ogni numero porta alla lista con la
// query che lo riproduce. I valori senza un id (driver, semaforo, obbligo) si
// confrontano su un uuid derivato dal testo (md5), con un indice dove serve.

func registerQueryFields(eng *engine.Service) {
	eng.QueryField(engine.QueryField{
		Key: "unit", Names: []string{"unita", "unit"},
		Label:   "Unità richiedente della richiesta (nome)",
		Kind:    "ref",
		Types:   []string{"business_request"},
		Source:  `select element_id, requesting_unit_id as v from ext_demand where requesting_unit_id is not null`,
		Lookup:  `select id::text, lower(name) from org_units where lower(name) = any($1)`,
		Suggest: `select name, case when archived then 'archiviata' else 'unità' end from org_units where name ilike $1 order by archived, name limit $2`,
	})
	eng.QueryField(engine.QueryField{
		Key: "driver", Names: []string{"driver", "motivazione"},
		Label:  "Motivazione della richiesta, fra quelle dell'organizzazione",
		Kind:   "ref",
		Types:  []string{"business_request"},
		Source: `select element_id, md5('driver:' || driver)::uuid as v from ext_demand where driver is not null`,
		Lookup: `select md5('driver:' || k)::uuid::text, n from (values ` + core.DriverValues + `) x(k, n) where n = any($1)
			union select md5('driver:' || key)::uuid::text, lower(name) from request_drivers where lower(name) = any($1)`,
		Suggest: `select n, 'motivazione' from (
			select coalesce(lower(d.name), x.n) as n from (values ` + core.DriverWords + `) x(k, n) left join request_drivers d on d.key = x.k
			where not coalesce(d.archived, exists (select 1 from request_drivers))
			union select lower(name) from request_drivers where name is not null and not archived) y where n ilike $1 order by n limit $2`,
	})
	eng.QueryField(engine.QueryField{
		Key: "mandatory", Names: []string{"obbligatoria", "obbligo", "mandatory"},
		Label:   "Richiesta con obbligo normativo (sì)",
		Kind:    "ref",
		Types:   []string{"business_request"},
		Source:  `select element_id, md5('mandatory')::uuid as v from ext_demand where is_mandatory`,
		Lookup:  `select md5('mandatory')::uuid::text, n from (values ('si'), ('sì'), ('yes'), ('true')) x(n) where n = any($1)`,
		Suggest: `select n, 'obbligo normativo' from (values ('sì')) x(n) where n ilike $1 limit $2`,
	})
	eng.QueryField(engine.QueryField{
		Key: "approved_budget", Names: []string{"budget_approvato"},
		Label:  "Budget approvato (presente o vuoto)",
		Kind:   "ref",
		Types:  []string{"business_request"},
		Source: `select element_id, id as v from budgets where status = 'approved' and kind <> 'forecast'`,
	})
	eng.QueryField(engine.QueryField{
		Key: "costs", Names: []string{"con_costi"},
		Label: "Costi registrati sulla richiesta, sui suoi impatti o sui figli (presente o vuoto)",
		Kind:  "ref",
		Types: []string{"business_request"},
		Source: `select element_id, element_id as v from cost_rollups
			union all select x.request_id, x.request_id from cost_rollups r join ext_impact x on x.tenant_id = r.tenant_id and x.element_id = r.element_id
			union all select e.parent_id, e.parent_id from cost_rollups r join elements e on e.tenant_id = r.tenant_id and e.id = r.element_id
				where e.parent_id is not null and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))`,
	})
	eng.QueryField(engine.QueryField{
		Key: "rag", Names: []string{"semaforo", "rag"},
		Label:   "Semaforo dell'ultimo status report: verde, giallo, rosso",
		Kind:    "ref",
		Types:   []string{"business_request"},
		Source:  `select element_id, md5('rag:' || last_overall)::uuid as v from status_report_schedules where last_overall is not null`,
		Lookup:  `select md5('rag:' || k)::uuid::text, n from (values ` + core.RagValues + `) x(k, n) where n = any($1)`,
		Suggest: `select n, 'semaforo' from (values ('verde'), ('giallo'), ('rosso')) x(n) where n ilike $1 limit $2`,
	})
	eng.QueryField(engine.QueryField{
		Key: "next_report", Names: []string{"prossimo_report", "next_report"},
		Label: "Data del prossimo status report atteso (<oggi = in ritardo)",
		Kind:  "date", DateOnly: true, Types: []string{"business_request"},
		Source: `select element_id, next_due as v from status_report_schedules where next_due is not null`,
	})
	eng.QueryField(engine.QueryField{
		Key: "review_team", Names: []string{"valutatore", "team_valutatore", "review_team"},
		Label:   "Team valutatore di una valutazione (nome o chiave)",
		Kind:    "ref",
		Types:   []string{"business_request"},
		Source:  `select element_id, unit_id as v from ext_review`,
		Lookup:  `select id::text, k from org_units, unnest(array[code, lower(name)]) k where k = any($1)`,
		Suggest: `select name, 'team valutatore' from org_units u where name ilike $1 and not archived and exists (select 1 from review_types y where y.unit_id = u.id) order by name limit $2`,
	})
	eng.QueryField(engine.QueryField{
		Key: "sla_due", Names: []string{"scadenza_sla", "sla"},
		Label: "Scadenza dello SLA delle valutazioni in corso (<oggi = in ritardo)",
		Kind:  "date", DateOnly: true, Types: []string{"business_request"},
		Source: `select element_id, due_on as v from ext_review where stage in ('submitted', 'exam') and due_on is not null`,
	})
}

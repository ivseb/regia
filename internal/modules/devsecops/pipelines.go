package devsecops

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/db"
)

// Le pipeline di un servizio nella scheda dell'applicazione: i workflow (nome, file, stato, eventi
// che li avviano, job) letti dal connettore e i controlli che le pipeline hanno riportato
// (adherence_observed.go: nome, ultimo esito e quando, link all'esecuzione).

var _ contract.WorkflowIngestor = (*Service)(nil)

const (
	maxWorkflows        = 100
	maxWorkflowTriggers = 20
	maxWorkflowJobs     = 40
)

// IngestWorkflows salva l'elenco dei workflow di un servizio, sostituendo il precedente; con
// Unreadable salva solo il motivo (l'elenco precedente resta, segnato come non aggiornato).
func (s *Service) IngestWorkflows(ctx context.Context, tx pgx.Tx, actor engine.Actor, set contract.WorkflowSet) error {
	name := clip(set.Service.Name, 200)
	if name == "" {
		name = clip(set.Service.Repository, 200)
	}
	var serviceID string
	if err := tx.QueryRow(ctx, "select id::text from services where lower(name) = lower($1)", name).Scan(&serviceID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // servizio non (ancora) registrato
		}
		return err
	}
	at := set.At
	if at.IsZero() {
		at = time.Now()
	}
	if set.Unreadable != "" {
		_, err := tx.Exec(ctx, `insert into service_workflow_reads (tenant_id, service_id, status, reason, read_at) values (app_tenant(), $1, 'unreadable', $2, $3)
			on conflict (tenant_id, service_id) do update set status = 'unreadable', reason = excluded.reason, read_at = excluded.read_at`,
			serviceID, clip(set.Unreadable, 40), at.UTC())
		return err
	}
	if _, err := tx.Exec(ctx, `delete from service_workflows where service_id = $1`, serviceID); err != nil {
		return err
	}
	items := set.Items
	if len(items) > maxWorkflows {
		items = items[:maxWorkflows]
	}
	for _, w := range items {
		if w.ExternalID == "" || w.Name == "" {
			continue
		}
		var upd any
		if !w.UpdatedAt.IsZero() {
			upd = w.UpdatedAt.UTC()
		}
		if _, err := tx.Exec(ctx, `insert into service_workflows (tenant_id, id, service_id, external_id, name, path, state, url, triggers, jobs, updated_at)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10) on conflict (tenant_id, service_id, external_id) do nothing`,
			db.NewID(), serviceID, clip(w.ExternalID, 60), clip(w.Name, 200), clip(w.Path, 300), clip(w.State, 40), clip(cleanURL(w.URL), 500),
			capStrings(w.Triggers, maxWorkflowTriggers, 60), capStrings(w.Jobs, maxWorkflowJobs, 120), upd); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `insert into service_workflow_reads (tenant_id, service_id, status, reason, read_at) values (app_tenant(), $1, 'ok', '', $2)
		on conflict (tenant_id, service_id) do update set status = 'ok', reason = '', read_at = excluded.read_at`, serviceID, at.UTC())
	return err
}

// capStrings tiene al massimo n stringhe, ciascuna lunga al più max caratteri; mai nil.
func capStrings(in []string, n, max int) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if len(out) == n {
			break
		}
		if s = clip(s, max); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// WorkflowView è un workflow di un servizio.
type WorkflowView struct {
	Name      string     `json:"name"`
	Path      string     `json:"path"`
	State     string     `json:"state"`
	URL       string     `json:"url"`
	Triggers  []string   `json:"triggers"`
	Jobs      []string   `json:"jobs"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// ServicePipelines sono le pipeline di un servizio.
type ServicePipelines struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Repository *string `json:"repository"`
	// WorkflowsStatus: ok (elenco letto), unreadable (il collegamento non lo legge: WorkflowsReason
	// dice perché) o unknown (nessun connettore l'ha ancora letto).
	WorkflowsStatus string         `json:"workflows_status"`
	WorkflowsReason string         `json:"workflows_reason,omitempty"`
	WorkflowsReadAt *time.Time     `json:"workflows_read_at"`
	Workflows       []WorkflowView `json:"workflows"`
	// Checks, LastRun e Runs: i controlli riportati dalle pipeline negli ultimi 90 giorni.
	Checks  []ObservedCheck `json:"checks"`
	LastRun *ObservedRun    `json:"last_run"`
	Runs    int             `json:"runs"`
}

// ApplicationPipelines è la risposta di GET /api/v1/devsecops/elements/{ref}/pipelines.
type ApplicationPipelines struct {
	Services []ServicePipelines `json:"services"`
}

// ApplicationPipelines elenca per ogni servizio dell'applicazione (o delle applicazioni di un
// asset logico) i workflow e i controlli osservati.
func (s *Service) ApplicationPipelines(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ApplicationPipelines, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	id, _, _, typ, err := elementRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	var appIDs []string
	switch typ {
	case architecture.AssetType:
		if appIDs, err = assetApps(ctx, tx, id); err != nil {
			return nil, err
		}
	case architecture.AppType:
		appIDs = []string{id}
	default:
		return nil, engine.InvalidCode("validation.devsecops.pipeline_ref_scope", "ref", "il pannello è di un asset logico o di un'applicazione")
	}
	out := &ApplicationPipelines{Services: []ServicePipelines{}}
	if len(appIDs) == 0 {
		return out, nil
	}
	def, _, err := LoadPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	obs, err := observedPipelinesOf(ctx, tx, actor, def, appIDs)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select s.id::text, s.name, s.repository from services s
		where s.archived_at is null and s.application_element_id = any($1::uuid[]) order by s.name`, appIDs)
	if err != nil {
		return nil, err
	}
	at := map[string]int{}
	var sv ServicePipelines
	if _, err := pgx.ForEachRow(rows, []any{&sv.ID, &sv.Name, &sv.Repository}, func() error {
		x := sv
		x.WorkflowsStatus, x.Workflows, x.Checks = "unknown", []WorkflowView{}, []ObservedCheck{}
		at[x.ID] = len(out.Services)
		out.Services = append(out.Services, x)
		return nil
	}); err != nil {
		return nil, err
	}
	for _, o := range obs.Services {
		if i, ok := at[o.ID]; ok {
			sp := &out.Services[i]
			sp.Checks, sp.LastRun, sp.Runs = o.Checks, o.LastRun, o.Runs
		}
	}
	if len(out.Services) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(at))
	for _, s := range out.Services {
		ids = append(ids, s.ID)
	}
	rr, err := tx.Query(ctx, `select service_id::text, status, reason, read_at from service_workflow_reads where service_id = any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	var sid, status, reason string
	var readAt time.Time
	if _, err := pgx.ForEachRow(rr, []any{&sid, &status, &reason, &readAt}, func() error {
		sp := &out.Services[at[sid]]
		t := readAt.UTC()
		sp.WorkflowsStatus, sp.WorkflowsReason, sp.WorkflowsReadAt = status, reason, &t
		return nil
	}); err != nil {
		return nil, err
	}
	wr, err := tx.Query(ctx, `select service_id::text, name, path, state, url, triggers, jobs, updated_at from service_workflows
		where service_id = any($1::uuid[]) order by lower(name), path`, ids)
	if err != nil {
		return nil, err
	}
	var w WorkflowView
	if _, err := pgx.ForEachRow(wr, []any{&sid, &w.Name, &w.Path, &w.State, &w.URL, &w.Triggers, &w.Jobs, &w.UpdatedAt}, func() error {
		x := w
		if x.UpdatedAt != nil {
			t := x.UpdatedAt.UTC()
			x.UpdatedAt = &t
		}
		sp := &out.Services[at[sid]]
		sp.Workflows = append(sp.Workflows, x)
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

package pipeline

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
)

// Le pipeline di un servizio nella scheda dell'applicazione: i workflow (nome, file, stato, eventi
// che li avviano, job) letti dal connettore e i controlli che le pipeline hanno riportato
// (adherence_observed.go: nome, ultimo esito e quando, link all'esecuzione).

const (
	maxWorkflows        = 100
	maxWorkflowTriggers = 20
	maxWorkflowJobs     = 40
)

// IngestWorkflows salva l'elenco dei workflow di un servizio, sostituendo il precedente; con
// Unreadable salva solo il motivo (l'elenco precedente resta, segnato come non aggiornato).
func (s *Service) IngestWorkflows(ctx context.Context, tx pgx.Tx, actor engine.Actor, set contract.WorkflowSet) error {
	name := core.Clip(set.Service.Name, 200)
	if name == "" {
		name = core.Clip(set.Service.Repository, 200)
	}
	q := pipelinesql.New(tx)
	serviceID, err := q.ServiceIDByName(ctx, name)
	if err != nil {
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
		return q.WorkflowReadUnreadable(ctx, pipelinesql.WorkflowReadUnreadableParams{ServiceID: serviceID, Reason: core.Clip(set.Unreadable, 40), ReadAt: at.UTC()})
	}
	if err := q.WorkflowsClear(ctx, serviceID); err != nil {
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
		var upd *time.Time
		if !w.UpdatedAt.IsZero() {
			t := w.UpdatedAt.UTC()
			upd = &t
		}
		if err := q.WorkflowAdd(ctx, pipelinesql.WorkflowAddParams{ID: db.NewID(), ServiceID: serviceID, ExternalID: core.Clip(w.ExternalID, 60), Name: core.Clip(w.Name, 200),
			Path: core.Clip(w.Path, 300), State: core.Clip(w.State, 40), Url: core.Clip(vulns.CleanURL(w.URL), 500), Triggers: capStrings(w.Triggers, maxWorkflowTriggers, 60),
			Jobs: capStrings(w.Jobs, maxWorkflowJobs, 120), UpdatedAt: upd}); err != nil {
			return err
		}
	}
	return q.WorkflowReadOk(ctx, pipelinesql.WorkflowReadOkParams{ServiceID: serviceID, ReadAt: at.UTC()})
}

// capStrings tiene al massimo n stringhe, ciascuna lunga al più max caratteri; mai nil.
func capStrings(in []string, n, max int) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if len(out) == n {
			break
		}
		if s = core.Clip(s, max); s != "" {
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

// visibleApps toglie le applicazioni riservate che chi legge non vede: un asset ne riunisce più d'una.
func visibleApps(ctx context.Context, tx pgx.Tx, ids []string) ([]string, error) {
	hidden, err := core.HiddenApps(ctx, tx, ids)
	if err != nil || len(hidden) == 0 {
		return ids, err
	}
	return slices.DeleteFunc(ids, func(id string) bool { return hidden[id] }), nil
}

// ApplicationPipelines elenca per ogni servizio dell'applicazione (o delle applicazioni di un
// asset logico) i workflow e i controlli osservati.
func (s *Service) ApplicationPipelines(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ApplicationPipelines, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	id, _, _, typ, err := vulns.ElementRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	var appIDs []string
	switch typ {
	case architecture.AssetType:
		if appIDs, err = vulns.AssetApps(ctx, tx, id); err != nil {
			return nil, err
		}
	case architecture.AppType:
		appIDs = []string{id}
	default:
		return nil, engine.InvalidCode("validation.devsecops.pipeline_ref_scope", "ref", "il pannello è di un asset logico o di un'applicazione")
	}
	out := &ApplicationPipelines{Services: []ServicePipelines{}}
	if appIDs, err = visibleApps(ctx, tx, appIDs); err != nil {
		return nil, err
	}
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
	q := pipelinesql.New(tx)
	services, err := q.PipelineServices(ctx, appIDs)
	if err != nil {
		return nil, err
	}
	at := map[string]int{}
	for _, r := range services {
		x := ServicePipelines{ID: r.ID, Name: r.Name, Repository: r.Repository, WorkflowsStatus: "unknown", Workflows: []WorkflowView{}, Checks: []ObservedCheck{}}
		at[x.ID] = len(out.Services)
		out.Services = append(out.Services, x)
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
	reads, err := q.WorkflowReads(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range reads {
		sp := &out.Services[at[r.ServiceID]]
		t := r.ReadAt.UTC()
		sp.WorkflowsStatus, sp.WorkflowsReason, sp.WorkflowsReadAt = r.Status, r.Reason, &t
	}
	flows, err := q.WorkflowsOfServices(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, f := range flows {
		x := WorkflowView{Name: f.Name, Path: f.Path, State: f.State, URL: f.Url, Triggers: f.Triggers, Jobs: f.Jobs, UpdatedAt: f.UpdatedAt}
		if x.UpdatedAt != nil {
			t := x.UpdatedAt.UTC()
			x.UpdatedAt = &t
		}
		sp := &out.Services[at[f.ServiceID]]
		sp.Workflows = append(sp.Workflows, x)
	}
	return out, nil
}

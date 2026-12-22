package release

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/pipeline"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// ReleaseWindow è l'intervallo dei commit di un rilascio: (From, To].
type ReleaseWindow struct {
	From            *time.Time `json:"from"`
	To              time.Time  `json:"to"`
	PreviousVersion *string    `json:"previous_version"`
}

// ReleaseDetail è la risposta di GET /api/v1/devsecops/releases/{id}.
type ReleaseDetail struct {
	Dependencies   []ScopeDependency  `json:"dependencies,omitempty"`
	Conflicts      []CalendarConflict `json:"conflicts,omitempty"`
	Office         bool               `json:"office"`
	Duties         []ReleaseDuty      `json:"duties,omitempty"`
	ChangeManagers []string           `json:"change_managers,omitempty"`
	Operations     []string           `json:"operations,omitempty"`
	Removed        []ScopeRemoval     `json:"removed,omitempty"`
	Release        vulns.ReleaseView  `json:"release"`
	Window         ReleaseWindow      `json:"window"`
	Items          []plan.ReleaseItem `json:"items"`
	// Hidden: elementi del rilascio che chi guarda non può leggere (solo il numero).
	Hidden int `json:"hidden"`
	// Commits: commit legati a un elemento nella finestra (anche quelli degli elementi nascosti).
	Commits int `json:"commits"`
	// CanLinkRequest: chi guarda può collegare il change del rilascio a una richiesta.
	CanLinkRequest bool `json:"can_link_request"`
	// Plan: il rilascio pianificato (plans.go). Con Plan.Status «planned» la pipeline non l'ha
	// ancora dichiarato: Release porta i dati del piano e Window non conta.
	Plan *plan.PlanView `json:"plan"`
	// ScheduledWindow: quando esce, dal change o dal piano; nil se non si sa (plan/release_window.go).
	ScheduledWindow *plan.ScheduledWindow `json:"scheduled_window"`
	// CanManage: chi guarda può collegare e togliere gli elementi (release manager).
	CanManage bool `json:"can_manage"`
	// Grantors: chi può concedere il ruolo «Release manager», per chi non può gestire.
	Grantors []string `json:"grantors"`
	// ChangeURL: il change nello strumento esterno (oggi ServiceNow, se il connettore lo legge).
	ChangeURL string `json:"change_url"`
	// Security e Arrived: la sicurezza della versione e dove è arrivata (release_security.go).
	Security *ReleaseSecurity `json:"security"`
	Arrived  []ArrivedEnv     `json:"arrived"`
	// Changes: commit, CVE e pacchetti cambiati rispetto al rilascio precedente (release_changes.go).
	Changes *ReleaseChanges `json:"changes"`
	// Next: il prossimo passo di un rilascio pianificato; Declare: la registrazione a mano (plans_manual.go).
	Next    *NextStep    `json:"next"`
	Declare *DeclareInfo `json:"declare"`
	// CanSetChange: chi guarda può collegare o cambiare il change del rilascio già uscito (release_void.go).
	// CanVoid: può annullare la registrazione a mano.
	CanSetChange bool `json:"can_set_change"`
	CanVoid      bool `json:"can_void"`
}

const maxReleaseItems = 500

// ReleaseDetailOf restituisce il rilascio e gli elementi che contiene. L'id può essere anche
// quello di un rilascio pianificato: agganciato, vale il rilascio della pipeline.
func (s *Service) ReleaseDetailOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*ReleaseDetail, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	if err := plan.TargetReadable(ctx, tx, id); err != nil {
		return nil, err
	}
	rels, linked, err := s.locateRelease(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if len(rels) == 0 {
		out, err := s.planDetail(ctx, tx, actor, linked)
		if err != nil {
			return nil, err
		}
		return out, s.scopeContext(ctx, tx, actor, out)
	}
	out := &ReleaseDetail{Release: rels[0], Items: []plan.ReleaseItem{}, Plan: linked}
	if err := s.fillReleaseDetail(ctx, tx, actor, out); err != nil {
		return nil, err
	}
	return out, nil
}

// locateRelease cerca il rilascio dell'id, oppure il piano che lo porta. Se
// il piano non è ancora agganciato a un rilascio restituisce solo il piano.
func (s *Service) locateRelease(ctx context.Context, tx pgx.Tx, id string) ([]vulns.ReleaseView, *plan.PlanView, error) {
	rels, err := vulns.LoadReleases(ctx, tx, "r.id = $1", id)
	if err != nil {
		return nil, nil, err
	}
	var linked *plan.PlanView
	if len(rels) == 0 {
		plans, err := s.LoadPlans(ctx, tx, "p.id = $1", id)
		if err != nil {
			return nil, nil, err
		}
		if len(plans) == 0 {
			return nil, nil, engine.ErrNotFound
		}
		linked = &plans[0]
		if linked.ReleaseID == nil {
			return nil, linked, nil
		}
		if rels, err = vulns.LoadReleases(ctx, tx, "r.id = $1", *linked.ReleaseID); err != nil {
			return nil, nil, err
		}
		if len(rels) == 0 {
			return nil, nil, engine.ErrNotFound
		}
		return rels, linked, nil
	}
	plans, err := s.LoadPlans(ctx, tx, "p.release_id = $1", id)
	if err != nil {
		return nil, nil, err
	}
	if len(plans) > 0 {
		linked = &plans[0]
	}
	return rels, linked, nil
}

func (s *Service) fillReleaseDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *ReleaseDetail) error {
	linked := out.Plan
	var err error
	if err := s.detailCommon(ctx, tx, actor, out); err != nil {
		return err
	}
	out.CanVoid = out.CanManage && out.Release.Manual != nil && out.Release.Voided == nil
	out.CanSetChange = out.CanManage && out.Release.Voided == nil && (linked == nil || linked.Asset == nil)
	if linked != nil {
		if out.Next, err = nextStep(ctx, tx, linked); err != nil {
			return err
		}
	}
	items, w, total, err := s.releaseItems(ctx, tx, actor, out.Release.ID)
	if err != nil {
		return err
	}
	out.Window = w
	out.Commits = total
	for _, it := range items {
		if it.ID == "" {
			out.Hidden++
			continue
		}
		out.Items = append(out.Items, it)
	}
	if err := s.scopeContext(ctx, tx, actor, out); err != nil {
		return err
	}
	if err := releaseSecurity(ctx, tx, out); err != nil {
		return err
	}
	if out.Release.ServiceID != "" && out.Release.Version != "" {
		if out.Changes, err = releaseChanges(ctx, tx, out.Release.ServiceID, out.Release.Version, w); err != nil {
			return err
		}
	}
	return nil
}

// detailCommon: permessi di chi guarda, chi concede il ruolo e il change esterno.
func (s *Service) detailCommon(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *ReleaseDetail) error {
	var err error
	out.CanManage, out.Grantors = plan.CanManageReleases(actor), []string{}
	if !out.CanManage {
		if out.Grantors, err = plan.Grantors(ctx, tx); err != nil {
			return err
		}
	}
	// La finestra: del change se c'è, altrimenti quella scritta sul piano (plan/release_window.go).
	var numbers, planIDs []string
	if out.Release.ChangeNumber != nil && *out.Release.ChangeNumber != "" {
		numbers = append(numbers, *out.Release.ChangeNumber)
	}
	if out.Plan != nil {
		planIDs = append(planIDs, out.Plan.ID)
	}
	byChange, byPlan, err := plan.Windows(ctx, tx, numbers, planIDs)
	if err != nil {
		return err
	}
	if len(numbers) > 0 {
		out.ScheduledWindow = byChange[numbers[0]]
	}
	if out.ScheduledWindow == nil && out.Plan != nil {
		out.ScheduledWindow = byPlan[out.Plan.ID]
	}
	if ch := out.Release.Change; ch != nil {
		if out.CanLinkRequest, err = plan.CanLinkChange(ctx, tx, actor, sqlval.Deref(ch.RequestID)); err != nil {
			return err
		}
		sn, err := certServiceNow(ctx, tx, &CertChange{Number: ch.Number, Aliases: ch.Aliases})
		if err != nil {
			return err
		}
		if sn != nil {
			out.ChangeURL = vulns.CleanURL(sn.URL)
		}
	}
	return nil
}

// planDetail: il rilascio pianificato non ancora dichiarato dalla pipeline, con gli elementi
// collegati a mano. Release porta i dati del piano (servizio o applicazione, ambiente, data).
func (s *Service) planDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *plan.PlanView) (*ReleaseDetail, error) {
	name := sqlval.Deref(p.Service)
	if name == "" {
		name = sqlval.Deref(p.Application)
	}
	if name == "" {
		name = sqlval.Deref(p.Space)
	}
	at := p.CreatedAt
	if p.PlannedFor != nil {
		if t, err := time.Parse(time.DateOnly, *p.PlannedFor); err == nil {
			at = t
		}
	}
	r := vulns.ReleaseView{ID: p.ID, Service: name, ApplicationID: p.ApplicationID, Application: p.Application, Environment: p.Environment,
		Production: p.Production, Version: p.Version, At: at, Change: p.Change, Checks: []contract.CheckResult{}}
	if p.Change != nil {
		r.ChangeNumber = &p.Change.Number
	}
	out := &ReleaseDetail{Release: r, Window: ReleaseWindow{To: at}, Items: []plan.ReleaseItem{}, Plan: p}
	if err := s.detailCommon(ctx, tx, actor, out); err != nil {
		return nil, err
	}
	var err error
	if out.Next, err = nextStep(ctx, tx, p); err != nil {
		return nil, err
	}
	if out.Declare, err = declareInfo(ctx, tx, actor, p); err != nil {
		return nil, err
	}
	items, err := s.planItems(ctx, tx, actor, p.ID)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.ID == "" {
			out.Hidden++
			continue
		}
		out.Items = append(out.Items, it)
	}
	return out, nil
}

// planItems: gli elementi collegati a mano al piano, con quelli che l'attore non legge lasciati
// con ID vuoto.
func (s *Service) planItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, planID string) ([]plan.ReleaseItem, error) {
	items, err := plan.ManualItems(ctx, tx, "", planID)
	if err != nil {
		return nil, err
	}
	return s.hideUnreadable(ctx, tx, actor, items)
}

// hideUnreadable svuota gli elementi che l'attore non legge (il chiamante li conta) e ordina:
// prima le novità, poi le correzioni, poi il resto; dentro il gruppo l'ordine ricevuto.
func (s *Service) hideUnreadable(ctx context.Context, tx pgx.Tx, actor engine.Actor, items []plan.ReleaseItem) ([]plan.ReleaseItem, error) {
	for i := range items {
		ok, err := s.Eng.CanRead(ctx, tx, actor, items[i].ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			items[i] = plan.ReleaseItem{}
		}
	}
	order := map[string]int{plan.NoteNew: 0, plan.NoteFix: 1, plan.NoteOther: 2}
	sort.SliceStable(items, func(a, b int) bool { return order[items[a].Group] < order[items[b].Group] })
	return items, nil
}

// releaseWindow calcola l'intervallo dei commit del rilascio. To è il primo deploy riuscito
// di questa versione nell'ambiente (o la data del rilascio, se precede); From è l'ultimo
// deploy riuscito, o rilascio, di un'altra versione prima di To.
func releaseWindow(ctx context.Context, tx pgx.Tx, releaseID string) (svcID string, w ReleaseWindow, err error) {
	q := releasesql.New(tx)
	origin, err := q.ReleaseOrigin(ctx, releaseID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = engine.ErrNotFound
		}
		return
	}
	// environment_id nullo: versione pubblicata, la finestra si misura tra le versioni del servizio.
	svcID, version := origin.ServiceID, origin.Version
	first, err := q.FirstSuccessfulDeploy(ctx, releasesql.FirstSuccessfulDeployParams{ServiceID: svcID, EnvironmentID: origin.EnvironmentID, Version: version})
	if err != nil {
		return
	}
	w.To = origin.ReleasedAt.UTC()
	if first != nil && first.Before(w.To) {
		w.To = first.UTC()
	}
	prev, err := q.PreviousRelease(ctx, releasesql.PreviousReleaseParams{ServiceID: svcID, EnvironmentID: origin.EnvironmentID, Before: w.To, Version: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return svcID, w, nil
	}
	if err != nil {
		return
	}
	from := prev.At.UTC()
	w.From, w.PreviousVersion = &from, &prev.Version
	return svcID, w, nil
}

// releaseItems: gli elementi del rilascio, con quelli che l'attore non legge lasciati con ID
// vuoto (il chiamante li conta). Restituisce anche il numero di commit nella finestra.
func (s *Service) releaseItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, releaseID string) ([]plan.ReleaseItem, ReleaseWindow, int, error) {
	svcID, w, err := releaseWindow(ctx, tx, releaseID)
	if err != nil {
		return nil, w, 0, err
	}
	rows, err := releasesql.New(tx).WindowCommitItems(ctx, releasesql.WindowCommitItemsParams{ServiceID: svcID, FromAt: w.From, ToAt: w.To, MaxRows: maxReleaseItems})
	if err != nil {
		return nil, w, 0, err
	}
	items := make([]plan.ReleaseItem, len(rows))
	for i, r := range rows {
		items[i] = plan.ReleaseItem{ID: r.EID, Key: r.Ref, Title: r.Title, Type: r.Key, TypeName: r.Name, State: r.State, StateCategory: r.StateCategory,
			Commits: int(r.N), Continues: r.Continues, Group: plan.NoteGroup(r.Key)}
	}
	total := 0
	for i := range items {
		total += items[i].Commits
	}
	// Gli elementi collegati a mano (plans.go): se c'è già dai commit si segna solo il «a mano».
	manual, err := plan.ManualItems(ctx, tx, releaseID, "")
	if err != nil {
		return nil, w, 0, err
	}
	for _, m := range manual {
		found := false
		for i := range items {
			if items[i].ID == m.ID {
				items[i].Manual, found = m.Manual, true
			}
		}
		if !found {
			items = append(items, m)
		}
	}
	items, err = withInclusion(ctx, tx, releaseID, items)
	if err != nil {
		return nil, w, 0, err
	}
	if items, err = s.hideUnreadable(ctx, tx, actor, items); err != nil {
		return nil, w, 0, err
	}
	return items, w, total, nil
}

// ProductionItem è un elemento discendente con codice.
type ProductionItem struct {
	Key           string                      `json:"key"`
	Title         string                      `json:"title"`
	Type          string                      `json:"type"`
	TypeName      string                      `json:"type_name"`
	State         string                      `json:"state"`
	StateCategory string                      `json:"state_category"`
	Production    *pipeline.ElementProduction `json:"production"`
}

// Production è la risposta di GET /api/v1/elements/{ref}/production.
type Production struct {
	// Self: l'elemento stesso, se ha commit.
	Self *pipeline.ElementProduction `json:"self"`
	// Items: gli elementi discendenti (figli, nipoti…) con almeno un commit, visibili.
	Items        []ProductionItem `json:"items"`
	Total        int              `json:"total"`         // discendenti con codice
	InProduction int              `json:"in_production"` // di questi, in produzione
	LastAt       *time.Time       `json:"last_at"`       // l'ingresso in produzione più recente
}

const maxProductionItems = 300

// ProductionOf: lo stato di produzione dell'elemento (il chiamante ha già verificato che sia
// visibile) e dei suoi discendenti con codice: richiesta → impatti → epic → story.
func (s *Service) ProductionOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (*Production, error) {
	out := &Production{Items: []ProductionItem{}}
	rows, err := releasesql.New(tx).ProductionDescendants(ctx, releasesql.ProductionDescendantsParams{ElementID: elementID, MaxRows: maxProductionItems})
	if err != nil {
		return nil, err
	}
	type desc struct {
		id string
		ProductionItem
	}
	all := make([]desc, len(rows))
	for i, r := range rows {
		all[i] = desc{id: r.EID, ProductionItem: ProductionItem{Key: r.Ref, Title: r.Title, Type: r.Key, TypeName: r.Name, State: r.State, StateCategory: r.StateCategory}}
	}
	ids := []string{elementID}
	var visible []desc
	for _, d := range all {
		ok, err := s.Eng.CanRead(ctx, tx, actor, d.id)
		if err != nil {
			return nil, err
		}
		if ok {
			visible = append(visible, d)
			ids = append(ids, d.id)
		}
	}
	prod, err := pipeline.ProductionOf(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	out.Self = prod[elementID]
	for _, d := range visible {
		d.Production = prod[d.id]
		out.Items = append(out.Items, d.ProductionItem)
		out.Total++
		if d.Production != nil && d.Production.InProduction {
			out.InProduction++
			if out.LastAt == nil || d.Production.At.After(*out.LastAt) {
				out.LastAt = d.Production.At
			}
		}
	}
	return out, nil
}

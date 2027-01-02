package plan

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/plansql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Elenco dei rilasci

// ReleaseRow è una riga dell'elenco dei rilasci: un rilascio della pipeline o uno pianificato.
type ReleaseRow struct {
	Kind         string     `json:"kind"` // release | plan
	ID           string     `json:"id"`
	Version      string     `json:"version"`
	Service      string     `json:"service"`
	Application  string     `json:"application"`
	AppCode      string     `json:"application_code"`
	AppKey       string     `json:"application_key"`
	Space        string     `json:"space"`
	Environment  string     `json:"environment"`
	Production   bool       `json:"production"`
	Status       string     `json:"status"` // planned | published | released | production | cancelled
	At           *time.Time `json:"at"`
	PlannedFor   *string    `json:"planned_for"`
	ChangeNumber *string    `json:"change_number"`
	RequestKey   *string    `json:"request_key"`
	RequestTitle *string    `json:"request_title"`
	PlanID       *string    `json:"plan_id"`
	ManualItems  int        `json:"manual_items"`
	// Current: è la versione che gira adesso (l'ultima del servizio in quell'ambiente). Le
	// versioni superate da una più recente restano «released», non «production».
	Current bool `json:"current"`
	// RunningIn: per una versione pubblicata (senza un ambiente suo), gli ambienti dove gira adesso.
	// Vuoto: non risulta installata.
	RunningIn []string `json:"running_in"`
	// Manual: il rilascio è stato dichiarato a mano, senza pipeline (plans_manual.go).
	Manual *vulns.ManualDecl `json:"manual,omitempty"`
	// ScheduledWindow: quando esce, dal change o dal piano (release_window.go); nil se non si sa.
	ScheduledWindow *ScheduledWindow `json:"scheduled_window"`
}

// ReleaseFilter filtra l'elenco: change (numero o chiave della richiesta, anche in parte),
// ambiente, stato (vuoto = tutti tranne gli annullati) e applicazione (chiave o codice).
type ReleaseFilter struct {
	Exact         bool
	Limit, Offset int
	Query         string
	Change        string
	Environment   string
	Status        string
	Application   string
	Sort          string // application, status, date, manual; vuoto: i pianificati prima, poi i più recenti
	Desc          bool
}

// ReleaseApp è un'applicazione del filtro dell'elenco dei rilasci.
type ReleaseApp struct {
	Key  string `json:"key"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// ReleaseList è la risposta di GET /api/v1/devsecops/releases.
type ReleaseList struct {
	Items []ReleaseRow `json:"items"`
	// Total: quanti rilasci rispondono ai filtri, non solo quelli della pagina.
	Total        int      `json:"total"`
	Environments []string `json:"environments"`
	Truncated    bool     `json:"truncated"`
	// Spaces: gli spazi di lavoro dei team, per pianificare un rilascio senza applicazione.
	Spaces  []SpaceRef `json:"spaces"`
	CanPlan bool       `json:"can_plan"`
	// Applications: le applicazioni che hanno rilasci o rilasci pianificati, per il filtro dell'elenco.
	Applications []ReleaseApp `json:"applications"`
	// Grantors: chi può concedere il ruolo «Release manager», per chi non può pianificare.
	Grantors []string `json:"grantors"`
}

const maxReleaseRows = 200

// Releases elenca i rilasci della pipeline e quelli pianificati (non ancora agganciati).
func (s *Service) Releases(ctx context.Context, tx pgx.Tx, actor engine.Actor, f ReleaseFilter) (*ReleaseList, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	switch f.Status {
	case "", "planned", "published", "released", "production", "cancelled":
	default:
		return nil, engine.InvalidValue("status", "stato sconosciuto: %s", f.Status)
	}
	if !slices.Contains([]string{"", "application", "status", "date", "manual"}, f.Sort) {
		return nil, engine.InvalidValue("sort", "ordinamento sconosciuto: %s", f.Sort)
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit < 1 || limit > maxReleaseRows {
		limit = maxReleaseRows
	}
	params := plansql.ReleaseListParams{Change: strings.TrimSpace(f.Change), Exact: f.Exact,
		Environment: core.NormEnv(f.Environment), Status: f.Status, Application: strings.TrimSpace(f.Application),
		Search: strings.TrimSpace(f.Query), RowOffset: int64(max(f.Offset, 0)), RowLimit: int64(limit + 1), ProductionEnvs: st.ProductionEnvs,
		Sort: f.Sort, Descending: f.Desc}
	rows, err := plansql.New(tx).ReleaseList(ctx, params)
	if err != nil {
		return nil, err
	}
	total, err := releaseTotal(ctx, tx, rows, params)
	if err != nil {
		return nil, err
	}
	items := make([]ReleaseRow, 0, len(rows))
	for _, r := range rows {
		items = append(items, releaseListRowOf(r))
	}
	out := &ReleaseList{Items: items, Total: total, Environments: []string{}, CanPlan: CanManageReleases(actor), Grantors: []string{}}
	if len(out.Items) > limit {
		out.Items, out.Truncated = out.Items[:limit], true
	}
	if err := attachReleaseWindows(ctx, tx, out.Items); err != nil {
		return nil, err
	}
	if err := fillReleaseLookups(ctx, tx, out, st); err != nil {
		return nil, err
	}
	if !out.CanPlan {
		if out.Grantors, err = Grantors(ctx, tx); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// releaseTotal è il totale dei filtri, che ogni riga porta con sé. Una pagina oltre la fine non ha righe: si rilegge la prima.
func releaseTotal(ctx context.Context, tx pgx.Tx, rows []plansql.ReleaseListRow, params plansql.ReleaseListParams) (int, error) {
	if len(rows) == 0 && params.RowOffset > 0 {
		params.RowOffset, params.RowLimit = 0, 1
		first, err := plansql.New(tx).ReleaseList(ctx, params)
		if err != nil {
			return 0, err
		}
		rows = first
	}
	if len(rows) == 0 {
		return 0, nil
	}
	return int(rows[0].Total), nil
}

func attachReleaseWindows(ctx context.Context, tx pgx.Tx, items []ReleaseRow) error {
	numbers, planIDs := []string{}, []string{}
	for _, x := range items {
		if x.ChangeNumber != nil && *x.ChangeNumber != "" {
			numbers = append(numbers, *x.ChangeNumber)
		}
		if x.PlanID != nil {
			planIDs = append(planIDs, *x.PlanID)
		}
	}
	byChange, byPlan, err := Windows(ctx, tx, numbers, planIDs)
	if err != nil {
		return err
	}
	for i := range items {
		x := &items[i]
		if x.ChangeNumber != nil {
			x.ScheduledWindow = byChange[*x.ChangeNumber]
		}
		if x.ScheduledWindow == nil && x.PlanID != nil {
			x.ScheduledWindow = byPlan[*x.PlanID]
		}
	}
	return nil
}

// fillReleaseLookups riempie gli elenchi di appoggio dei filtri: ambienti, applicazioni, spazi.
func fillReleaseLookups(ctx context.Context, tx pgx.Tx, out *ReleaseList, st core.Settings) error {
	var err error
	q := plansql.New(tx)
	if out.Environments, err = q.ReleaseEnvironments(ctx); err != nil {
		return err
	}
	for _, e := range st.ProductionEnvs {
		found := false
		for _, x := range out.Environments {
			found = found || strings.EqualFold(x, e)
		}
		if !found {
			out.Environments = append(out.Environments, e)
		}
	}
	apps, err := q.ReleaseApplications(ctx)
	if err != nil {
		return err
	}
	out.Applications = make([]ReleaseApp, 0, len(apps))
	for _, a := range apps {
		out.Applications = append(out.Applications, ReleaseApp(a))
	}
	spaces, err := q.ProjectSpaces(ctx)
	if err != nil {
		return err
	}
	out.Spaces = make([]SpaceRef, 0, len(spaces))
	for _, sp := range spaces {
		out.Spaces = append(out.Spaces, SpaceRef(sp))
	}
	return nil
}

// releaseListRowOf converte la riga dell'elenco; la finestra si aggiunge dopo, per l'insieme.
func releaseListRowOf(r plansql.ReleaseListRow) ReleaseRow {
	x := ReleaseRow{Kind: r.Kind, ID: r.ID, Version: r.Version, Service: r.Service, Application: r.Application, AppCode: r.AppCode,
		AppKey: r.AppKey, Space: r.Space, Environment: r.Environment, Production: r.Production, Status: r.Status, At: r.At,
		PlannedFor: r.PlannedFor, ChangeNumber: r.ChangeNumber, RequestKey: r.RequestKey, RequestTitle: r.RequestTitle,
		PlanID: r.PlanID, ManualItems: int(r.ManualItems), Current: r.IsCur, RunningIn: r.RunningIn}
	if r.ManualAt != nil {
		x.Manual = &vulns.ManualDecl{By: r.ManualBy, At: r.ManualAt.UTC(), Reason: sqlval.Deref(r.ManualReason)}
	}
	if x.At != nil {
		t := x.At.UTC()
		x.At = &t
	}
	return x
}

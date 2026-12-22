package devsecops

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/plansql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Rilasci pianificati ed elementi collegati a mano (
// docs/releases.md, migrazione 0190).
//
// Un rilascio nasce dalla pipeline (POST /api/v1/devsecops/releases) oppure lo pianifica il
// release manager dall'interfaccia, con la stessa forma: versione, servizio o applicazione (o
// solo lo spazio), ambiente, change. Quando la pipeline dichiara la stessa versione nello stesso
// ambiente, per lo stesso servizio o la stessa applicazione (o con lo stesso change), il rilascio
// si aggancia a quello pianificato: gli elementi collegati a mano restano, e se la pipeline non
// dichiara il change vale quello del piano. Anche il gate, se la pipeline non dice il change,
// usa quello del rilascio pianificato.

// CanManageReleases: il release manager (release.manage) o chi configura il DevSecOps.
func CanManageReleases(a engine.Actor) bool {
	return a.Has(rbac.ReleaseManage) || CanConfigure(a)
}

// Grantors sono i nomi (al massimo tre) di chi può concedere un ruolo: gli amministratori
// dell'organizzazione attivi. Servono a dire «chiedi a…» dove manca il permesso.
func Grantors(ctx context.Context, tx pgx.Tx) ([]string, error) {
	out, err := plansql.New(tx).Grantors(ctx)
	if out == nil {
		out = []string{}
	}
	return out, err
}

// PlanView è un rilascio pianificato.
type PlanView struct {
	SpaceIDForScope string     `json:"-"`
	FrozenAt        *time.Time `json:"frozen_at,omitempty"`
	DisplayName     string     `json:"display_name,omitempty"`
	ID              string     `json:"id"`
	Version         string     `json:"version"`
	ApplicationID   *string    `json:"application_id"`
	ApplicationKey  *string    `json:"application_key"`
	Application     *string    `json:"application"`
	SpaceKey        *string    `json:"space_key"`
	Space           *string    `json:"space"`
	Service         *string    `json:"service"`
	Environment     string     `json:"environment"`
	Production      bool       `json:"production"`
	Change          *ChangeRef `json:"change"`
	PlannedFor      *string    `json:"planned_for"` // AAAA-MM-GG
	Note            string     `json:"note"`
	Status          string     `json:"status"` // planned | released | cancelled
	ReleaseID       *string    `json:"release_id"`
	AttachedAt      *time.Time `json:"attached_at"`
	CreatedBy       *string    `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	CancelledBy     *string    `json:"cancelled_by"`
	CancelledAt     *time.Time `json:"cancelled_at"`
	CancelReason    *string    `json:"cancel_reason"`
	// ScheduledWindow: quando esce, dal change o dal piano; nil se non si sa. WindowStart e WindowEnd: quella scritta sul piano.
	ScheduledWindow *ScheduledWindow `json:"scheduled_window"`
	WindowStart     *time.Time       `json:"window_start"`
	WindowEnd       *time.Time       `json:"window_end"`
	// Asset: il piano fa parte del rilascio di un asset.
	Asset               *PlanAsset `json:"asset"`
	ChangeID, ServiceID *string    `json:"-"`
}

// PlanAsset è il rilascio di un asset di cui un piano fa parte (assetplans.go).
type PlanAsset struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

// selectPlan e loadPlans restano testuali: il filtro e l'ordinamento li compone chi chiama, con le condizioni
// più diverse (per rilascio, per change, per asset), e non si riducono a parametri.
const selectPlan = `select p.id::text, p.version, p.application_id::text, ap.ref, ap.title, sp.key, sp.name, sv.name,
		coalesce(p.environment, ''), coalesce(en.is_production, false), to_char(p.planned_for, 'YYYY-MM-DD'), p.note, p.status,
		p.release_id::text, p.attached_at, cm.display_name, p.created_at, xm.display_name, p.cancelled_at, p.cancel_reason, p.change_id::text,
		ar.id::text, coalesce(ae.ref, ''), coalesce(ae.title, ''), p.service_id::text, p.window_start, p.window_end, p.scope_frozen_at,p.display_name,coalesce(p.space_id::text,'')
	from release_plans p
	left join asset_releases ar on ar.tenant_id = p.tenant_id and ar.id = p.asset_release_id
	left join elements ae on ae.tenant_id = ar.tenant_id and ae.id = ar.asset_id and ae.deleted_at is null and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
	left join elements ap on ap.tenant_id = p.tenant_id and ap.id = p.application_id and ap.deleted_at is null
	left join spaces aps on aps.tenant_id = ap.tenant_id and aps.id = ap.space_id
	left join spaces sp on sp.tenant_id = p.tenant_id and sp.id = p.space_id
	left join application_release_services sv on sv.tenant_id = p.tenant_id and sv.id = p.service_id
	left join environments en on en.tenant_id = p.tenant_id and lower(en.name) = p.environment
	left join members cm on cm.tenant_id = p.tenant_id and cm.id = p.created_by
	left join members xm on xm.tenant_id = p.tenant_id and xm.id = p.cancelled_by
	where `

func (s *Service) LoadPlans(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]PlanView, error) {
	rows, err := tx.Query(ctx, selectPlan+where, args...)
	if err != nil {
		return nil, err
	}
	plans, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (PlanView, error) {
		var p PlanView
		var asset *string
		var a PlanAsset
		err := r.Scan(&p.ID, &p.Version, &p.ApplicationID, &p.ApplicationKey, &p.Application, &p.SpaceKey, &p.Space, &p.Service,
			&p.Environment, &p.Production, &p.PlannedFor, &p.Note, &p.Status, &p.ReleaseID, &p.AttachedAt, &p.CreatedBy, &p.CreatedAt,
			&p.CancelledBy, &p.CancelledAt, &p.CancelReason, &p.ChangeID, &asset, &a.Key, &a.Title, &p.ServiceID, &p.WindowStart, &p.WindowEnd, &p.FrozenAt, &p.DisplayName, &p.SpaceIDForScope)
		if asset != nil && a.Key != "" {
			a.ID = *asset
			p.Asset = &a
		}
		p.CreatedAt = p.CreatedAt.UTC()
		return p, err
	})
	if err != nil {
		return nil, err
	}
	if plans == nil {
		plans = []PlanView{}
	}
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, p := range plans {
		if p.ChangeID != nil {
			ids = append(ids, *p.ChangeID)
		}
	}
	refs := map[string]ChangeRef{}
	if len(ids) > 0 {
		cs, err := s.Changes(ctx, tx, "c.id = any($1::uuid[])", ids)
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			if c.Aliases == nil {
				c.Aliases = []string{}
			}
			if c.RequestKey == nil {
				c.RequestID = nil
			}
			refs[c.ID] = c
		}
	}
	for i := range plans {
		p := &plans[i]
		if p.ApplicationKey == nil {
			p.ApplicationID, p.Application = nil, nil
		}
		p.Production = p.Production || st.IsProduction(p.Environment)
		if c, ok := refs[sqlval.Deref(p.ChangeID)]; ok {
			p.Change = &c
		}
	}
	numbers, planIDs := []string{}, []string{}
	for _, p := range plans {
		if p.Change != nil {
			numbers = append(numbers, p.Change.Number)
		}
		planIDs = append(planIDs, p.ID)
	}
	byChange, byPlan, err := Windows(ctx, tx, numbers, planIDs)
	if err != nil {
		return nil, err
	}
	for i := range plans {
		p := &plans[i]
		if p.Change != nil {
			p.ScheduledWindow = byChange[p.Change.Number]
		}
		if p.ScheduledWindow == nil {
			p.ScheduledWindow = byPlan[p.ID]
		}
	}
	return plans, nil
}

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
	Manual *ManualDecl `json:"manual,omitempty"`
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
}

// ReleaseApp è un'applicazione del filtro dell'elenco dei rilasci.
type ReleaseApp struct {
	Key  string `json:"key"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// ReleaseList è la risposta di GET /api/v1/devsecops/releases.
type ReleaseList struct {
	Items        []ReleaseRow `json:"items"`
	Environments []string     `json:"environments"`
	Truncated    bool         `json:"truncated"`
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
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	switch f.Status {
	case "", "planned", "published", "released", "production", "cancelled":
	default:
		return nil, engine.InvalidValue("status", "stato sconosciuto: %s", f.Status)
	}
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit < 1 || limit > maxReleaseRows {
		limit = maxReleaseRows
	}
	rows, err := plansql.New(tx).ReleaseList(ctx, plansql.ReleaseListParams{Change: strings.TrimSpace(f.Change), Exact: f.Exact,
		Environment: NormEnv(f.Environment), Status: f.Status, Application: strings.TrimSpace(f.Application),
		Search: strings.TrimSpace(f.Query), RowOffset: int64(max(f.Offset, 0)), RowLimit: int64(limit + 1), ProductionEnvs: st.ProductionEnvs})
	if err != nil {
		return nil, err
	}
	items := make([]ReleaseRow, 0, len(rows))
	for _, r := range rows {
		items = append(items, releaseListRowOf(r))
	}
	out := &ReleaseList{Items: items, Environments: []string{}, CanPlan: CanManageReleases(actor), Grantors: []string{}}
	if len(out.Items) > limit {
		out.Items, out.Truncated = out.Items[:limit], true
	}
	numbers, planIDs := []string{}, []string{}
	for _, x := range out.Items {
		if x.ChangeNumber != nil && *x.ChangeNumber != "" {
			numbers = append(numbers, *x.ChangeNumber)
		}
		if x.PlanID != nil {
			planIDs = append(planIDs, *x.PlanID)
		}
	}
	byChange, byPlan, err := Windows(ctx, tx, numbers, planIDs)
	if err != nil {
		return nil, err
	}
	for i := range out.Items {
		x := &out.Items[i]
		if x.ChangeNumber != nil {
			x.ScheduledWindow = byChange[*x.ChangeNumber]
		}
		if x.ScheduledWindow == nil && x.PlanID != nil {
			x.ScheduledWindow = byPlan[*x.PlanID]
		}
	}
	q := plansql.New(tx)
	if out.Environments, err = q.ReleaseEnvironments(ctx); err != nil {
		return nil, err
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
		return nil, err
	}
	out.Applications = make([]ReleaseApp, 0, len(apps))
	for _, a := range apps {
		out.Applications = append(out.Applications, ReleaseApp(a))
	}
	spaces, err := q.ProjectSpaces(ctx)
	if err != nil {
		return nil, err
	}
	out.Spaces = make([]SpaceRef, 0, len(spaces))
	for _, sp := range spaces {
		out.Spaces = append(out.Spaces, SpaceRef(sp))
	}
	if !out.CanPlan {
		if out.Grantors, err = Grantors(ctx, tx); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// releaseListRowOf converte la riga dell'elenco; la finestra si aggiunge dopo, per l'insieme.
func releaseListRowOf(r plansql.ReleaseListRow) ReleaseRow {
	x := ReleaseRow{Kind: r.Kind, ID: r.ID, Version: r.Version, Service: r.Service, Application: r.Application, AppCode: r.AppCode,
		AppKey: r.AppKey, Space: r.Space, Environment: r.Environment, Production: r.Production, Status: r.Status, At: r.At,
		PlannedFor: r.PlannedFor, ChangeNumber: r.ChangeNumber, RequestKey: r.RequestKey, RequestTitle: r.RequestTitle,
		PlanID: r.PlanID, ManualItems: int(r.ManualItems), Current: r.IsCur, RunningIn: r.RunningIn}
	if r.ManualAt != nil {
		x.Manual = &ManualDecl{By: r.ManualBy, At: r.ManualAt.UTC(), Reason: sqlval.Deref(r.ManualReason)}
	}
	if x.At != nil {
		t := x.At.UTC()
		x.At = &t
	}
	return x
}

// SpaceRef è uno spazio di lavoro.
type SpaceRef struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ---------------------------------------------------------------------------
// Pianificare

// PlanInput è un rilascio da pianificare. Serve la versione (o un nome) e l'applicazione o lo
// spazio; il servizio, l'ambiente (predefinito: il primo di produzione), il change o la richiesta
// e la data prevista sono facoltativi. Con la sola richiesta, il numero del change è la sua chiave.
type PlanInput struct {
	Version     string `json:"version"`
	Application string `json:"application"`
	Space       string `json:"space"`
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Change      string `json:"change"`
	Request     string `json:"request"`
	PlannedFor  string `json:"planned_for"`
	// WindowStart e WindowEnd: la finestra del rilascio (RFC 3339), insieme o nessuna.
	WindowStart string `json:"window_start"`
	WindowEnd   string `json:"window_end"`
	Note        string `json:"note"`
}

// PlanRelease pianifica un rilascio. Se la pipeline ha già dichiarato la stessa versione, il
// piano si aggancia subito.
func (s *Service) PlanRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, in PlanInput) (*ReleaseDetail, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	version := Clip(strings.TrimSpace(in.Version), 200)
	if version == "" {
		return nil, engine.Required("version", "indica la versione o il nome del rilascio")
	}
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	appID, err := AppByRef(ctx, tx, in.Application)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Application) != "" && appID == "" {
		return nil, engine.NotFound("application", "application", "applicazione inesistente: %s", in.Application)
	}
	var spaceID string
	q := plansql.New(tx)
	if ref := strings.TrimSpace(in.Space); ref != "" {
		var err error
		spaceID, err = q.SpaceByRef(ctx, ref)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.NotFound("space", "space", "spazio inesistente: %s", ref)
		}
		if err != nil {
			return nil, err
		}
	}
	var svcID string
	if name := strings.TrimSpace(in.Service); name != "" {
		svc, err := q.ServiceByName(ctx, name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidParams("validation.devsecops.service_unknown", "service", map[string]any{"service": name}, "servizio sconosciuto: %s", name)
		}
		if err != nil {
			return nil, err
		}
		svcID = svc.ID
		svcApp := svc.ApplicationElementID
		switch {
		case svcApp != nil && appID != "" && *svcApp != appID:
			return nil, engine.InvalidParams("validation.devsecops.service_other_app", "service", map[string]any{"service": name}, "il servizio %s è associato a un'altra applicazione", name)
		case svcApp != nil && appID == "":
			appID = *svcApp
		}
	}
	if appID == "" && spaceID == "" {
		return nil, engine.Required("application", "indica l'applicazione o lo spazio del rilascio")
	}
	env, err := PlanEnv(ctx, tx, in.Environment, st)
	if err != nil {
		return nil, err
	}
	plannedFor, err := PlanDate(in.PlannedFor)
	if err != nil {
		return nil, err
	}
	note, err := PlanNote(in.Note)
	if err != nil {
		return nil, err
	}
	winStart, winEnd, err := PlanWindow(in.WindowStart, in.WindowEnd)
	if err != nil {
		return nil, err
	}
	changeID, number, err := s.PlanChangeOf(ctx, tx, actor, in.Change, in.Request, appID, st)
	if err != nil {
		return nil, err
	}
	id, err := s.OpenPlan(ctx, tx, actor, NewPlan{Version: version, App: appID, Space: spaceID, Service: svcID, Env: env, Change: changeID, Number: number, PlannedFor: plannedFor, Note: note, WinStart: winStart, WinEnd: winEnd})
	if err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, id)
}

// PlanEnv è l'ambiente del piano. Se non è indicato vale la produzione vera, quella dove gira più roba; senza
// ambienti conosciuti, il primo nome di produzione della configurazione.
func PlanEnv(ctx context.Context, tx pgx.Tx, env string, st Settings) (string, error) {
	if env = NormEnv(env); env != "" {
		return env, nil
	}
	env, err := plansql.New(tx).DefaultPlanEnvironment(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st.ProductionEnvs[0], nil
	}
	return env, err
}

// PlanDate legge la data prevista (AAAA-MM-GG); vuota è nil.
func PlanDate(s string) (any, error) {
	d := strings.TrimSpace(s)
	if d == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return nil, engine.DateInvalid("planned_for", "data prevista non valida (AAAA-MM-GG): %s", d)
	}
	return t.Format(time.DateOnly), nil
}

func PlanNote(s string) (string, error) {
	note := strings.TrimSpace(s)
	if len([]rune(note)) > 2000 {
		return "", engine.TooLong("note", 2000, "la nota è troppo lunga (al massimo 2000 caratteri)")
	}
	return note, nil
}

// PlanChangeOf trova o crea il change del piano e gli collega la richiesta. Con la sola richiesta il
// numero è la sua chiave; senza né l'uno né l'altra è vuoto.
func (s *Service) PlanChangeOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, change, request, appID string, st Settings) (id, number string, err error) {
	var reqID, reqKey string
	if ref := strings.TrimSpace(request); ref != "" {
		if reqID, err = RequestByRef(ctx, tx, ref); err != nil {
			return "", "", err
		}
		if reqID == "" {
			return "", "", engine.NotFound("request", "request", "richiesta inesistente: %s", ref)
		}
		key, err := plansql.New(tx).RequestElementRef(ctx, reqID)
		if err != nil {
			return "", "", err
		}
		reqKey = sqlval.Deref(key)
	}
	change = strings.TrimSpace(change)
	if engine.IsUUID(change) {
		// Un change scelto fra gli elementi di Regia (CHG-n): vale il suo numero, o la sua chiave se non ne ha ancora uno.
		cur, err := plansql.New(tx).ChangeElementNumber(ctx, change)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", engine.NotFound("change", "change", "change inesistente: %s", change)
		}
		if err != nil {
			return "", "", err
		}
		change = cur
	}
	number = NormChange(change)
	if number == "" {
		number = reqKey
	}
	if number == "" {
		return "", "", nil
	}
	id, linked, err := s.EnsureChange(ctx, tx, actor, number, "", nil, st)
	if err != nil {
		return "", "", err
	}
	// Il change nato dal piano non resta senza nessuno: chi pianifica lo porta avanti, il responsabile
	// dell'applicazione si copia dall'applicazione.
	if err := s.Eng.Emit(context.WithValue(ctx, plannedKey{}, PlannedBy{Actor: actor, AppID: appID}), tx, EventChangePlanned, id); err != nil {
		return "", "", err
	}
	switch {
	case reqID != "" && linked == "":
		if err := plansql.New(tx).LinkChangeRequestManual(ctx, plansql.LinkChangeRequestManualParams{ID: id, RequestElementID: &reqID}); err != nil {
			return "", "", err
		}
		if err := PlanOpsAudit(ctx, tx, actor, "devsecops.change.link", "change", id, changeLinkPayload{Request: reqID, By: "manual"}); err != nil {
			return "", "", err
		}
	case reqID != "" && linked != reqID:
		return "", "", engine.InvalidParams("validation.devsecops.change_other_request", "request", map[string]any{"change": number},
			"il change %s è già collegato a un'altra richiesta", number)
	}
	return id, number, nil
}

// NewPlan è un piano da aprire, con i riferimenti già risolti.
type NewPlan struct {
	Version, App, Space, Service, Env, Note string
	Change, Number                          string // id e numero del change
	Asset                                   string // il rilascio dell'asset di cui fa parte
	PlannedFor                              any
	WinStart, WinEnd                        any // la finestra (time.Time) o nil
}

// plannedForText è la data prevista (AAAA-MM-GG) o nil, come la restituisce planDate.
func (p NewPlan) plannedForText() *string {
	d, ok := p.PlannedFor.(string)
	if !ok {
		return nil
	}
	return &d
}

// windowTime è un estremo della finestra (time.Time) o nil, come lo restituisce planWindow.
func (NewPlan) windowTime(v any) *time.Time {
	t, ok := v.(time.Time)
	if !ok {
		return nil
	}
	return &t
}

// OpenPlan apre il piano e lo aggancia subito se la pipeline ha già dichiarato quella versione.
func (s *Service) OpenPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, p NewPlan) (string, error) {
	q := plansql.New(tx)
	dup, err := q.PlanDuplicate(ctx, plansql.PlanDuplicateParams{Version: p.Version, Environment: p.Env, Application: p.App, Space: p.Space, Service: p.Service})
	if err != nil {
		return "", err
	}
	if dup {
		return "", engine.InvalidParams("validation.devsecops.plan_duplicate", "version", map[string]any{"version": p.Version, "environment": p.Env},
			"c'è già un rilascio pianificato %s in %s", p.Version, p.Env)
	}
	id := db.NewID()
	plannedFor, winStart, winEnd := p.plannedForText(), p.windowTime(p.WinStart), p.windowTime(p.WinEnd)
	if err := q.InsertReleasePlan(ctx, plansql.InsertReleasePlanParams{ID: id, Version: p.Version,
		ApplicationID: sqlval.OptionalString(strings.TrimSpace(p.App)), SpaceID: sqlval.OptionalString(strings.TrimSpace(p.Space)),
		ServiceID: sqlval.OptionalString(strings.TrimSpace(p.Service)), Environment: &p.Env, ChangeID: sqlval.OptionalString(strings.TrimSpace(p.Change)),
		PlannedFor: plannedFor, Note: p.Note, CreatedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)),
		AssetReleaseID: sqlval.OptionalString(strings.TrimSpace(p.Asset)), WindowStart: winStart, WindowEnd: winEnd}); err != nil {
		return "", err
	}
	if err := PlanOpsAudit(ctx, tx, actor, "devsecops.release_plan.create", "release_plan", id, ReleasePlanCreatedPayload{Version: p.Version,
		Application: p.App, Space: p.Space, Service: p.Service, Environment: p.Env, Change: p.Number, AssetRelease: p.Asset, PlannedFor: plannedFor}); err != nil {
		return "", err
	}
	return id, s.AttachDeclared(ctx, tx, actor, id)
}

// AttachDeclared aggancia il piano alla versione già dichiarata dalla pipeline, se c'è. Nel rilascio di un asset il
// change è di tutte le applicazioni: non basta a dire che la versione è di questa.
func (s *Service) AttachDeclared(ctx context.Context, tx pgx.Tx, actor engine.Actor, planID string) error {
	relID, err := plansql.New(tx).DeclaredRelease(ctx, planID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.AttachPlan(ctx, tx, actor, planID, relID)
}

// MatchPlan aggancia al rilascio appena ricevuto dalla pipeline il rilascio pianificato con la
// stessa versione e lo stesso ambiente (o senza ambiente, da una parte o dall'altra), per lo stesso servizio, la stessa
// applicazione o lo stesso change. Se il rilascio ha già un piano, ne riallinea solo il change.
func (s *Service) MatchPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, releaseID string) error {
	q := plansql.New(tx)
	planID, err := q.PlanOfRelease(ctx, &releaseID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		planID, err = q.PlanMatchingRelease(ctx, releaseID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.AttachPlan(ctx, tx, actor, planID, releaseID)
	}
	return planChange(ctx, tx, planID, releaseID)
}

// AttachPlan aggancia il piano al rilascio della pipeline.
func (s *Service) AttachPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, planID, releaseID string) error {
	if err := plansql.New(tx).AttachPlan(ctx, plansql.AttachPlanParams{ID: planID, ReleaseID: &releaseID}); err != nil {
		return err
	}
	if err := planChange(ctx, tx, planID, releaseID); err != nil {
		return err
	}
	return PlanOpsAudit(ctx, tx, actor, "devsecops.release_plan.attach", "release_plan", planID, releasePlanAttachedPayload{Release: releaseID})
}

// planChange: se la pipeline non ha dichiarato il change, il rilascio prende quello del piano.
func planChange(ctx context.Context, tx pgx.Tx, planID, releaseID string) error {
	return plansql.New(tx).PlanChangeToRelease(ctx, plansql.PlanChangeToReleaseParams{PlanID: planID, ReleaseID: releaseID})
}

// PlannedChange è il change del rilascio pianificato per l'applicazione (o uno dei servizi), la
// versione e l'ambiente: il gate lo usa quando la pipeline non dichiara né change né richiesta.
func PlannedChange(ctx context.Context, tx pgx.Tx, appID string, svcIDs []string, version, env string) (string, error) {
	if version == "" {
		return "", nil
	}
	number, err := plansql.New(tx).PlannedChangeNumber(ctx, plansql.PlannedChangeNumberParams{Version: version, Environment: env, Application: appID, ServiceIds: svcIDs})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return number, err
}

// CancelPlan annulla un rilascio pianificato non ancora agganciato, con il motivo.
func (s *Service) CancelPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) (*ReleaseDetail, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	q := plansql.New(tx)
	status, err := q.LockPlanStatus(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if status != "planned" {
		return nil, engine.InvalidCode("validation.devsecops.plan_not_open", "status", "il rilascio non è più pianificato: è già arrivato dalla pipeline o è stato annullato")
	}
	if err := CancelPlan(ctx, tx, actor, id, Clip(reason, 1000)); err != nil {
		return nil, err
	}
	// Tolto dal rilascio di un asset: resta scritto che è fuori di proposito.
	if err := q.ExcludePlanFromAssetRelease(ctx, id); err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, id)
}

func CancelPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) error {
	if err := plansql.New(tx).CancelPlan(ctx, plansql.CancelPlanParams{ID: id, CancelledBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), Reason: &reason}); err != nil {
		return err
	}
	return PlanOpsAudit(ctx, tx, actor, "devsecops.release_plan.cancel", "release_plan", id, releasePlanCancelledPayload{Reason: reason})
}

// ---------------------------------------------------------------------------
// Elementi collegati a mano

// ManualLink dice chi ha collegato a mano l'elemento al rilascio, quando e perché.
type ManualLink struct {
	Planned  bool      `json:"planned"`
	Baseline bool      `json:"baseline"`
	ID       string    `json:"id"`
	By       *string   `json:"by"`
	At       time.Time `json:"at"`
	Reason   string    `json:"reason"`
}

// ManualItems: gli elementi collegati a mano (non tolti) al rilascio della pipeline (e al suo
// piano) o al rilascio pianificato.
func ManualItems(ctx context.Context, tx pgx.Tx, releaseID, planID string) ([]ReleaseItem, error) {
	rows, err := plansql.New(tx).ManualItems(ctx, plansql.ManualItemsParams{ReleaseID: releaseID, PlanID: planID})
	if err != nil {
		return nil, err
	}
	out := make([]ReleaseItem, 0, len(rows))
	for _, r := range rows {
		m := ManualLink{ID: r.LinkID, By: r.AddedBy, At: r.AddedAt.UTC(), Reason: r.Reason, Planned: r.Planned, Baseline: r.Baseline}
		out = append(out, ReleaseItem{ID: r.ID, Key: r.Ref, Title: r.Title, Type: r.TypeKey, TypeName: r.TypeName, State: r.State,
			StateCategory: r.StateCategory, Manual: &m, Group: NoteGroup(r.TypeKey)})
	}
	return out, nil
}

// ItemInput collega a mano un elemento (chiave o id) con il motivo.
type ItemInput struct {
	Element string `json:"element"`
	Reason  string `json:"reason"`
}

// AddReleaseItem collega a mano un elemento al rilascio (della pipeline o pianificato).
func (s *Service) AddReleaseItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, target string, in ItemInput) (*ReleaseDetail, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(target) {
		return nil, engine.ErrNotFound
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	if len([]rune(reason)) > 1000 {
		return nil, engine.TooLong("reason", 1000, "il motivo è troppo lungo (al massimo 1000 caratteri)")
	}
	if strings.TrimSpace(in.Element) == "" {
		return nil, engine.Required("element", "scegli l'elemento da aggiungere")
	}
	el, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(in.Element))
	if errors.Is(err, engine.ErrNotFound) {
		return nil, engine.NotFound("element", "element", "elemento inesistente: %s", in.Element)
	}
	if err != nil {
		return nil, err
	}
	if el.Key == "" {
		return nil, engine.NotFound("element", "element", "elemento inesistente: %s", in.Element)
	}
	q := plansql.New(tx)
	if err := q.LockPlan(ctx, target); err != nil {
		return nil, err
	}
	releaseID, planID, err := ItemTarget(ctx, tx, target)
	if err != nil {
		return nil, err
	}
	if err := Lock(ctx, tx, "dso/items/"+releaseID+planID); err != nil {
		return nil, err
	}
	dup, err := q.ManualItemDuplicate(ctx, plansql.ManualItemDuplicateParams{ElementID: el.ID, ReleaseID: releaseID, PlanID: planID})
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.InvalidParams("validation.devsecops.item_already_linked", "element", map[string]any{"key": el.Key},
			"%s è già collegato a mano a questo rilascio", el.Key)
	}
	id := db.NewID()
	if err := q.InsertManualItem(ctx, plansql.InsertManualItemParams{ID: id, ReleaseID: sqlval.OptionalString(strings.TrimSpace(releaseID)),
		PlanID: sqlval.OptionalString(strings.TrimSpace(planID)), ElementID: el.ID, Reason: reason,
		AddedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID))}); err != nil {
		return nil, err
	}
	if err := PlanOpsAudit(ctx, tx, actor, "devsecops.release_item.add", "release_item", id, ReleaseItemAddedPayload{Release: releaseID, Plan: planID,
		Element: el.ID, Key: el.Key, Reason: reason}); err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, target)
}

// ItemTarget: il rilascio della pipeline o il piano a cui collegare. Un piano già agganciato
// passa al suo rilascio; un piano annullato non riceve elementi.
func ItemTarget(ctx context.Context, tx pgx.Tx, target string) (releaseID, planID string, err error) {
	q := plansql.New(tx)
	ok, err := q.ReleaseExists(ctx, target)
	if err != nil {
		return "", "", err
	}
	if ok {
		return target, "", nil
	}
	plan, err := q.PlanTarget(ctx, target)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = engine.ErrNotFound
		}
		return "", "", err
	}
	status, rel := plan.Status, plan.ReleaseID
	switch {
	case rel != nil:
		return *rel, "", nil
	case status == "cancelled":
		return "", "", engine.InvalidCode("validation.devsecops.plan_not_open", "status", "il rilascio pianificato è stato annullato")
	}
	return "", target, nil
}

// RemoveReleaseItem toglie un elemento collegato a mano, con il motivo. La riga resta, con chi
// l'ha tolto e perché.
func (s *Service) RemoveReleaseItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) (*ReleaseDetail, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	q := plansql.New(tx)
	if err := q.LockPlanOfItem(ctx, id); err != nil {
		return nil, err
	}
	removed, err := q.RemoveManualItem(ctx, plansql.RemoveManualItemParams{ID: id, RemovedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID)), Reason: sqlval.OptionalString(Clip(reason, 1000))})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rel, planID := removed.ReleaseID, removed.PlanID
	if err := PlanOpsAudit(ctx, tx, actor, "devsecops.release_item.remove", "release_item", id, ReleaseItemRemovedPayload{Release: sqlval.Deref(rel),
		Plan: sqlval.Deref(planID), Element: removed.ElementID, Reason: Clip(reason, 1000)}); err != nil {
		return nil, err
	}
	target := sqlval.Deref(rel)
	if target == "" {
		target = sqlval.Deref(planID)
	}
	return s.ReleaseDetailOf(ctx, tx, actor, target)
}

// ---------------------------------------------------------------------------
// Registro

// Dati scritti nel registro dai piani di rilascio e dall'autorizzazione del change: le chiavi sono lette
// dal registro e dai cataloghi dei testi, perciò i nomi JSON non cambiano.

type changeAuthorizedPayload struct {
	Via string `json:"via"`
	Ref string `json:"ref"`
}

type changeRevokedPayload struct {
	Reason string `json:"reason"`
}

type BlackoutPayload struct {
	From         string   `json:"from"`
	To           string   `json:"to"`
	Label        string   `json:"label"`
	Environments []string `json:"environments"`
}

type blackoutDeletedPayload struct {
	Label string `json:"label"`
}

type changeLinkPayload struct {
	Request string `json:"request"`
	By      string `json:"by"`
}

type ReleasePlanCreatedPayload struct {
	Version      string  `json:"version"`
	Application  string  `json:"application"`
	Space        string  `json:"space"`
	Service      string  `json:"service"`
	Environment  string  `json:"environment"`
	Change       string  `json:"change"`
	AssetRelease string  `json:"asset_release"`
	PlannedFor   *string `json:"planned_for"`
}

type releasePlanAttachedPayload struct {
	Release string `json:"release"`
}

type releasePlanCancelledPayload struct {
	Reason string `json:"reason"`
}

type ReleaseItemAddedPayload struct {
	Release string `json:"release"`
	Plan    string `json:"plan"`
	Element string `json:"element"`
	Key     string `json:"key"`
	Reason  string `json:"reason"`
}

type ReleaseItemRemovedPayload struct {
	Release string `json:"release"`
	Plan    string `json:"plan"`
	Element string `json:"element"`
	Reason  string `json:"reason"`
}

// PlanOpsAudit scrive nel registro un'azione con i dati tipizzati.
func PlanOpsAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

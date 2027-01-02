package plan

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/plansql"
	"regia/internal/modules/devsecops/vulns"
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
	return a.Has(rbac.ReleaseManage) || core.CanConfigure(a)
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
	SpaceIDForScope string           `json:"-"`
	FrozenAt        *time.Time       `json:"frozen_at,omitempty"`
	DisplayName     string           `json:"display_name,omitempty"`
	ID              string           `json:"id"`
	Version         string           `json:"version"`
	ApplicationID   *string          `json:"application_id"`
	ApplicationKey  *string          `json:"application_key"`
	Application     *string          `json:"application"`
	SpaceKey        *string          `json:"space_key"`
	Space           *string          `json:"space"`
	Service         *string          `json:"service"`
	Environment     string           `json:"environment"`
	Production      bool             `json:"production"`
	Change          *vulns.ChangeRef `json:"change"`
	PlannedFor      *string          `json:"planned_for"` // AAAA-MM-GG
	Note            string           `json:"note"`
	Status          string           `json:"status"` // planned | released | cancelled
	ReleaseID       *string          `json:"release_id"`
	AttachedAt      *time.Time       `json:"attached_at"`
	CreatedBy       *string          `json:"created_by"`
	CreatedAt       time.Time        `json:"created_at"`
	CancelledBy     *string          `json:"cancelled_by"`
	CancelledAt     *time.Time       `json:"cancelled_at"`
	CancelReason    *string          `json:"cancel_reason"`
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

// LoadPlans legge i piani di rilascio che soddisfano il filtro SQL (scritto da chi chiama,
// mai con dati dell'utente, che passano in args) e li restituisce con le date in UTC.
func (s *Service) LoadPlans(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]PlanView, error) {
	rows, err := tx.Query(ctx, selectPlan+where, args...)
	if err != nil {
		return nil, err
	}
	plans, err := scanPlans(rows)
	if err != nil {
		return nil, err
	}
	if plans == nil {
		plans = []PlanView{}
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := s.attachPlanChanges(ctx, tx, plans, st); err != nil {
		return nil, err
	}
	if err := attachPlanWindows(ctx, tx, plans); err != nil {
		return nil, err
	}
	return plans, nil
}

func scanPlans(rows pgx.Rows) ([]PlanView, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PlanView, error) {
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
}

// attachPlanChanges aggancia a ogni piano la modifica collegata e completa i campi che dipendono dalle impostazioni.
func (s *Service) attachPlanChanges(ctx context.Context, tx pgx.Tx, plans []PlanView, st core.Settings) error {
	ids := []string{}
	for _, p := range plans {
		if p.ChangeID != nil {
			ids = append(ids, *p.ChangeID)
		}
	}
	refs := map[string]vulns.ChangeRef{}
	if len(ids) > 0 {
		cs, err := s.Changes(ctx, tx, "c.id = any($1::uuid[])", ids)
		if err != nil {
			return err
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
	return nil
}

func attachPlanWindows(ctx context.Context, tx pgx.Tx, plans []PlanView) error {
	numbers, planIDs := []string{}, []string{}
	for _, p := range plans {
		if p.Change != nil {
			numbers = append(numbers, p.Change.Number)
		}
		planIDs = append(planIDs, p.ID)
	}
	byChange, byPlan, err := Windows(ctx, tx, numbers, planIDs)
	if err != nil {
		return err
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
	return nil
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

// PlanEnv è l'ambiente del piano. Se non è indicato vale la produzione vera, quella dove gira più roba; senza
// ambienti conosciuti, il primo nome di produzione della configurazione. Un ambiente indicato deve essere uno
// dell'organizzazione (per nome o alias) o uno dei nomi di produzione: il piano si aggancia al rilascio
// confrontando il nome, quindi un nome che nessuna pipeline manda resterebbe aperto per sempre.
func PlanEnv(ctx context.Context, tx pgx.Tx, env string, st core.Settings) (string, error) {
	if env = core.NormEnv(env); env != "" {
		name, err := plansql.New(tx).PlanEnvironmentByName(ctx, env)
		if errors.Is(err, pgx.ErrNoRows) {
			if st.IsProduction(env) {
				return env, nil
			}
			return "", engine.InvalidParam("validation.devsecops.environment_unknown", "environment", "environment", env,
				"l'organizzazione non ha un ambiente %s", env)
		}
		return name, err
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

// PlanNote ripulisce la nota di un piano; oltre 2000 caratteri è un errore, non un taglio.
func PlanNote(s string) (string, error) {
	note := strings.TrimSpace(s)
	if len([]rune(note)) > 2000 {
		return "", engine.TooLong("note", 2000, "la nota è troppo lunga (al massimo 2000 caratteri)")
	}
	return note, nil
}

// PlanChangeOf trova o crea il change del piano e gli collega la richiesta. Con la sola richiesta il
// numero è la sua chiave; senza né l'uno né l'altra è vuoto.
func (s *Service) PlanChangeOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, change, request, appID string, st core.Settings) (id, number string, err error) {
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

// CancelPlan annulla il piano e scrive l'annullamento nel registro con il motivo e chi lo
// ha fatto.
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

// Unit: il servizio o l'applicazione del piano.
func (p PlanView) Unit() string {
	if p.ServiceID != nil {
		return *p.ServiceID
	}
	return sqlval.Deref(p.ApplicationID)
}

// ---------------------------------------------------------------------------
// Change

// NormChange porta il numero di un change nella forma canonica: maiuscolo e al più 120
// caratteri, così lo stesso change non si duplica per una differenza di scrittura.
func NormChange(s string) string { return strings.ToUpper(core.Clip(s, 120)) }

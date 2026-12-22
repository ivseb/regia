package devsecops

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Il rilascio di un asset (docs/releases.md, migrazione 0304): le applicazioni che lo compongono escono insieme,
// con un solo change, un solo ambiente e una sola data. Chi pianifica indica la versione di quelle che escono; le
// altre restano scritte come lasciate fuori. Ogni cosa che esce è un rilascio pianificato come gli altri
// (plans.go): la pipeline lo aggancia da sola e fuori da Regia non cambia niente.

// maxAssetItems è il limite di voci di un rilascio.
const maxAssetItems = 200

// AssetReleaseItem è ciò che esce: l'applicazione, oppure un suo servizio quando ne ha più d'uno.
type AssetReleaseItem struct {
	Application string `json:"application"`
	Service     string `json:"service"`
	Version     string `json:"version"`
}

// AssetReleaseInput pianifica il rilascio di un asset. Serve il change o la richiesta: è ciò che tiene insieme le
// applicazioni. In modifica valgono la data, la nota e le voci.
type AssetReleaseInput struct {
	Asset       string             `json:"asset"`
	Environment string             `json:"environment"`
	Change      string             `json:"change"`
	Request     string             `json:"request"`
	PlannedFor  string             `json:"planned_for"`
	Note        string             `json:"note"`
	Items       []AssetReleaseItem `json:"items"`
	// Reason: in modifica, perché ciò che non c'è più è stato tolto.
	Reason string `json:"reason"`
}

// AssetReleaseRow è una riga della finestra: l'applicazione o un suo servizio.
type AssetReleaseRow struct {
	ApplicationID string  `json:"application_id"`
	Key           string  `json:"key"`
	Code          *string `json:"code"`
	Name          string  `json:"name"`
	ServiceID     string  `json:"service_id"` // vuoto: l'applicazione intera
	Service       string  `json:"service"`
	// Shared: l'asset la usa, ma è condivisa con altri.
	Shared bool `json:"shared"`
	// Running è la versione che gira nell'ambiente; Proposed quella più recente che ancora non ci gira.
	Running  string `json:"running"`
	Proposed string `json:"proposed"`
	// Version e Status: in modifica, il piano che c'è già (planned o released); vuoti, è fuori.
	Version string `json:"version"`
	Status  string `json:"status"`
}

// AssetReleaseForm è ciò che serve alla finestra «Pianifica», per un rilascio nuovo o da modificare.
type AssetReleaseForm struct {
	ID          string            `json:"id"`
	Asset       Ref               `json:"asset"`
	Environment string            `json:"environment"`
	Change      string            `json:"change"`
	ChangeID    string            `json:"change_id"`
	PlannedFor  *string           `json:"planned_for"`
	Note        string            `json:"note"`
	Rows        []AssetReleaseRow `json:"rows"`
	// Request e RequestTitle: la richiesta del change. ChangeLocked: almeno una voce è già uscita, il change non si cambia più.
	Request      string `json:"request"`
	RequestTitle string `json:"request_title"`
	ChangeLocked bool   `json:"change_locked"`
}

type assetRelease struct {
	id, asset, change, number, env, note string
	plannedFor                           *string
}

func assetByRef(ctx context.Context, tx pgx.Tx, ref string) (id string, r Ref, err error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", r, engine.Required("asset", "scegli l'asset da rilasciare")
	}
	row, err := releasesql.New(tx).AssetByRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.NotFound("asset", "asset", "asset inesistente: %s", ref)
	}
	return row.EID, Ref{Key: sqlval.Deref(row.Ref), Title: row.Title}, err
}

// assetRows sono le righe dell'asset: un'applicazione con più servizi ne ha una per servizio, perché ognuno ha la sua versione.
func assetRows(ctx context.Context, tx pgx.Tx, assetID string) ([]AssetReleaseRow, error) {
	rows, err := releasesql.New(tx).AssetRows(ctx, assetID)
	if err != nil {
		return nil, err
	}
	out := make([]AssetReleaseRow, len(rows))
	for i, r := range rows {
		out[i] = AssetReleaseRow{ApplicationID: r.ApplicationID, Key: sqlval.Deref(r.Ref), Code: r.Code, Name: r.Title, ServiceID: r.ServiceID, Service: r.Service, Shared: r.Shared}
	}
	return out, nil
}

// unit è ciò che identifica una riga: il servizio o l'applicazione.
func (r AssetReleaseRow) unit() string {
	if r.ServiceID != "" {
		return r.ServiceID
	}
	return r.ApplicationID
}

// proposedVersion è la versione più recente del servizio che non gira nell'ambiente, e quella che ci gira.
func proposedVersion(b *BoardService, env string) (running, next string, at time.Time) {
	var since time.Time
	for _, r := range b.Running {
		if strings.EqualFold(r.Env, env) {
			running, since = r.Version, r.Since
		}
	}
	for _, v := range slices.Concat(b.Candidates, b.Releases) {
		if v.At.After(at) && v.At.After(since) && !strings.EqualFold(v.Version, running) {
			next, at = v.Version, v.At
		}
	}
	return running, next, at
}

// AssetReleaseFormOf prepara la finestra: dato l'asset, oppure il rilascio da modificare.
func (s *Service) AssetReleaseFormOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, asset, env, id string) (*AssetReleaseForm, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	out := &AssetReleaseForm{Rows: []AssetReleaseRow{}}
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if id != "" {
		ar, err := loadAssetRelease(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		out.ID, out.Change, out.ChangeID, out.PlannedFor, out.Note = ar.id, ar.number, ar.change, ar.plannedFor, ar.note
		asset, env = ar.asset, ar.env
		request, err := releasesql.New(tx).ChangeRequestOf(ctx, ar.change)
		if err != nil {
			return nil, err
		}
		out.Request, out.RequestTitle = sqlval.Deref(request.Ref), sqlval.Deref(request.Title)
		if out.ChangeLocked, err = assetReleaseOut(ctx, tx, ar.id); err != nil {
			return nil, err
		}
	}
	assetID, ref, err := assetByRef(ctx, tx, asset)
	if err != nil {
		return nil, err
	}
	out.Asset = ref
	if out.Environment, err = PlanEnv(ctx, tx, env, st); err != nil {
		return nil, err
	}
	if out.Rows, err = assetRows(ctx, tx, assetID); err != nil {
		return nil, err
	}
	if out.Rows == nil {
		out.Rows = []AssetReleaseRow{}
	}
	board, _, err := s.LoadBoard(ctx, tx, actor.MemberID, MatrixFilter{ApplicationReleases: true})
	if err != nil {
		return nil, err
	}
	open := map[string]PlanView{}
	if id != "" {
		plans, err := s.LoadPlans(ctx, tx, "p.asset_release_id = $1 and p.status <> 'cancelled' order by p.created_at", id)
		if err != nil {
			return nil, err
		}
		for _, p := range plans {
			open[p.Unit()] = p
		}
	}
	for i := range out.Rows {
		r := &out.Rows[i]
		for _, b := range board {
			if b.ID == r.ServiceID || r.ServiceID == "" && sqlval.Deref(b.AppID) == r.ApplicationID {
				r.Running, r.Proposed, _ = proposedVersion(b, out.Environment)
			}
		}
		if p, ok := open[r.unit()]; ok {
			r.Version, r.Status = p.Version, p.Status
		}
	}
	return out, nil
}

// Unit: il servizio o l'applicazione del piano.
func (p PlanView) Unit() string {
	if p.ServiceID != nil {
		return *p.ServiceID
	}
	return sqlval.Deref(p.ApplicationID)
}

func loadAssetRelease(ctx context.Context, tx pgx.Tx, id string) (*assetRelease, error) {
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	row, err := releasesql.New(tx).LoadAssetRelease(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return &assetRelease{id: id, asset: row.ArAssetID, change: row.ArChangeID, number: row.Number, env: row.Environment, note: row.Note, plannedFor: row.PlannedFor}, err
}

// PlanAssetRelease pianifica il rilascio di un asset.
func (s *Service) PlanAssetRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, in AssetReleaseInput) (*AssetReleaseForm, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	assetID, ref, err := assetByRef(ctx, tx, in.Asset)
	if err != nil {
		return nil, err
	}
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	env, err := PlanEnv(ctx, tx, in.Environment, st)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Change) == "" && strings.TrimSpace(in.Request) == "" {
		return nil, engine.Required("change", "indica il numero di change o la richiesta: è ciò che tiene insieme le applicazioni")
	}
	changeID, number, err := s.PlanChangeOf(ctx, tx, actor, in.Change, in.Request, "", st)
	if err != nil {
		return nil, err
	}
	if err := Lock(ctx, tx, "dso/asset-release/"+assetID); err != nil {
		return nil, err
	}
	dup, err := releasesql.New(tx).AssetReleaseExists(ctx, releasesql.AssetReleaseExistsParams{AssetID: assetID, ChangeID: changeID, Environment: env})
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.InvalidParams("validation.devsecops.asset_release_duplicate", "change", map[string]any{"asset": ref.Title, "change": number},
			"%s ha già un rilascio con il change %s: modifica quello", ref.Title, number)
	}
	ar := assetRelease{id: db.NewID(), asset: assetID, change: changeID, number: number, env: env}
	if err := releasesql.New(tx).InsertAssetRelease(ctx, releasesql.InsertAssetReleaseParams{ID: ar.id, AssetID: assetID, ChangeID: changeID, Environment: env,
		CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	return s.saveAssetRelease(ctx, tx, actor, ar, in, "devsecops.asset_release.create")
}

// UpdateAssetRelease cambia la data, la nota e che cosa esce. Ciò che è già arrivato dalla pipeline non si tocca.
func (s *Service) UpdateAssetRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in AssetReleaseInput) (*AssetReleaseForm, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if err := Lock(ctx, tx, "dso/asset-release/"+id); err != nil {
		return nil, err
	}
	ar, err := loadAssetRelease(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Change) != "" || strings.TrimSpace(in.Request) != "" {
		if err := s.changeAssetRelease(ctx, tx, actor, ar, in); err != nil {
			return nil, err
		}
	}
	return s.saveAssetRelease(ctx, tx, actor, *ar, in, "devsecops.asset_release.update")
}

// releasePlannedDate porta la data prevista letta da planDate (testo AAAA-MM-GG o nil) al parametro di una query.
func releasePlannedDate(v any) *string {
	d, _ := v.(string)
	return sqlval.OptionalString(d)
}

// assetReleaseOut dice se almeno una voce del rilascio dell'asset è già uscita (agganciata a un rilascio).
func assetReleaseOut(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	return releasesql.New(tx).AssetReleaseOut(ctx, id)
}

// changeAssetRelease cambia il change (e la richiesta) del rilascio di un asset, finché nessuna voce è uscita.
// Senza un change nuovo, la richiesta si collega a quello che c'è. Il change passa
// anche ai piani ancora aperti; ar prende i valori nuovi.
func (s *Service) changeAssetRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, ar *assetRelease, in AssetReleaseInput) error {
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return err
	}
	change := strings.TrimSpace(in.Change)
	if change == "" {
		change = ar.number
	}
	changeID, number, err := s.PlanChangeOf(ctx, tx, actor, change, in.Request, "", st)
	if err != nil {
		return err
	}
	if changeID == ar.change {
		return nil
	}
	if out, err := assetReleaseOut(ctx, tx, ar.id); err != nil {
		return err
	} else if out {
		return engine.InvalidCode("validation.devsecops.asset_release_out", "change",
			"una parte del rilascio è già uscita: il change non si cambia più")
	}
	dup, err := releasesql.New(tx).AssetReleaseOtherExists(ctx, releasesql.AssetReleaseOtherExistsParams{AssetID: ar.asset, ChangeID: changeID, Environment: ar.env, ID: ar.id})
	if err != nil {
		return err
	}
	if dup {
		// Un titolo che non si legge non impedisce di segnalare il doppione.
		title, _ := releasesql.New(tx).ElementTitle(ctx, ar.asset)
		return engine.InvalidParams("validation.devsecops.asset_release_duplicate", "change", map[string]any{"asset": title, "change": number},
			"%s ha già un rilascio con il change %s: modifica quello", title, number)
	}
	if err := releasesql.New(tx).SetAssetReleaseChange(ctx, releasesql.SetAssetReleaseChangeParams{ID: ar.id, ChangeID: changeID}); err != nil {
		return err
	}
	if err := releasesql.New(tx).SetAssetPlansChange(ctx, releasesql.SetAssetPlansChangeParams{AssetReleaseID: ar.id, ChangeID: changeID}); err != nil {
		return err
	}
	if err := releaseAuditPayload(ctx, tx, actor, "devsecops.asset_release.change", "asset_release", ar.id, assetReleaseChangeAudit{Asset: ar.asset, From: ar.number, To: number}); err != nil {
		return err
	}
	ar.change, ar.number = changeID, number
	return nil
}

func (s *Service) saveAssetRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, ar assetRelease, in AssetReleaseInput, action string) (*AssetReleaseForm, error) {
	plannedFor, err := PlanDate(in.PlannedFor)
	if err != nil {
		return nil, err
	}
	note, err := PlanNote(in.Note)
	if err != nil {
		return nil, err
	}
	rows, err := assetRows(ctx, tx, ar.asset)
	if err != nil {
		return nil, err
	}
	if len(in.Items) > maxAssetItems {
		return nil, engine.InvalidValue("items", "troppe voci (al massimo %d)", maxAssetItems)
	}
	// Le voci chieste, per riga dell'asset.
	wanted := map[string]string{}
	for _, it := range in.Items {
		i := slices.IndexFunc(rows, func(r AssetReleaseRow) bool {
			app := r.ApplicationID == it.Application || strings.EqualFold(r.Key, it.Application) || it.Application != "" && strings.EqualFold(sqlval.Deref(r.Code), it.Application)
			return app && (r.ServiceID == it.Service || strings.EqualFold(r.Service, it.Service))
		})
		if i < 0 {
			return nil, engine.InvalidParams("validation.devsecops.not_in_asset", "items", map[string]any{"name": strings.TrimSpace(it.Application + " " + it.Service)},
				"non fa parte dell'asset: %s", strings.TrimSpace(it.Application+" "+it.Service))
		}
		name := rows[i].Name
		if rows[i].Service != "" {
			name = rows[i].Service
		}
		v := Clip(strings.TrimSpace(it.Version), 200)
		if v == "" {
			return nil, engine.InvalidParams("validation.devsecops.asset_version_required", "items", map[string]any{"name": name}, "indica la versione di %s, oppure toglila dal rilascio", name)
		}
		wanted[rows[i].unit()] = v
	}
	plans, err := s.LoadPlans(ctx, tx, "p.asset_release_id = $1 and p.status <> 'cancelled' order by p.created_at", ar.id)
	if err != nil {
		return nil, err
	}
	if len(wanted) == 0 && !slices.ContainsFunc(plans, func(p PlanView) bool { return p.Status == "released" }) {
		return nil, engine.InvalidCode("validation.devsecops.asset_release_empty", "items", "scegli almeno un'applicazione che esce")
	}
	have := map[string]bool{}
	reason := Clip(strings.TrimSpace(in.Reason), 1000)
	if reason == "" {
		reason = "Tolta dal rilascio"
	}
	for _, p := range plans {
		u := p.Unit()
		v, in := wanted[u]
		switch {
		case p.Status == "released":
			have[u] = true
		case !in:
			// Una riga che chi modifica non vede non è stata tolta da chi modifica.
			if slices.ContainsFunc(rows, func(r AssetReleaseRow) bool { return r.unit() == u }) {
				if err := CancelPlan(ctx, tx, actor, p.ID, reason); err != nil {
					return nil, err
				}
			}
		default:
			have[u] = true
			if err := releasesql.New(tx).SetAssetPlanVersion(ctx, releasesql.SetAssetPlanVersionParams{ID: p.ID, Version: v, PlannedFor: releasePlannedDate(plannedFor)}); err != nil {
				return nil, err
			}
			if !strings.EqualFold(v, p.Version) {
				if err := s.AttachDeclared(ctx, tx, actor, p.ID); err != nil {
					return nil, err
				}
			}
		}
	}
	excluded := []string{}
	for _, r := range rows {
		u := r.unit()
		v, in := wanted[u]
		switch {
		case have[u]:
		case in:
			if err := s.openAssetPlan(ctx, tx, actor, ar, r, v, plannedFor); err != nil {
				return nil, err
			}
		case !r.Shared: // un'applicazione condivisa con altri asset è fuori finché non la si mette
			excluded = append(excluded, u)
		}
	}
	if err := releasesql.New(tx).SaveAssetRelease(ctx, releasesql.SaveAssetReleaseParams{ID: ar.id, PlannedFor: releasePlannedDate(plannedFor), Note: note, Excluded: excluded}); err != nil {
		return nil, err
	}
	if err := releaseAuditPayload(ctx, tx, actor, action, "asset_release", ar.id, AssetReleaseSaveAudit{Asset: ar.asset, Change: ar.number, Environment: ar.env,
		PlannedFor: releasePlannedDate(plannedFor), Items: len(wanted), Excluded: len(excluded)}); err != nil {
		return nil, err
	}
	return s.AssetReleaseFormOf(ctx, tx, actor, "", "", ar.id)
}

// openAssetPlan apre il piano di una riga. Se qualcuno l'aveva già pianificata da sola, con lo stesso change o senza, entra nel rilascio.
func (s *Service) openAssetPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, ar assetRelease, r AssetReleaseRow, version string, plannedFor any) error {
	adopted, err := releasesql.New(tx).AdoptAssetPlan(ctx, releasesql.AdoptAssetPlanParams{AssetReleaseID: ar.id, ChangeID: ar.change, PlannedFor: releasePlannedDate(plannedFor),
		Version: version, Environment: ar.env, ApplicationID: r.ApplicationID, ServiceID: r.ServiceID})
	if err != nil || adopted > 0 {
		return err
	}
	_, err = s.OpenPlan(ctx, tx, actor, NewPlan{Version: version, App: r.ApplicationID, Service: r.ServiceID, Env: ar.env, Change: ar.change, Number: ar.number, Asset: ar.id, PlannedFor: plannedFor})
	return err
}

// CancelAssetRelease annulla il rilascio: ciò che non è ancora arrivato dalla pipeline non è più previsto.
func (s *Service) CancelAssetRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) error {
	if !CanManageReleases(actor) {
		return engine.ErrForbidden
	}
	reason = Clip(strings.TrimSpace(reason), 1000)
	if reason == "" {
		return engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	if err := Lock(ctx, tx, "dso/asset-release/"+id); err != nil {
		return err
	}
	ar, err := loadAssetRelease(ctx, tx, id)
	if err != nil {
		return err
	}
	plans, err := s.LoadPlans(ctx, tx, "p.asset_release_id = $1 and p.status = 'planned'", id)
	if err != nil {
		return err
	}
	for _, p := range plans {
		if err := CancelPlan(ctx, tx, actor, p.ID, reason); err != nil {
			return err
		}
	}
	if err := releasesql.New(tx).CancelAssetRelease(ctx, releasesql.CancelAssetReleaseParams{ID: id, CancelledBy: sqlval.OptionalString(actor.MemberID), CancelReason: &reason}); err != nil {
		return err
	}
	return releaseAuditPayload(ctx, tx, actor, "devsecops.asset_release.cancel", "asset_release", id, assetReleaseCancelAudit{Asset: ar.asset, Change: ar.number, Reason: reason, Plans: len(plans)})
}

// ---------------------------------------------------------------------------
// Nel pannello «Rilasci e certificazioni»

// RelAsset è l'asset di un rilascio.
type RelAsset struct {
	ID         string     `json:"id"` // il rilascio dell'asset, per modificarlo
	Key        string     `json:"key"`
	Title      string     `json:"title"`
	Env        string     `json:"environment"`
	PlannedFor *time.Time `json:"planned_for"`
	Excluded   []RelOut   `json:"excluded"`
	createdAt  time.Time
	change     string
}

// RelOut è ciò che è stato lasciato fuori di proposito.
type RelOut struct {
	Name   string  `json:"name"`
	AppRef *string `json:"application_ref"`
}

// RelExpected è ciò che è previsto nel rilascio e che la pipeline non ha ancora mandato.
type RelExpected struct {
	PlanID  string  `json:"plan_id"`
	Name    string  `json:"name"`
	AppRef  *string `json:"application_ref"`
	App     *string `json:"application"`
	From    string  `json:"from"`
	Version string  `json:"version"`
	// Arrived: la versione c'è. Installed: nell'ambiente gira già, anche se nessuno ne ha dichiarato il rilascio.
	Arrived   bool `json:"arrived"`
	Installed bool `json:"installed"`
}

// relPlans è ciò che le persone hanno pianificato, per change.
type relPlans struct {
	open    []PlanView // aperti; e quelli già arrivati di terze parti, che non sono tra i componenti
	assets  []*RelAsset
	running map[string]string // piano: la versione che gira nel suo ambiente
}

func (s *Service) loadRelPlans(ctx context.Context, tx pgx.Tx) (*relPlans, error) {
	out := &relPlans{}
	var err error
	if out.open, err = s.LoadPlans(ctx, tx, `(p.status = 'planned' or p.status = 'released' and p.asset_release_id is not null
		and exists (select 1 from ext_application x where x.tenant_id = p.tenant_id and x.element_id = p.application_id and x.origin = 'third_party'))
		order by p.status, p.planned_for nulls last, p.created_at limit 1000`); err != nil {
		return nil, err
	}
	ids := make([]string, len(out.open))
	for i, p := range out.open {
		ids[i] = p.ID
	}
	// Testuale: la vista delle versioni in esercizio (envRunningSQL) è un frammento SQL composto a runtime e condiviso con altri file.
	run, err := tx.Query(ctx, `select p.id::text, run.version from release_plans p
		join application_release_services sv on sv.tenant_id = p.tenant_id and (sv.id = p.service_id or p.service_id is null and sv.application_element_id = p.application_id)
		join (`+EnvRunningSQL("")+`) run on run.service_id = sv.id and lower(run.name) = p.environment
		where p.id = any($1::uuid[]) order by lower(run.version) = lower(p.version)`, ids)
	if err != nil {
		return nil, err
	}
	out.running = map[string]string{}
	var plan, version string
	if _, err := pgx.ForEachRow(run, []any{&plan, &version}, func() error { out.running[plan] = version; return nil }); err != nil {
		return nil, err
	}
	assets, err := releasesql.New(tx).RelAssets(ctx)
	if err != nil {
		return nil, err
	}
	out.assets = make([]*RelAsset, len(assets))
	for i, r := range assets {
		a := &RelAsset{ID: r.ArID, Key: sqlval.Deref(r.Ref), Title: r.Title, Env: r.Environment, createdAt: r.CreatedAt, change: r.ArChangeID}
		if r.PlannedFor.Valid {
			a.PlannedFor = &r.PlannedFor.Time
		}
		if err := json.Unmarshal(r.Excluded, &a.Excluded); err != nil {
			return nil, err
		}
		out.assets[i] = a
	}
	return out, nil
}

// changeOf è il change previsto per la versione di un servizio che non ne ha dichiarato uno.
func (p *relPlans) changeOf(b *BoardService, version string) string {
	for _, x := range p.open {
		if x.Status == "planned" && x.ChangeID != nil && strings.EqualFold(x.Version, version) && planCovers(x, b) {
			return *x.ChangeID
		}
	}
	return ""
}

// planCovers: il piano riguarda questo servizio.
func planCovers(p PlanView, b *BoardService) bool {
	if p.ServiceID != nil {
		return *p.ServiceID == b.ID
	}
	return p.ApplicationID != nil && b.AppID != nil && *p.ApplicationID == *b.AppID
}

// expected sono i piani aperti del change per cui non è arrivato niente. Se è arrivata un'altra versione, il
// componente ricorda quale era prevista.
func (p *relPlans) expected(change string, ps []relPart) (out []RelExpected, planned map[string]string) {
	planned = map[string]string{}
	for _, x := range p.open {
		if sqlval.Deref(x.ChangeID) != change {
			continue
		}
		arrived := false
		for _, part := range ps {
			if planCovers(x, part.b) {
				arrived = true
				if !strings.EqualFold(part.v.Version, x.Version) {
					planned[part.b.ID] = x.Version
				}
			}
		}
		if arrived {
			continue
		}
		e := RelExpected{PlanID: x.ID, AppRef: x.ApplicationKey, App: x.Application, Version: x.Version, Arrived: x.Status == "released"}
		for _, n := range []*string{x.Space, x.Application, x.Service} {
			if n != nil {
				e.Name = *n
			}
		}
		if e.From = p.running[x.ID]; strings.EqualFold(e.From, x.Version) {
			e.From, e.Arrived, e.Installed = "", true, true
		}
		out = append(out, e)
	}
	return out, planned
}

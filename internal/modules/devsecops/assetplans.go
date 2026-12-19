package devsecops

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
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
	err = tx.QueryRow(ctx, `select e.id::text, e.ref, e.title from elements e join ext_logical_asset x on x.tenant_id = e.tenant_id and x.element_id = e.id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and (e.id = element_ref_id($1) or e.id::text = $1) limit 1`, ref).
		Scan(&id, &r.Key, &r.Title)
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.NotFound("asset", "asset", "asset inesistente: %s", ref)
	}
	return id, r, err
}

// assetRows sono le righe dell'asset: un'applicazione con più servizi ne ha una per servizio, perché ognuno ha la sua versione.
func assetRows(ctx context.Context, tx pgx.Tx, assetID string) ([]AssetReleaseRow, error) {
	rows, err := tx.Query(ctx, `select e.id::text, e.ref, a.code, e.title, coalesce(sv.id::text, ''), coalesce(sv.name, ''), not c.composed
		from (select r.target_id, r.tenant_id, bool_or(rt.key = '`+architecture.RelComposedOf+`') as composed from relations r
			join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key in ('`+architecture.RelComposedOf+`', '`+architecture.RelUses+`')
			where r.source_id = $1 group by 1, 2) c
		join elements e on e.tenant_id = c.tenant_id and e.id = c.target_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		left join application_release_services sv on sv.tenant_id = e.tenant_id and sv.application_element_id = e.id
			and (select count(*) from application_release_services s2 where s2.tenant_id = e.tenant_id and s2.application_element_id = e.id) > 1
		order by not c.composed, lower(e.title), e.id, lower(sv.name)`, assetID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AssetReleaseRow, error) {
		var x AssetReleaseRow
		err := r.Scan(&x.ApplicationID, &x.Key, &x.Code, &x.Name, &x.ServiceID, &x.Service, &x.Shared)
		return x, err
	})
}

// unit è ciò che identifica una riga: il servizio o l'applicazione.
func (r AssetReleaseRow) unit() string {
	if r.ServiceID != "" {
		return r.ServiceID
	}
	return r.ApplicationID
}

// proposed è la versione più recente del servizio che non gira nell'ambiente, e quella che ci gira.
func (b *boardService) proposed(env string) (running, next string, at time.Time) {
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
	st, err := loadSettings(ctx, tx)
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
		var rk, rt *string
		if err := tx.QueryRow(ctx, `select re.ref, re.title from changes c
			left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null
			  and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) where c.id = $1`, ar.change).Scan(&rk, &rt); err != nil {
			return nil, err
		}
		out.Request, out.RequestTitle = sqlval.Deref(rk), sqlval.Deref(rt)
		if out.ChangeLocked, err = assetReleaseOut(ctx, tx, ar.id); err != nil {
			return nil, err
		}
	}
	assetID, ref, err := assetByRef(ctx, tx, asset)
	if err != nil {
		return nil, err
	}
	out.Asset = ref
	if out.Environment, err = planEnv(ctx, tx, env, st); err != nil {
		return nil, err
	}
	if out.Rows, err = assetRows(ctx, tx, assetID); err != nil {
		return nil, err
	}
	if out.Rows == nil {
		out.Rows = []AssetReleaseRow{}
	}
	board, _, err := s.loadBoard(ctx, tx, actor.MemberID, MatrixFilter{applicationReleases: true})
	if err != nil {
		return nil, err
	}
	open := map[string]PlanView{}
	if id != "" {
		plans, err := s.loadPlans(ctx, tx, "p.asset_release_id = $1 and p.status <> 'cancelled' order by p.created_at", id)
		if err != nil {
			return nil, err
		}
		for _, p := range plans {
			open[p.unit()] = p
		}
	}
	for i := range out.Rows {
		r := &out.Rows[i]
		for _, b := range board {
			if b.ID == r.ServiceID || r.ServiceID == "" && sqlval.Deref(b.AppID) == r.ApplicationID {
				r.Running, r.Proposed, _ = b.proposed(out.Environment)
			}
		}
		if p, ok := open[r.unit()]; ok {
			r.Version, r.Status = p.Version, p.Status
		}
	}
	return out, nil
}

// unit: il servizio o l'applicazione del piano.
func (p PlanView) unit() string {
	if p.serviceID != nil {
		return *p.serviceID
	}
	return sqlval.Deref(p.ApplicationID)
}

func loadAssetRelease(ctx context.Context, tx pgx.Tx, id string) (*assetRelease, error) {
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	ar := &assetRelease{id: id}
	err := tx.QueryRow(ctx, `select ar.asset_id::text, ar.change_id::text, c.number, ar.environment, ar.note, to_char(ar.planned_for, 'YYYY-MM-DD')
		from asset_releases ar join changes c on c.tenant_id = ar.tenant_id and c.id = ar.change_id
		join elements e on e.tenant_id = ar.tenant_id and e.id = ar.asset_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		where ar.id = $1 and ar.cancelled_at is null`, id).Scan(&ar.asset, &ar.change, &ar.number, &ar.env, &ar.note, &ar.plannedFor)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return ar, err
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
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	env, err := planEnv(ctx, tx, in.Environment, st)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Change) == "" && strings.TrimSpace(in.Request) == "" {
		return nil, engine.Required("change", "indica il numero di change o la richiesta: è ciò che tiene insieme le applicazioni")
	}
	changeID, number, err := s.planChangeOf(ctx, tx, actor, in.Change, in.Request, "", st)
	if err != nil {
		return nil, err
	}
	if err := lock(ctx, tx, "dso/asset-release/"+assetID); err != nil {
		return nil, err
	}
	var dup bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from asset_releases where asset_id = $1 and change_id = $2 and environment = $3 and cancelled_at is null)", assetID, changeID, env).Scan(&dup); err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.InvalidParams("validation.devsecops.asset_release_duplicate", "change", map[string]any{"asset": ref.Title, "change": number},
			"%s ha già un rilascio con il change %s: modifica quello", ref.Title, number)
	}
	ar := assetRelease{id: db.NewID(), asset: assetID, change: changeID, number: number, env: env}
	if _, err := tx.Exec(ctx, `insert into asset_releases (tenant_id, id, asset_id, change_id, environment, created_by) values (app_tenant(), $1, $2, $3, $4, $5)`,
		ar.id, assetID, changeID, env, sqlval.NullableTrim(actor.MemberID)); err != nil {
		return nil, err
	}
	return s.saveAssetRelease(ctx, tx, actor, ar, in, "devsecops.asset_release.create")
}

// UpdateAssetRelease cambia la data, la nota e che cosa esce. Ciò che è già arrivato dalla pipeline non si tocca.
func (s *Service) UpdateAssetRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in AssetReleaseInput) (*AssetReleaseForm, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if err := lock(ctx, tx, "dso/asset-release/"+id); err != nil {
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

// assetReleaseOut dice se almeno una voce del rilascio dell'asset è già uscita (agganciata a un rilascio).
func assetReleaseOut(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var out bool
	err := tx.QueryRow(ctx, `select exists (select 1 from release_plans where asset_release_id = $1 and status = 'released')`, id).Scan(&out)
	return out, err
}

// changeAssetRelease cambia il change (e la richiesta) del rilascio di un asset, finché nessuna voce è uscita.
// Senza un change nuovo, la richiesta si collega a quello che c'è. Il change passa
// anche ai piani ancora aperti; ar prende i valori nuovi.
func (s *Service) changeAssetRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, ar *assetRelease, in AssetReleaseInput) error {
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return err
	}
	change := strings.TrimSpace(in.Change)
	if change == "" {
		change = ar.number
	}
	changeID, number, err := s.planChangeOf(ctx, tx, actor, change, in.Request, "", st)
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
	var dup bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from asset_releases where asset_id = $1 and change_id = $2 and environment = $3 and cancelled_at is null and id <> $4)",
		ar.asset, changeID, ar.env, ar.id).Scan(&dup); err != nil {
		return err
	}
	if dup {
		var title string
		_ = tx.QueryRow(ctx, `select title from elements where id = $1`, ar.asset).Scan(&title)
		return engine.InvalidParams("validation.devsecops.asset_release_duplicate", "change", map[string]any{"asset": title, "change": number},
			"%s ha già un rilascio con il change %s: modifica quello", title, number)
	}
	if _, err := tx.Exec(ctx, "update asset_releases set change_id = $2, updated_at = now() where id = $1", ar.id, changeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "update release_plans set change_id = $2, updated_at = now() where asset_release_id = $1 and status = 'planned'", ar.id, changeID); err != nil {
		return err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.asset_release.change", "asset_release", ar.id, map[string]any{"asset": ar.asset, "from": ar.number, "to": number}); err != nil {
		return err
	}
	ar.change, ar.number = changeID, number
	return nil
}

func (s *Service) saveAssetRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, ar assetRelease, in AssetReleaseInput, action string) (*AssetReleaseForm, error) {
	plannedFor, err := planDate(in.PlannedFor)
	if err != nil {
		return nil, err
	}
	note, err := planNote(in.Note)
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
		v := clip(strings.TrimSpace(it.Version), 200)
		if v == "" {
			return nil, engine.InvalidParams("validation.devsecops.asset_version_required", "items", map[string]any{"name": name}, "indica la versione di %s, oppure toglila dal rilascio", name)
		}
		wanted[rows[i].unit()] = v
	}
	plans, err := s.loadPlans(ctx, tx, "p.asset_release_id = $1 and p.status <> 'cancelled' order by p.created_at", ar.id)
	if err != nil {
		return nil, err
	}
	if len(wanted) == 0 && !slices.ContainsFunc(plans, func(p PlanView) bool { return p.Status == "released" }) {
		return nil, engine.InvalidCode("validation.devsecops.asset_release_empty", "items", "scegli almeno un'applicazione che esce")
	}
	have := map[string]bool{}
	reason := clip(strings.TrimSpace(in.Reason), 1000)
	if reason == "" {
		reason = "Tolta dal rilascio"
	}
	for _, p := range plans {
		u := p.unit()
		v, in := wanted[u]
		switch {
		case p.Status == "released":
			have[u] = true
		case !in:
			// Una riga che chi modifica non vede non è stata tolta da chi modifica.
			if slices.ContainsFunc(rows, func(r AssetReleaseRow) bool { return r.unit() == u }) {
				if err := cancelPlan(ctx, tx, actor, p.ID, reason); err != nil {
					return nil, err
				}
			}
		default:
			have[u] = true
			if _, err := tx.Exec(ctx, "update release_plans set version = $2, planned_for = $3::date, updated_at = now() where id = $1", p.ID, v, plannedFor); err != nil {
				return nil, err
			}
			if !strings.EqualFold(v, p.Version) {
				if err := s.attachDeclared(ctx, tx, actor, p.ID); err != nil {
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
	if _, err := tx.Exec(ctx, "update asset_releases set planned_for = $2::date, note = $3, excluded = $4::uuid[], updated_at = now() where id = $1", ar.id, plannedFor, note, excluded); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, action, "asset_release", ar.id, map[string]any{"asset": ar.asset, "change": ar.number, "environment": ar.env,
		"planned_for": plannedFor, "items": len(wanted), "excluded": len(excluded)}); err != nil {
		return nil, err
	}
	return s.AssetReleaseFormOf(ctx, tx, actor, "", "", ar.id)
}

// openAssetPlan apre il piano di una riga. Se qualcuno l'aveva già pianificata da sola, con lo stesso change o senza, entra nel rilascio.
func (s *Service) openAssetPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, ar assetRelease, r AssetReleaseRow, version string, plannedFor any) error {
	tag, err := tx.Exec(ctx, `update release_plans set asset_release_id = $1, change_id = $2, planned_for = $3::date, updated_at = now()
		where status = 'planned' and asset_release_id is null and lower(version) = lower($4) and environment = $5 and application_id = $6
		  and coalesce(service_id::text, '') = $7 and (change_id is null or change_id = $2)`, ar.id, ar.change, plannedFor, version, ar.env, r.ApplicationID, r.ServiceID)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	_, err = s.openPlan(ctx, tx, actor, newPlan{version: version, app: r.ApplicationID, service: r.ServiceID, env: ar.env, change: ar.change, number: ar.number, asset: ar.id, plannedFor: plannedFor})
	return err
}

// CancelAssetRelease annulla il rilascio: ciò che non è ancora arrivato dalla pipeline non è più previsto.
func (s *Service) CancelAssetRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) error {
	if !CanManageReleases(actor) {
		return engine.ErrForbidden
	}
	reason = clip(strings.TrimSpace(reason), 1000)
	if reason == "" {
		return engine.InvalidCode("validation.reason_required", "reason", "serve una motivazione")
	}
	if err := lock(ctx, tx, "dso/asset-release/"+id); err != nil {
		return err
	}
	ar, err := loadAssetRelease(ctx, tx, id)
	if err != nil {
		return err
	}
	plans, err := s.loadPlans(ctx, tx, "p.asset_release_id = $1 and p.status = 'planned'", id)
	if err != nil {
		return err
	}
	for _, p := range plans {
		if err := cancelPlan(ctx, tx, actor, p.ID, reason); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, "update asset_releases set cancelled_by = $2, cancelled_at = now(), cancel_reason = $3, updated_at = now() where id = $1", id, sqlval.NullableTrim(actor.MemberID), reason); err != nil {
		return err
	}
	return auditEvent(ctx, tx, actor, "devsecops.asset_release.cancel", "asset_release", id, map[string]any{"asset": ar.asset, "change": ar.number, "reason": reason, "plans": len(plans)})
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
	if out.open, err = s.loadPlans(ctx, tx, `(p.status = 'planned' or p.status = 'released' and p.asset_release_id is not null
		and exists (select 1 from ext_application x where x.tenant_id = p.tenant_id and x.element_id = p.application_id and x.origin = 'third_party'))
		order by p.status, p.planned_for nulls last, p.created_at limit 1000`); err != nil {
		return nil, err
	}
	ids := make([]string, len(out.open))
	for i, p := range out.open {
		ids[i] = p.ID
	}
	run, err := tx.Query(ctx, `select p.id::text, run.version from release_plans p
		join application_release_services sv on sv.tenant_id = p.tenant_id and (sv.id = p.service_id or p.service_id is null and sv.application_element_id = p.application_id)
		join (`+envRunningSQL("")+`) run on run.service_id = sv.id and lower(run.name) = p.environment
		where p.id = any($1::uuid[]) order by lower(run.version) = lower(p.version)`, ids)
	if err != nil {
		return nil, err
	}
	out.running = map[string]string{}
	var plan, version string
	if _, err := pgx.ForEachRow(run, []any{&plan, &version}, func() error { out.running[plan] = version; return nil }); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select ar.id::text, e.ref, e.title, ar.environment, ar.planned_for::timestamptz, ar.created_at, ar.change_id::text,
			coalesce((select jsonb_agg(jsonb_build_object('name', x.name, 'application_ref', x.ref) order by lower(x.name)) from (
				select a.title as name, a.ref from elements a where a.tenant_id = ar.tenant_id and a.id = any(ar.excluded) and a.deleted_at is null
					and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
				union all
				select sv.name, a.ref from application_release_services sv join elements a on a.tenant_id = sv.tenant_id and a.id = sv.application_element_id and a.deleted_at is null
					and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
				where sv.tenant_id = ar.tenant_id and sv.id = any(ar.excluded)) x), '[]')
		from asset_releases ar
		join elements e on e.tenant_id = ar.tenant_id and e.id = ar.asset_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		where ar.cancelled_at is null order by ar.created_at`)
	if err != nil {
		return nil, err
	}
	out.assets, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (*RelAsset, error) {
		a := &RelAsset{}
		return a, r.Scan(&a.ID, &a.Key, &a.Title, &a.Env, &a.PlannedFor, &a.createdAt, &a.change, &a.Excluded)
	})
	return out, err
}

// changeOf è il change previsto per la versione di un servizio che non ne ha dichiarato uno.
func (p *relPlans) changeOf(b *boardService, version string) string {
	for _, x := range p.open {
		if x.Status == "planned" && x.changeID != nil && strings.EqualFold(x.Version, version) && x.covers(b) {
			return *x.changeID
		}
	}
	return ""
}

// covers: il piano riguarda questo servizio.
func (p PlanView) covers(b *boardService) bool {
	if p.serviceID != nil {
		return *p.serviceID == b.ID
	}
	return p.ApplicationID != nil && b.AppID != nil && *p.ApplicationID == *b.AppID
}

// expected sono i piani aperti del change per cui non è arrivato niente. Se è arrivata un'altra versione, il
// componente ricorda quale era prevista.
func (p *relPlans) expected(change string, ps []relPart) (out []RelExpected, planned map[string]string) {
	planned = map[string]string{}
	for _, x := range p.open {
		if sqlval.Deref(x.changeID) != change {
			continue
		}
		arrived := false
		for _, part := range ps {
			if x.covers(part.b) {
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

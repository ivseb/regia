package devsecops

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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

// grantors sono i nomi (al massimo tre) di chi può concedere un ruolo: gli amministratori
// dell'organizzazione attivi. Servono a dire «chiedi a…» dove manca il permesso.
func grantors(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `select distinct m.display_name from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key = 'tenant_admin'
		join members m on m.tenant_id = ra.tenant_id and m.id = ra.member_id and m.status = 'active' and m.member_type = 'standard'
		where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null
		order by 1 limit 3`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if out == nil {
		out = []string{}
	}
	return out, err
}

// PlanView è un rilascio pianificato.
type PlanView struct {
	spaceIDForScope string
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
	changeID, serviceID *string
}

// PlanAsset è il rilascio di un asset di cui un piano fa parte (assetplans.go).
type PlanAsset struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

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

func (s *Service) loadPlans(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]PlanView, error) {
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
			&p.CancelledBy, &p.CancelledAt, &p.CancelReason, &p.changeID, &asset, &a.Key, &a.Title, &p.serviceID, &p.WindowStart, &p.WindowEnd, &p.FrozenAt, &p.DisplayName, &p.spaceIDForScope)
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
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, p := range plans {
		if p.changeID != nil {
			ids = append(ids, *p.changeID)
		}
	}
	refs := map[string]ChangeRef{}
	if len(ids) > 0 {
		cs, err := s.changes(ctx, tx, "c.id = any($1::uuid[])", ids)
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
		p.Production = p.Production || st.isProduction(p.Environment)
		if c, ok := refs[sqlval.Deref(p.changeID)]; ok {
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
	byChange, byPlan, err := windows(ctx, tx, numbers, planIDs)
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
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit < 1 || limit > maxReleaseRows {
		limit = maxReleaseRows
	}
	rows, err := tx.Query(ctx, `with x as (
			select 'release' as kind, r.id::text as id, r.version, sv.name as service, coalesce(ap.title, '') as application, coalesce(xa.code, '') as app_code,
				coalesce(ap.ref, '') as app_key, '' as space, coalesce(en.name, '') as environment, coalesce(en.is_production, pub.production, false) as production,
				case when r.environment_id is null then case when pub.production then 'production' else 'published' end
				     when en.is_production and cur.is_current then 'production' else 'released' end as status, r.released_at as at, to_char(p.planned_for, 'YYYY-MM-DD') as planned_for,
				c.number as change_number, re.ref as request_key, re.title as request_title, p.id::text as plan_id,
				(select count(*)::int from release_manual_items mi where mi.removed_at is null and (mi.release_id = r.id or mi.plan_id = p.id)) as manual_items,
				r.released_at as sort_at, case when r.environment_id is null then coalesce(cardinality(pub.envs), 0) > 0 else cur.is_current end as is_cur,
				coalesce(pub.envs, '{}') as running_in, r.manual_at, mby.display_name as manual_by, r.manual_reason
			from releases r
			left join members mby on mby.tenant_id = r.tenant_id and mby.id = r.manual_by
			cross join lateral (select not exists (
				select 1 from releases r2 where r2.tenant_id = r.tenant_id and r2.service_id = r.service_id and r2.environment_id is not distinct from r.environment_id
				  and r2.withdrawn_reason is null and (r2.released_at, r2.id) > (r.released_at, r.id)) and not exists (
				select 1 from installations i where i.tenant_id = r.tenant_id and i.service_id = r.service_id and i.environment_id = r.environment_id
				  and i.retired_at >= r.released_at) as is_current) cur
			-- Una versione pubblicata non ha un ambiente suo: gira dove un deploy l'ha messa e nessuno l'ha sostituita.
			left join lateral (select array_agg(run.name order by run.ordinal, run.name) as envs, bool_or(run.is_production) as production
				from (`+envRunningSQL("d.service_id = r.service_id")+`) run
				where r.environment_id is null and lower(run.version) = lower(r.version)) pub on true
			join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
			left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
			left join elements ap on ap.tenant_id = sv.tenant_id and ap.id = sv.application_element_id and ap.deleted_at is null
			left join spaces aps on aps.tenant_id = ap.tenant_id and aps.id = ap.space_id
			left join ext_application xa on xa.tenant_id = ap.tenant_id and xa.element_id = ap.id
			left join changes c on c.tenant_id = r.tenant_id and c.id = coalesce(r.change_id, (select rc.change_id from release_changes rc
				join changes c2 on c2.tenant_id = rc.tenant_id and c2.id = rc.change_id where rc.release_id = r.id and c2.kind <> 'version' order by c2.created_at desc limit 1)) and c.kind <> 'version'
			left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
			left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
			left join release_plans p on p.tenant_id = r.tenant_id and p.release_id = r.id
			where r.withdrawn_reason is null
			union all
			select 'plan', p.id::text, p.version, coalesce(sv.name, ''), coalesce(ap.title, ''), coalesce(xa.code, ''),
				coalesce(ap.ref, ''), coalesce(sp.name, ''), coalesce(p.environment, ''), coalesce(en.is_production, p.environment = any($5::text[])),
				p.status, null::timestamptz, to_char(p.planned_for, 'YYYY-MM-DD'),
				c.number, re.ref, re.title, p.id::text,
				(select count(*)::int from release_manual_items mi where mi.removed_at is null and mi.plan_id = p.id),
				coalesce(p.planned_for::timestamptz, p.created_at), false, '{}'::text[], null::timestamptz, null::text, null::text
			from release_plans p
			left join application_release_services sv on sv.tenant_id = p.tenant_id and sv.id = p.service_id
			left join elements ap on ap.tenant_id = p.tenant_id and ap.id = p.application_id and ap.deleted_at is null
			left join spaces aps on aps.tenant_id = ap.tenant_id and aps.id = ap.space_id
			left join ext_application xa on xa.tenant_id = ap.tenant_id and xa.element_id = ap.id
			left join spaces sp on sp.tenant_id = p.tenant_id and sp.id = p.space_id
			left join environments en on en.tenant_id = p.tenant_id and lower(en.name) = p.environment
			left join changes c on c.tenant_id = p.tenant_id and c.id = p.change_id
			left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
			left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
			where p.release_id is null and (p.service_id is null or sv.id is not null)
		)
		select kind, id, version, service, application, app_code, app_key, space, environment, production, status, at, planned_for,
			change_number, request_key, request_title, plan_id, manual_items, is_cur, running_in, manual_at, manual_by, manual_reason
		from x
		where ($1 = '' or upper(change_number)=upper($1) or (not $9 and strpos(upper(coalesce(change_number, '')), upper($1)) > 0) or upper(coalesce(request_key, '')) = upper($1))
		  and ($2 = '' or lower(environment) = lower($2) or $2 in (select lower(n) from unnest(running_in) n))
		  and (($3 = '' and status <> 'cancelled') or status = $3)
		  and ($4 = '' or upper(app_key) = upper($4) or lower(app_code) = lower($4))
		  and ($7 = '' or strpos(lower(concat_ws(' ', version, service, application, app_code, change_number, request_key)), lower($7))>0)
        order by (status = 'planned') desc, sort_at desc nulls last, version, kind, id
        limit $6 offset $8`, strings.TrimSpace(f.Change), normEnv(f.Environment), f.Status, strings.TrimSpace(f.Application), st.ProductionEnvs, limit+1, strings.TrimSpace(f.Query), max(f.Offset, 0), f.Exact)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ReleaseRow, error) {
		var x ReleaseRow
		var manualAt *time.Time
		var manualBy, manualReason *string
		err := r.Scan(&x.Kind, &x.ID, &x.Version, &x.Service, &x.Application, &x.AppCode, &x.AppKey, &x.Space, &x.Environment, &x.Production,
			&x.Status, &x.At, &x.PlannedFor, &x.ChangeNumber, &x.RequestKey, &x.RequestTitle, &x.PlanID, &x.ManualItems, &x.Current, &x.RunningIn,
			&manualAt, &manualBy, &manualReason)
		if manualAt != nil {
			x.Manual = &ManualDecl{By: manualBy, At: manualAt.UTC(), Reason: sqlval.Deref(manualReason)}
		}
		if x.At != nil {
			t := x.At.UTC()
			x.At = &t
		}
		return x, err
	})
	if err != nil {
		return nil, err
	}
	out := &ReleaseList{Items: items, Environments: []string{}, CanPlan: CanManageReleases(actor), Grantors: []string{}}
	if out.Items == nil {
		out.Items = []ReleaseRow{}
	}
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
	byChange, byPlan, err := windows(ctx, tx, numbers, planIDs)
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
	envRows, err := tx.Query(ctx, `select name from environments order by ordinal, name`)
	if err != nil {
		return nil, err
	}
	if out.Environments, err = pgx.CollectRows(envRows, pgx.RowTo[string]); err != nil {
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
	appRows, err := tx.Query(ctx, `select coalesce(ap.ref, ''), coalesce(xa.code, ''), ap.title
		from elements ap
		left join ext_application xa on xa.tenant_id = ap.tenant_id and xa.element_id = ap.id
		where ap.deleted_at is null and (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id))
		  and (exists (select 1 from application_release_services sv where sv.tenant_id = ap.tenant_id and sv.application_element_id = ap.id
				and exists (select 1 from releases r where r.tenant_id = sv.tenant_id and r.service_id = sv.id))
		    or exists (select 1 from release_plans p where p.tenant_id = ap.tenant_id and p.application_id = ap.id))
		order by lower(ap.title), ap.id`)
	if err != nil {
		return nil, err
	}
	if out.Applications, err = pgx.CollectRows(appRows, pgx.RowToStructByPos[ReleaseApp]); err != nil {
		return nil, err
	}
	if out.Applications == nil {
		out.Applications = []ReleaseApp{}
	}
	spRows, err := tx.Query(ctx, `select key, name from spaces where kind = 'project' and not archived order by name`)
	if err != nil {
		return nil, err
	}
	if out.Spaces, err = pgx.CollectRows(spRows, pgx.RowToStructByPos[SpaceRef]); err != nil {
		return nil, err
	}
	if out.Spaces == nil {
		out.Spaces = []SpaceRef{}
	}
	if !out.CanPlan {
		if out.Grantors, err = grantors(ctx, tx); err != nil {
			return nil, err
		}
	}
	return out, nil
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
	version := clip(strings.TrimSpace(in.Version), 200)
	if version == "" {
		return nil, engine.Required("version", "indica la versione o il nome del rilascio")
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	appID, err := appByRef(ctx, tx, in.Application)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Application) != "" && appID == "" {
		return nil, engine.NotFound("application", "application", "applicazione inesistente: %s", in.Application)
	}
	var spaceID string
	if ref := strings.TrimSpace(in.Space); ref != "" {
		err := tx.QueryRow(ctx, `select id::text from spaces where key = upper($1) or id::text = $1 limit 1`, ref).Scan(&spaceID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.NotFound("space", "space", "spazio inesistente: %s", ref)
		}
		if err != nil {
			return nil, err
		}
	}
	var svcID string
	if name := strings.TrimSpace(in.Service); name != "" {
		var svcApp *string
		err := tx.QueryRow(ctx, "select id::text, application_element_id::text from application_release_services where lower(name) = lower($1)", name).Scan(&svcID, &svcApp)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidParams("validation.devsecops.service_unknown", "service", map[string]any{"service": name}, "servizio sconosciuto: %s", name)
		}
		if err != nil {
			return nil, err
		}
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
	env, err := planEnv(ctx, tx, in.Environment, st)
	if err != nil {
		return nil, err
	}
	plannedFor, err := planDate(in.PlannedFor)
	if err != nil {
		return nil, err
	}
	note, err := planNote(in.Note)
	if err != nil {
		return nil, err
	}
	winStart, winEnd, err := planWindow(in.WindowStart, in.WindowEnd)
	if err != nil {
		return nil, err
	}
	changeID, number, err := s.planChangeOf(ctx, tx, actor, in.Change, in.Request, appID, st)
	if err != nil {
		return nil, err
	}
	id, err := s.openPlan(ctx, tx, actor, newPlan{version: version, app: appID, space: spaceID, service: svcID, env: env, change: changeID, number: number, plannedFor: plannedFor, note: note, winStart: winStart, winEnd: winEnd})
	if err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, id)
}

// planEnv è l'ambiente del piano. Se non è indicato vale la produzione vera, quella dove gira più roba; senza
// ambienti conosciuti, il primo nome di produzione della configurazione.
func planEnv(ctx context.Context, tx pgx.Tx, env string, st Settings) (string, error) {
	if env = normEnv(env); env != "" {
		return env, nil
	}
	err := tx.QueryRow(ctx, `select lower(e.name) from environments e where e.is_production and not e.ignored
		order by (select count(*) from installations i where i.tenant_id = e.tenant_id and i.environment_id = e.id and i.retired_at is null) desc, e.ordinal, e.name limit 1`).Scan(&env)
	if errors.Is(err, pgx.ErrNoRows) {
		return st.ProductionEnvs[0], nil
	}
	return env, err
}

// planDate legge la data prevista (AAAA-MM-GG); vuota è nil.
func planDate(s string) (any, error) {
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

func planNote(s string) (string, error) {
	note := strings.TrimSpace(s)
	if len([]rune(note)) > 2000 {
		return "", engine.TooLong("note", 2000, "la nota è troppo lunga (al massimo 2000 caratteri)")
	}
	return note, nil
}

// planChangeOf trova o crea il change del piano e gli collega la richiesta. Con la sola richiesta il
// numero è la sua chiave; senza né l'uno né l'altra è vuoto.
func (s *Service) planChangeOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, change, request, appID string, st Settings) (id, number string, err error) {
	var reqID, reqKey string
	if ref := strings.TrimSpace(request); ref != "" {
		if reqID, err = requestByRef(ctx, tx, ref); err != nil {
			return "", "", err
		}
		if reqID == "" {
			return "", "", engine.NotFound("request", "request", "richiesta inesistente: %s", ref)
		}
		if err := tx.QueryRow(ctx, `select e.ref from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where e.id = $1`, reqID).Scan(&reqKey); err != nil {
			return "", "", err
		}
	}
	change = strings.TrimSpace(change)
	if engine.IsUUID(change) {
		// Un change scelto fra gli elementi di Regia (CHG-n): vale il suo numero, o la sua chiave se non ne ha ancora uno.
		err := tx.QueryRow(ctx, `select coalesce(c.number, e.ref) from elements e
			join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'change'
			left join changes c on c.tenant_id = e.tenant_id and c.element_id = e.id
			where e.id = $1 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			limit 1`, change).Scan(&change)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", engine.NotFound("change", "change", "change inesistente: %s", change)
		}
		if err != nil {
			return "", "", err
		}
	}
	number = normChange(change)
	if number == "" {
		number = reqKey
	}
	if number == "" {
		return "", "", nil
	}
	id, linked, err := s.ensureChange(ctx, tx, actor, number, "", nil, st)
	if err != nil {
		return "", "", err
	}
	// Il change nato dal piano non resta senza nessuno: chi pianifica lo porta avanti, il responsabile
	// dell'applicazione si copia dall'applicazione.
	if err := s.eng.Emit(context.WithValue(ctx, plannedKey{}, PlannedBy{Actor: actor, AppID: appID}), tx, EventChangePlanned, id); err != nil {
		return "", "", err
	}
	switch {
	case reqID != "" && linked == "":
		if _, err := tx.Exec(ctx, "update changes set request_element_id = $2, request_source = 'manual', updated_at = now() where id = $1", id, reqID); err != nil {
			return "", "", err
		}
		if err := auditEvent(ctx, tx, actor, "devsecops.change.link", "change", id, map[string]any{"request": reqID, "by": "manual"}); err != nil {
			return "", "", err
		}
	case reqID != "" && linked != reqID:
		return "", "", engine.InvalidParams("validation.devsecops.change_other_request", "request", map[string]any{"change": number},
			"il change %s è già collegato a un'altra richiesta", number)
	}
	return id, number, nil
}

// newPlan è un piano da aprire, con i riferimenti già risolti.
type newPlan struct {
	version, app, space, service, env, note string
	change, number                          string // id e numero del change
	asset                                   string // il rilascio dell'asset di cui fa parte
	plannedFor                              any
	winStart, winEnd                        any // la finestra (time.Time) o nil
}

// openPlan apre il piano e lo aggancia subito se la pipeline ha già dichiarato quella versione.
func (s *Service) openPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, p newPlan) (string, error) {
	// Un solo piano aperto per versione, ambiente e applicazione (o spazio) e servizio.
	var dup bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from release_plans where status = 'planned' and lower(version) = lower($1)
		and coalesce(environment, '') = $2 and coalesce(application_id::text, '') = $3 and coalesce(space_id::text, '') = $4 and coalesce(service_id::text, '') = $5)`,
		p.version, p.env, p.app, p.space, p.service).Scan(&dup); err != nil {
		return "", err
	}
	if dup {
		return "", engine.InvalidParams("validation.devsecops.plan_duplicate", "version", map[string]any{"version": p.version, "environment": p.env},
			"c'è già un rilascio pianificato %s in %s", p.version, p.env)
	}
	id := db.NewID()
	if _, err := tx.Exec(ctx, `insert into release_plans (tenant_id, id, version, application_id, space_id, service_id, environment, change_id, planned_for, note, created_by, asset_release_id, window_start, window_end)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8::date, $9, $10, $11, $12, $13)`,
		id, p.version, sqlval.NullableTrim(p.app), sqlval.NullableTrim(p.space), sqlval.NullableTrim(p.service), p.env, sqlval.NullableTrim(p.change), p.plannedFor, p.note, sqlval.NullableTrim(actor.MemberID), sqlval.NullableTrim(p.asset), p.winStart, p.winEnd); err != nil {
		return "", err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.release_plan.create", "release_plan", id, map[string]any{"version": p.version,
		"application": p.app, "space": p.space, "service": p.service, "environment": p.env, "change": p.number, "asset_release": p.asset, "planned_for": p.plannedFor}); err != nil {
		return "", err
	}
	return id, s.attachDeclared(ctx, tx, actor, id)
}

// attachDeclared aggancia il piano alla versione già dichiarata dalla pipeline, se c'è. Nel rilascio di un asset il
// change è di tutte le applicazioni: non basta a dire che la versione è di questa.
func (s *Service) attachDeclared(ctx context.Context, tx pgx.Tx, actor engine.Actor, planID string) error {
	var relID string
	err := tx.QueryRow(ctx, `select r.id::text from release_plans p
		join releases r on r.tenant_id = p.tenant_id and lower(r.version) = lower(p.version)
		join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
		left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
		where p.id = $1 and p.status = 'planned' and (r.environment_id is null or lower(en.name) = p.environment)
		  and (r.service_id = p.service_id or (p.service_id is null and sv.application_element_id = p.application_id)
		       or (p.asset_release_id is null and r.change_id = p.change_id))
		  and not exists (select 1 from release_plans p2 where p2.release_id = r.id)
		order by (r.environment_id is not null) desc, r.released_at desc limit 1`, planID).Scan(&relID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.attachPlan(ctx, tx, actor, planID, relID)
}

// matchPlan aggancia al rilascio appena ricevuto dalla pipeline il rilascio pianificato con la
// stessa versione e lo stesso ambiente (o senza ambiente, da una parte o dall'altra), per lo stesso servizio, la stessa
// applicazione o lo stesso change. Se il rilascio ha già un piano, ne riallinea solo il change.
func (s *Service) matchPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, releaseID string) error {
	var planID string
	err := tx.QueryRow(ctx, `select id::text from release_plans where release_id = $1`, releaseID).Scan(&planID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if planID == "" {
		err = tx.QueryRow(ctx, `select p.id::text from releases r
			join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
			left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
			join release_plans p on p.tenant_id = r.tenant_id and p.status = 'planned' and p.release_id is null
			 and lower(p.version) = lower(r.version) and (p.environment is null or r.environment_id is null or p.environment = lower(en.name))
			 and (p.service_id = r.service_id or (p.service_id is null and p.application_id = sv.application_element_id)
			      or (p.asset_release_id is null and p.change_id is not null and p.change_id = r.change_id))
			where r.id = $1
			order by (p.service_id = r.service_id) desc nulls last, (p.application_id = sv.application_element_id) desc nulls last, p.created_at limit 1`, releaseID).Scan(&planID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.attachPlan(ctx, tx, actor, planID, releaseID)
	}
	return planChange(ctx, tx, planID, releaseID)
}

// attachPlan aggancia il piano al rilascio della pipeline.
func (s *Service) attachPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, planID, releaseID string) error {
	if _, err := tx.Exec(ctx, `update release_plans set release_id = $2, status = 'released', attached_at = now(), updated_at = now() where id = $1`,
		planID, releaseID); err != nil {
		return err
	}
	if err := planChange(ctx, tx, planID, releaseID); err != nil {
		return err
	}
	return auditEvent(ctx, tx, actor, "devsecops.release_plan.attach", "release_plan", planID, map[string]any{"release": releaseID})
}

// planChange: se la pipeline non ha dichiarato il change, il rilascio prende quello del piano.
func planChange(ctx context.Context, tx pgx.Tx, planID, releaseID string) error {
	_, err := tx.Exec(ctx, `update releases r set change_id = p.change_id, change_number = c.number, updated_at = now()
		from release_plans p join changes c on c.tenant_id = p.tenant_id and c.id = p.change_id
		where p.id = $1 and r.id = $2 and r.change_id is null`, planID, releaseID)
	return err
}

// plannedChange è il change del rilascio pianificato per l'applicazione (o uno dei servizi), la
// versione e l'ambiente: il gate lo usa quando la pipeline non dichiara né change né richiesta.
func plannedChange(ctx context.Context, tx pgx.Tx, appID string, svcIDs []string, version, env string) (string, error) {
	if version == "" {
		return "", nil
	}
	var number string
	err := tx.QueryRow(ctx, `select c.number from release_plans p join changes c on c.tenant_id = p.tenant_id and c.id = p.change_id
		where p.status = 'planned' and lower(p.version) = lower($1) and (p.environment is null or p.environment = $2)
		  and (p.application_id::text = $3 or p.service_id::text = any($4))
		order by p.created_at limit 1`, version, env, appID, svcIDs).Scan(&number)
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
	var status string
	if err := tx.QueryRow(ctx, "select status from release_plans where id = $1 for update", id).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if status != "planned" {
		return nil, engine.InvalidCode("validation.devsecops.plan_not_open", "status", "il rilascio non è più pianificato: è già arrivato dalla pipeline o è stato annullato")
	}
	if err := cancelPlan(ctx, tx, actor, id, clip(reason, 1000)); err != nil {
		return nil, err
	}
	// Tolto dal rilascio di un asset: resta scritto che è fuori di proposito.
	if _, err := tx.Exec(ctx, `update asset_releases ar set excluded = array_append(ar.excluded, coalesce(p.service_id, p.application_id)), updated_at = now()
		from release_plans p where p.id = $1 and ar.tenant_id = p.tenant_id and ar.id = p.asset_release_id
		  and coalesce(p.service_id, p.application_id) is not null and not coalesce(p.service_id, p.application_id) = any(ar.excluded)`, id); err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, id)
}

func cancelPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) error {
	if _, err := tx.Exec(ctx, `update release_plans set status = 'cancelled', cancelled_by = $2, cancelled_at = now(), cancel_reason = $3, updated_at = now() where id = $1`,
		id, sqlval.NullableTrim(actor.MemberID), reason); err != nil {
		return err
	}
	return auditEvent(ctx, tx, actor, "devsecops.release_plan.cancel", "release_plan", id, map[string]any{"reason": reason})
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

// manualItems: gli elementi collegati a mano (non tolti) al rilascio della pipeline (e al suo
// piano) o al rilascio pianificato.
func manualItems(ctx context.Context, tx pgx.Tx, releaseID, planID string) ([]ReleaseItem, error) {
	rows, err := tx.Query(ctx, `select e.id::text, coalesce(e.ref, ''), e.title, t.key, t.name, coalesce(o.name, ''), coalesce(o.category, ''),
			mi.id::text, m.display_name, mi.added_at, mi.reason, mi.plan_id is not null, mi.baseline
		from release_manual_items mi
		join elements e on e.tenant_id = mi.tenant_id and e.id = mi.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join members m on m.tenant_id = mi.tenant_id and m.id = mi.added_by
		where mi.removed_at is null
		  and (($1 <> '' and (mi.release_id::text = $1 or mi.plan_id in (select p.id from release_plans p where p.release_id::text = $1)))
		       or ($2 <> '' and mi.plan_id::text = $2))
		order by mi.added_at, e.id`, releaseID, planID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ReleaseItem, error) {
		var it ReleaseItem
		var m ManualLink
		err := r.Scan(&it.ID, &it.Key, &it.Title, &it.Type, &it.TypeName, &it.State, &it.StateCategory, &m.ID, &m.By, &m.At, &m.Reason, &m.Planned, &m.Baseline)
		m.At = m.At.UTC()
		it.Manual = &m
		it.Group = noteGroup(it.Type)
		return it, err
	})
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
	el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(in.Element))
	if errors.Is(err, engine.ErrNotFound) {
		return nil, engine.NotFound("element", "element", "elemento inesistente: %s", in.Element)
	}
	if err != nil {
		return nil, err
	}
	if el.Key == "" {
		return nil, engine.NotFound("element", "element", "elemento inesistente: %s", in.Element)
	}
	if _, err := tx.Exec(ctx, `select id from release_plans where id=$1 for update`, target); err != nil {
		return nil, err
	}
	releaseID, planID, err := itemTarget(ctx, tx, target)
	if err != nil {
		return nil, err
	}
	if err := lock(ctx, tx, "dso/items/"+releaseID+planID); err != nil {
		return nil, err
	}
	var dup bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from release_manual_items mi where mi.removed_at is null and mi.element_id = $1
		and (($2 <> '' and (mi.release_id::text = $2 or mi.plan_id in (select p.id from release_plans p where p.release_id::text = $2)))
		     or ($3 <> '' and mi.plan_id::text = $3)))`, el.ID, releaseID, planID).Scan(&dup); err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.InvalidParams("validation.devsecops.item_already_linked", "element", map[string]any{"key": el.Key},
			"%s è già collegato a mano a questo rilascio", el.Key)
	}
	id := db.NewID()
	if _, err := tx.Exec(ctx, `insert into release_manual_items (tenant_id, id, release_id, plan_id, element_id, reason, added_by)
		values (app_tenant(), $1, $2, $3, $4, $5, $6)`, id, sqlval.NullableTrim(releaseID), sqlval.NullableTrim(planID), el.ID, reason, sqlval.NullableTrim(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.release_item.add", "release_item", id, map[string]any{"release": releaseID, "plan": planID,
		"element": el.ID, "key": el.Key, "reason": reason}); err != nil {
		return nil, err
	}
	return s.ReleaseDetailOf(ctx, tx, actor, target)
}

// itemTarget: il rilascio della pipeline o il piano a cui collegare. Un piano già agganciato
// passa al suo rilascio; un piano annullato non riceve elementi.
func itemTarget(ctx context.Context, tx pgx.Tx, target string) (releaseID, planID string, err error) {
	var ok bool
	if err = tx.QueryRow(ctx, "select exists (select 1 from releases where id = $1)", target).Scan(&ok); err != nil {
		return
	}
	if ok {
		return target, "", nil
	}
	var status string
	var rel *string
	if err = tx.QueryRow(ctx, "select status, release_id::text from release_plans where id = $1", target).Scan(&status, &rel); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = engine.ErrNotFound
		}
		return
	}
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
	if _, err := tx.Exec(ctx, `select id from release_plans where id=(select plan_id from release_manual_items where id=$1) for update`, id); err != nil {
		return nil, err
	}
	var rel, plan *string
	var elID string
	err := tx.QueryRow(ctx, `update release_manual_items set removed_by = $2, removed_at = now(), removed_reason = $3
		where id = $1 and removed_at is null returning release_id::text, plan_id::text, element_id::text`, id, sqlval.NullableTrim(actor.MemberID), clip(reason, 1000)).
		Scan(&rel, &plan, &elID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.release_item.remove", "release_item", id, map[string]any{"release": sqlval.Deref(rel), "plan": sqlval.Deref(plan),
		"element": elID, "reason": clip(reason, 1000)}); err != nil {
		return nil, err
	}
	target := sqlval.Deref(rel)
	if target == "" {
		target = sqlval.Deref(plan)
	}
	return s.ReleaseDetailOf(ctx, tx, actor, target)
}

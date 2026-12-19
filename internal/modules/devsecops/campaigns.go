package devsecops

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Campagne con ricette.
//
// Una campagna è la stessa CVE (o lo stesso pacchetto vulnerabile) su più servizi, aperta da chi
// fa sicurezza con un titolo, una scadenza (dall'orologio delle 48 ore per le critiche, dallo
// SLA per le altre), un responsabile e una ricetta: la strada consigliata, riusabile tra
// campagne (pacchetto, versione minima sicura, strada nella scala del correttore, padre da
// aggiornare per le transitive, note a parole).
//
// I bersagli non si scrivono a mano: si calcolano ogni volta dai finding (esclusi quelli «non ci
// riguarda» e in eccezione, come fa il cancello), dalle correzioni e dai rilasci. Una campagna
// può dichiarare un servizio «a monte» (una libreria interna condivisa): chi lo usa aspetta che la
// versione corretta del monte sia rilasciata, poi passa a «da fare». Una correzione arrivata con
// una strada peggiore di quella della ricetta si segnala nella campagna; il suo verdetto non cambia.

// Stati di un bersaglio.
const (
	TargetTodo        = "todo"             // da fare
	TargetInProgress  = "in_progress"      // correzione in corso (proposta)
	TargetReady       = "ready"            // pronta o da firmare (unita, pronta, rilasciata ma non ancora verificata)
	TargetReleased    = "released"         // rilasciata: il finding è chiuso in produzione
	TargetNotAffected = "not_affected"     // non ci riguarda (VEX o falso positivo)
	TargetException   = "exception"        // rischio accettato con un'eccezione
	TargetUpstream    = "waiting_upstream" // aspetta il monte
	TargetLate        = "late"             // in ritardo: scadenza passata e non ancora chiusa
)

// CampaignStates sono gli stati nell'ordine in cui si mostrano.
var CampaignStates = []string{TargetLate, TargetTodo, TargetUpstream, TargetInProgress, TargetReady, TargetReleased, TargetNotAffected, TargetException}

func strategyRank(s string) int { return slices.Index(fixStrategies, s) }

// CanSecure: chi decide da sicurezza (apre e chiude le campagne, salva ricette e politica di Renovate).
func CanSecure(a engine.Actor) bool { return canSecure(a) }

// RecipeStrategies sono le strade di una ricetta, dalla più leggera alla più invasiva.
func RecipeStrategies() []string { return slices.Clone(fixStrategies) }

// ---------------------------------------------------------------------------
// Ricette

// Recipe è la strada consigliata per correggere un pacchetto.
type Recipe struct {
	ID          string    `json:"id"`
	Number      int       `json:"number"`
	Code        string    `json:"code"` // RC-n
	Package     string    `json:"package"`
	SafeVersion string    `json:"safe_version"`
	Strategy    string    `json:"strategy"`
	Parent      string    `json:"parent"`
	Notes       string    `json:"notes"`
	UpdatedBy   *string   `json:"updated_by"`
	UpdatedAt   time.Time `json:"updated_at"`
	Campaigns   int       `json:"campaigns"`
}

// RecipeInput è una ricetta nuova o modificata.
type RecipeInput struct {
	Package     string `json:"package"`
	SafeVersion string `json:"safe_version"`
	Strategy    string `json:"strategy"`
	Parent      string `json:"parent"`
	Notes       string `json:"notes"`
}

const recipeCols = `r.id::text, r.number, r.package, r.safe_version, r.strategy, r.parent, r.notes, um.display_name, r.updated_at,
	(select count(*) from vuln_campaigns c where c.tenant_id = r.tenant_id and c.recipe_id = r.id)::int
	from vuln_recipes r left join members um on um.tenant_id = r.tenant_id and um.id = r.updated_by`

func scanRecipe(row pgx.Row) (Recipe, error) {
	var r Recipe
	err := row.Scan(&r.ID, &r.Number, &r.Package, &r.SafeVersion, &r.Strategy, &r.Parent, &r.Notes, &r.UpdatedBy, &r.UpdatedAt, &r.Campaigns)
	r.Code = fmt.Sprintf("RC-%d", r.Number)
	return r, err
}

// ListRecipes elenca le ricette; pkg filtra per pacchetto (le ricette di quel pacchetto prima).
func (s *Service) ListRecipes(ctx context.Context, tx pgx.Tx, actor engine.Actor, pkg string) ([]Recipe, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := tx.Query(ctx, "select "+recipeCols+` where $1 = '' or lower(r.package) = lower($1) order by lower(r.package), r.number desc limit 500`, strings.TrimSpace(pkg))
	if err != nil {
		return nil, err
	}
	out := []Recipe{}
	for rows.Next() {
		r, err := scanRecipe(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	rows.Close()
	return out, rows.Err()
}

func (in *RecipeInput) clean() error {
	in.Package, in.SafeVersion, in.Parent, in.Notes = clip(in.Package, 300), clip(in.SafeVersion, 120), clip(in.Parent, 300), clip(in.Notes, 4000)
	in.Strategy = strings.ToLower(strings.TrimSpace(in.Strategy))
	if in.Package == "" {
		return engine.Required("recipe.package", "indica il pacchetto da correggere")
	}
	if !slices.Contains(fixStrategies, in.Strategy) {
		return engine.InvalidCode("validation.devsecops.recipe_strategy", "recipe.strategy",
			"strada non valida (lockfile, direct, parent, major, override, base_image, os_packages, remove)")
	}
	if (in.Strategy == "parent" || in.Strategy == "override") && in.Parent == "" {
		return engine.InvalidCode("validation.devsecops.recipe_parent", "recipe.parent", "per una dipendenza indiretta indica il padre che la include")
	}
	return nil
}

// SaveRecipe crea (id vuoto) o modifica una ricetta. Solo chi fa sicurezza.
func (s *Service) SaveRecipe(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in RecipeInput) (*Recipe, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	now := s.now()
	if id == "" {
		if err := lock(ctx, tx, "dso/recipe-number"); err != nil {
			return nil, err
		}
		id = db.NewID()
		if _, err := tx.Exec(ctx, `insert into vuln_recipes (tenant_id, id, number, package, safe_version, strategy, parent, notes, created_by, created_at, updated_by, updated_at)
			values (app_tenant(), $1, (select coalesce(max(number), 0) + 1 from vuln_recipes), $2, $3, $4, $5, $6, $7, $8, $7, $8)`,
			id, in.Package, in.SafeVersion, in.Strategy, in.Parent, in.Notes, sqlval.NullableTrim(actor.MemberID), now); err != nil {
			return nil, err
		}
	} else {
		tag, err := tx.Exec(ctx, `update vuln_recipes set package = $2, safe_version = $3, strategy = $4, parent = $5, notes = $6, updated_by = $7, updated_at = $8
			where id::text = $1 or ('RC-' || number) = upper($1)`, id, in.Package, in.SafeVersion, in.Strategy, in.Parent, in.Notes, sqlval.NullableTrim(actor.MemberID), now)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, engine.ErrNotFound
		}
	}
	r, err := scanRecipe(tx.QueryRow(ctx, "select "+recipeCols+" where r.id::text = $1 or ('RC-' || r.number) = upper($1)", id))
	if err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.recipe_save", "vuln_recipe", r.ID, map[string]any{"number": r.Number, "package": r.Package,
		"strategy": r.Strategy, "safe_version": r.SafeVersion, "parent": r.Parent}); err != nil {
		return nil, err
	}
	return &r, nil
}

// ---------------------------------------------------------------------------
// Campagne

// CampaignInput apre una campagna. Recipe (nuova) o RecipeID (esistente); Owner: id del membro
// (vuoto = chi apre); DueAt vuoto = dall'orologio delle 48 ore o dallo SLA. UpstreamService: id o
// nome del servizio a monte; UpstreamPackage: come lo vedono gli SBOM di chi lo usa (vuoto = il
// nome del servizio); UpstreamVersion: la versione corretta attesa.
type CampaignInput struct {
	Title           string       `json:"title"`
	CVE             string       `json:"cve"`
	Package         string       `json:"package"`
	DueAt           *time.Time   `json:"due_at"`
	Owner           string       `json:"owner"`
	RecipeID        string       `json:"recipe_id"`
	Recipe          *RecipeInput `json:"recipe"`
	UpstreamService string       `json:"upstream_service"`
	UpstreamPackage string       `json:"upstream_package"`
	UpstreamVersion string       `json:"upstream_version"`
}

// CampaignSummary è l'avanzamento della campagna.
type CampaignSummary struct {
	Total    int            `json:"total"`
	Done     int            `json:"done"` // rilasciati o esclusi
	Percent  int            `json:"percent"`
	Counts   map[string]int `json:"counts"`
	Late     int            `json:"late"`
	Worse    int            `json:"worse"` // correzioni con una strada peggiore della ricetta
	Complete bool           `json:"complete"`
}

// CampaignItem è una campagna nell'elenco.
type CampaignItem struct {
	ID              string          `json:"id"`
	Number          int             `json:"number"`
	Code            string          `json:"code"` // CMP-n
	Title           string          `json:"title"`
	CVE             string          `json:"cve"`
	Package         string          `json:"package"`
	Severity        string          `json:"severity"`
	DueAt           time.Time       `json:"due_at"`
	InitialDueAt    *time.Time      `json:"initial_due_at"`
	ReferenceAt     *time.Time      `json:"reference_at"`
	ReferenceDueAt  *time.Time      `json:"reference_due_at"`
	ReferenceRule   *string         `json:"reference_rule"`
	Overdue         bool            `json:"overdue"`
	OwnerID         *string         `json:"owner_id"`
	Owner           *string         `json:"owner"`
	Status          string          `json:"status"` // open | closed
	CreatedBy       *string         `json:"created_by"`
	CreatedAt       time.Time       `json:"created_at"`
	ClosedAt        *time.Time      `json:"closed_at"`
	ClosedBy        *string         `json:"closed_by"`
	CloseNote       string          `json:"close_note"`
	Recipe          *Recipe         `json:"recipe"`
	UpstreamID      *string         `json:"upstream_service_id"`
	Upstream        *string         `json:"upstream_service"`
	UpstreamPackage string          `json:"upstream_package"`
	UpstreamVersion string          `json:"upstream_version"`
	Summary         CampaignSummary `json:"summary"`
}

// TargetFix è la correzione che conta per un bersaglio.
type TargetFix struct {
	ID       string  `json:"id"`
	Code     string  `json:"code"`
	Status   string  `json:"status"`
	Verdict  string  `json:"verdict"`
	Pending  bool    `json:"pending"` // aspetta una firma
	Rejected bool    `json:"rejected"`
	Strategy string  `json:"strategy"` // la strada più invasiva tra le librerie mosse
	URL      *string `json:"url"`
	// Worse: la strada è peggiore di quella della ricetta (si segnala, il verdetto non cambia).
	Worse bool `json:"worse"`
}

// CampaignTarget è un servizio colpito, con il suo avanzamento.
type CampaignTarget struct {
	ServiceID string  `json:"service_id"`
	Service   string  `json:"service"`
	AppID     *string `json:"application_id"`
	AppKey    *string `json:"application_key"`
	App       *string `json:"application"`
	// AppOrigin: internal (sviluppata da noi) o third_party (software di terze parti, si corregge
	// aggiornando il prodotto); sempre valorizzata, internal se il servizio non ha un'applicazione.
	AppOrigin string  `json:"application_origin"`
	Team      *string `json:"team"`
	// State: lo stato calcolato (late se la scadenza è passata); Phase: lo stato sotto il ritardo.
	State    string     `json:"state"`
	Phase    string     `json:"phase"`
	Findings int        `json:"findings"`
	Open     int        `json:"open"`
	DueAt    *time.Time `json:"due_at"` // la scadenza più vicina tra i finding aperti
	Fix      *TargetFix `json:"fix"`
	// Upstream: è il servizio a monte; UsesUpstream: lo usa (lo trova nello SBOM).
	Upstream     bool `json:"upstream"`
	UsesUpstream bool `json:"uses_upstream"`
	// CanAct: l'utente può agire su questo bersaglio (sicurezza o referente del team owner).
	CanAct bool `json:"can_act"`
	// FindingID: la vulnerabilità aperta con la scadenza più vicina, da cui avviare «Prepara la
	// correzione» (operazioni); vuoto se non ce n'è di aperte.
	FindingID string `json:"finding_id,omitempty"`
}

// UpstreamView è il servizio a monte di una campagna.
type UpstreamView struct {
	ServiceID  string     `json:"service_id"`
	Service    string     `json:"service"`
	Package    string     `json:"package"`
	Version    string     `json:"version"`
	Released   bool       `json:"released"`
	ReleasedAt *time.Time `json:"released_at"`
	Dependents int        `json:"dependents"`
}

// CampaignDetail è una campagna con i bersagli.
type CampaignDetail struct {
	CampaignItem
	Targets      []CampaignTarget `json:"targets"`
	UpstreamInfo *UpstreamView    `json:"upstream"`
	CanManage    bool             `json:"can_manage"`
}

const campaignCols = `c.id::text, c.number, c.title, c.cve, c.package, c.due_at, c.initial_due_at, c.reference_at, c.reference_due_at, c.reference_rule, c.owner_id::text, om.display_name, c.status, cm.display_name, c.created_at,
	c.closed_at, xm.display_name, c.close_note, c.recipe_id::text, c.upstream_service_id::text, us.name, c.upstream_package, c.upstream_version
	from vuln_campaigns c
	left join members om on om.tenant_id = c.tenant_id and om.id = c.owner_id
	left join members cm on cm.tenant_id = c.tenant_id and cm.id = c.created_by
	left join members xm on xm.tenant_id = c.tenant_id and xm.id = c.closed_by
	left join services us on us.tenant_id = c.tenant_id and us.id = c.upstream_service_id`

func scanCampaign(row pgx.Row) (CampaignItem, *string, error) {
	var c CampaignItem
	var recipe *string
	err := row.Scan(&c.ID, &c.Number, &c.Title, &c.CVE, &c.Package, &c.DueAt, &c.InitialDueAt, &c.ReferenceAt, &c.ReferenceDueAt, &c.ReferenceRule, &c.OwnerID, &c.Owner, &c.Status, &c.CreatedBy, &c.CreatedAt,
		&c.ClosedAt, &c.ClosedBy, &c.CloseNote, &recipe, &c.UpstreamID, &c.Upstream, &c.UpstreamPackage, &c.UpstreamVersion)
	c.Code = fmt.Sprintf("CMP-%d", c.Number)
	return c, recipe, err
}

// campaignFindings: i finding della campagna, dal più grave. Contano quelli ancora aperti o
// esclusi, e quelli chiusi da un mese prima dell'apertura in poi (chi ha già corretto conta).
const campaignFindingsSQL = `select f.id::text, f.service_id::text, f.stage, f.severity, f.due_at, f.first_seen, coalesce(f.package,'')
	from findings f
	where f.service_id is not null and f.severity <> 'info' and f.category = 'vulnerability'
	  and not exists (select 1 from services sa where sa.tenant_id = f.tenant_id and sa.id = f.service_id and sa.archived_at is not null)
	  and ($1 = '' or f.cve = $1 or $1 = any(f.aliases))
	  and ($2 = '' or lower(coalesce(f.package, '')) = lower($2))
	  and (f.stage in ('open','taken','in_progress','resolved','exception','not_affected')
	       or f.closed_at >= $3::timestamptz - interval '30 days' or f.first_seen >= $3::timestamptz)`

type campaignFinding struct {
	id, service, stage, severity, pkg string
	first                             time.Time
	due                               *time.Time
}

func loadCampaignFindings(ctx context.Context, tx pgx.Tx, cve, pkg string, since time.Time) ([]campaignFinding, error) {
	rows, err := tx.Query(ctx, campaignFindingsSQL, cve, pkg, since)
	if err != nil {
		return nil, err
	}
	out := []campaignFinding{}
	var f campaignFinding
	_, err = pgx.ForEachRow(rows, []any{&f.id, &f.service, &f.stage, &f.severity, &f.due, &f.first, &f.pkg}, func() error {
		out = append(out, f)
		return nil
	})
	return out, err
}

var fixStatusRank = map[string]int{"proposed": 1, "ready": 2, "merged": 3, "released": 4}

// computeTargets calcola i bersagli e il riepilogo di una campagna.
func (s *Service) computeTargets(ctx context.Context, tx pgx.Tx, actor engine.Actor, c *CampaignItem, recipe *Recipe) ([]CampaignTarget, *UpstreamView, error) {
	now := s.now()
	finds, err := loadCampaignFindings(ctx, tx, c.CVE, c.Package, c.CreatedAt)
	if err != nil {
		return nil, nil, err
	}
	bySvc := map[string][]campaignFinding{}
	var svcIDs, findIDs []string
	c.Severity = ""
	for _, f := range finds {
		if _, ok := bySvc[f.service]; !ok {
			svcIDs = append(svcIDs, f.service)
		}
		bySvc[f.service] = append(bySvc[f.service], f)
		findIDs = append(findIDs, f.id)
		if sevRank[f.severity] > sevRank[c.Severity] {
			c.Severity = f.severity
		}
	}
	if c.UpstreamID != nil && !slices.Contains(svcIDs, *c.UpstreamID) {
		svcIDs = append(svcIDs, *c.UpstreamID)
	}
	if svcIDs == nil {
		svcIDs = []string{}
	}
	if findIDs == nil {
		findIDs = []string{}
	}
	// I servizi con l'applicazione e il team.
	type svcRow struct {
		name                     string
		appID, appKey, app, team *string
		origin                   string
	}
	svcs := map[string]svcRow{}
	rows, err := tx.Query(ctx, `select sv.id::text, sv.name, sv.application_element_id::text, ae.ref, ae.title, t.name, coalesce(a.origin, 'internal')
		from services sv
		left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id
		left join ext_application a on a.tenant_id = sv.tenant_id and a.element_id = sv.application_element_id
		left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
		where sv.id = any($1::uuid[])`, svcIDs)
	if err != nil {
		return nil, nil, err
	}
	var sid string
	var sr svcRow
	if _, err := pgx.ForEachRow(rows, []any{&sid, &sr.name, &sr.appID, &sr.appKey, &sr.app, &sr.team, &sr.origin}, func() error {
		svcs[sid] = sr
		return nil
	}); err != nil {
		return nil, nil, err
	}
	// Le correzioni dei servizi che toccano la campagna: dichiarano uno dei suoi finding o la CVE.
	type fixRow struct {
		TargetFix
		service    string
		version    string
		strategies []string
		first      time.Time
	}
	fixes := map[string]fixRow{}
	rows, err = tx.Query(ctx, `select fa.id::text, 'FX-' || fa.number, fa.service_id::text, fa.status, fa.verdict, `+fixPending+`, fa.rejected, fa.url, fa.version,
		coalesce((select array_agg(distinct ch.strategy) from fix_attempt_changes ch where ch.tenant_id = fa.tenant_id and ch.attempt_id = fa.id and ch.strategy <> 'undeclared'), '{}'),
		fa.first_at
		from fix_attempts fa
		where fa.service_id = any($1::uuid[]) and fa.status not in ('failed','abandoned','withdrawn')
		  and (exists (select 1 from fix_attempt_findings ff where ff.tenant_id = fa.tenant_id and ff.attempt_id = fa.id and ff.finding_id = any($2::uuid[]))
		       or ($3 <> '' and $3 = any(fa.fixed)))
		order by fa.first_at`, svcIDs, findIDs, c.CVE)
	if err != nil {
		return nil, nil, err
	}
	var fr fixRow
	if _, err := pgx.ForEachRow(rows, []any{&fr.ID, &fr.Code, &fr.service, &fr.Status, &fr.Verdict, &fr.Pending, &fr.Rejected, &fr.URL, &fr.version,
		&fr.strategies, &fr.first}, func() error {
		x := fr
		x.Strategy = ""
		for _, st := range x.strategies {
			if strategyRank(st) > strategyRank(x.Strategy) {
				x.Strategy = st
			}
		}
		if recipe != nil && x.Strategy != "" && strategyRank(x.Strategy) > strategyRank(recipe.Strategy) {
			x.Worse = true
		}
		// Conta la più avanti; a pari stato la più recente.
		if prev, ok := fixes[x.service]; !ok || fixStatusRank[x.Status] >= fixStatusRank[prev.Status] {
			fixes[x.service] = x
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	// Il monte: chi lo usa e se la versione corretta è rilasciata.
	var up *UpstreamView
	uses := map[string]bool{}
	if c.UpstreamID != nil {
		up = &UpstreamView{ServiceID: *c.UpstreamID, Package: c.UpstreamPackage, Version: c.UpstreamVersion}
		if c.Upstream != nil {
			up.Service = *c.Upstream
		}
		if up.Package == "" {
			up.Package = up.Service
		}
		rows, err := tx.Query(ctx, `select distinct s.service_id::text from
			(select distinct on (service_id) service_id, id from sboms where service_id = any($1::uuid[]) order by service_id, received_at desc) s
			join sbom_components sc on sc.tenant_id = app_tenant() and sc.sbom_id = s.id
			join components co on co.tenant_id = sc.tenant_id and co.id = sc.component_id
			where lower(co.name) = lower($2)`, svcIDs, up.Package)
		if err != nil {
			return nil, nil, err
		}
		dep, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, nil, err
		}
		for _, d := range dep {
			if d != up.ServiceID {
				uses[d] = true
				up.Dependents++
			}
		}
		var rel *time.Time
		if up.Version != "" {
			err = tx.QueryRow(ctx, `select min(at) from (
				select released_at as at from releases where service_id = $1 and lower(version) = lower($2)
				union all select coalesce(released_at, updated_at) from fix_attempts where service_id = $1 and status = 'released' and lower(version) = lower($2)) x`,
				up.ServiceID, up.Version).Scan(&rel)
		} else if f, ok := fixes[up.ServiceID]; ok && f.Status == "released" {
			err = tx.QueryRow(ctx, "select coalesce(released_at, updated_at) from fix_attempts where id = $1", f.ID).Scan(&rel)
		}
		if err != nil {
			return nil, nil, err
		}
		up.Released, up.ReleasedAt = rel != nil, rel
	}
	led, err := ledApps(ctx, tx, actor)
	if err != nil {
		return nil, nil, err
	}
	targets := []CampaignTarget{}
	for _, id := range svcIDs {
		fs := bySvc[id]
		isUp := c.UpstreamID != nil && *c.UpstreamID == id
		if len(fs) == 0 && !isUp {
			continue
		}
		sv := svcs[id]
		t := CampaignTarget{ServiceID: id, Service: sv.name, AppID: sv.appID, AppKey: sv.appKey, App: sv.app, AppOrigin: sv.origin, Team: sv.team, Findings: len(fs),
			Upstream: isUp, UsesUpstream: uses[id]}
		t.CanAct = canSecure(actor) || (canAct(actor) && sv.appID != nil && slices.Contains(led, *sv.appID))
		var active, closed, notAffected, exception int
		for _, f := range fs {
			switch f.stage {
			case "open", "taken", "in_progress", "resolved":
				active++
				if t.FindingID == "" {
					t.FindingID = f.id
				}
				if f.due != nil && (t.DueAt == nil || f.due.Before(*t.DueAt)) {
					d := *f.due
					t.DueAt = &d
					t.FindingID = f.id
				}
			case "closed":
				closed++
			case "exception":
				exception++
			default: // not_affected, false_positive
				notAffected++
			}
		}
		t.Open = active
		if f, ok := fixes[id]; ok {
			x := f.TargetFix
			t.Fix = &x
		}
		switch {
		case active == 0 && closed > 0:
			t.Phase = TargetReleased
		case active == 0 && exception > 0 && notAffected == 0:
			t.Phase = TargetException
		case active == 0 && len(fs) > 0:
			t.Phase = TargetNotAffected
		case t.Fix != nil && t.Fix.Status != "proposed":
			t.Phase = TargetReady
		case t.Fix != nil:
			t.Phase = TargetInProgress
		case up != nil && t.UsesUpstream && !up.Released:
			t.Phase = TargetUpstream
		case isUp && len(fs) == 0 && up != nil && up.Released:
			t.Phase = TargetReleased
		default:
			t.Phase = TargetTodo
		}
		t.State = t.Phase
		switch t.Phase {
		case TargetTodo, TargetInProgress, TargetReady, TargetUpstream:
			if now.After(c.DueAt) || (t.DueAt != nil && now.After(*t.DueAt)) {
				t.State = TargetLate
			}
		}
		targets = append(targets, t)
	}
	sort.SliceStable(targets, func(i, j int) bool {
		a, b := slices.Index(CampaignStates, targets[i].State), slices.Index(CampaignStates, targets[j].State)
		if a != b {
			return a < b
		}
		return strings.ToLower(targets[i].Service) < strings.ToLower(targets[j].Service)
	})
	return targets, up, nil
}

func summarizeTargets(targets []CampaignTarget) CampaignSummary {
	sm := CampaignSummary{Counts: map[string]int{}}
	for _, st := range CampaignStates {
		sm.Counts[st] = 0
	}
	for _, t := range targets {
		sm.Total++
		sm.Counts[t.State]++
		switch t.State {
		case TargetReleased, TargetNotAffected, TargetException:
			sm.Done++
		case TargetLate:
			sm.Late++
		}
		if t.Fix != nil && t.Fix.Worse && t.Phase != TargetReleased {
			sm.Worse++
		}
	}
	if sm.Total > 0 {
		sm.Percent = sm.Done * 100 / sm.Total
		sm.Complete = sm.Done == sm.Total
	}
	return sm
}

func (s *Service) recipeByID(ctx context.Context, tx pgx.Tx, id *string) (*Recipe, error) {
	if id == nil {
		return nil, nil
	}
	r, err := scanRecipe(tx.QueryRow(ctx, "select "+recipeCols+" where r.id::text = $1", *id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

// CampaignFilter filtra l'elenco: Status open (predefinito), closed, all; CVE.
type CampaignFilter struct {
	Page   *HistoryPage
	Status string
	CVE    string
	Limit  int
}

// ListCampaigns elenca le campagne con l'avanzamento; prima quelle aperte, per scadenza.
func (s *Service) ListCampaigns(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl CampaignFilter) ([]CampaignItem, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	cond := []string{"true"}
	args := []any{}
	switch fl.Status {
	case "", "open":
		cond = append(cond, "c.status = 'open'")
	case "closed":
		cond = append(cond, "c.status = 'closed'")
	}
	if cve := strings.ToUpper(strings.TrimSpace(fl.CVE)); cve != "" {
		args = append(args, cve)
		cond = append(cond, "c.cve = $"+strconv.Itoa(len(args)))
	}
	limit := fl.Limit
	if limit < 1 || limit > 200 {
		limit = 100
	}
	where := " where " + strings.Join(cond, " and ")
	if err := fl.Page.count(ctx, tx, "from vuln_campaigns c"+where, args...); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, "select "+campaignCols+where+
		" order by c.status = 'closed', case when c.status = 'open' then c.due_at end, c.closed_at desc nulls last, c.number desc"+fl.Page.window(" limit "+strconv.Itoa(limit)), args...)
	if err != nil {
		return nil, err
	}
	var items []CampaignItem
	var recipes []*string
	for rows.Next() {
		c, r, err := scanCampaign(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, c)
		recipes = append(recipes, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []CampaignItem{}
	for i := range items {
		c := items[i]
		if c.Recipe, err = s.recipeByID(ctx, tx, recipes[i]); err != nil {
			return nil, err
		}
		targets, _, err := s.computeTargets(ctx, tx, actor, &c, c.Recipe)
		if err != nil {
			return nil, err
		}
		c.Summary = summarizeTargets(targets)
		c.Overdue = c.Status == "open" && s.now().After(c.DueAt) && !c.Summary.Complete
		out = append(out, c)
	}
	return out, nil
}

// CampaignDetail legge una campagna (id o CMP-n) con i bersagli.
func (s *Service) CampaignDetail(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*CampaignDetail, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	c, recipe, err := scanCampaign(tx.QueryRow(ctx, "select "+campaignCols+" where c.id::text = $1 or ('CMP-' || c.number) = upper($1)", strings.TrimSpace(ref)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if c.Recipe, err = s.recipeByID(ctx, tx, recipe); err != nil {
		return nil, err
	}
	targets, up, err := s.computeTargets(ctx, tx, actor, &c, c.Recipe)
	if err != nil {
		return nil, err
	}
	c.Summary = summarizeTargets(targets)
	c.Overdue = c.Status == "open" && s.now().After(c.DueAt) && !c.Summary.Complete
	return &CampaignDetail{CampaignItem: c, Targets: targets, UpstreamInfo: up, CanManage: canSecure(actor)}, nil
}

// Il termine di riferimento è indipendente dalla scadenza che sceglie chi apre.
// Anche una proposta già scaduta deve restare tale. Il confronto a 48 ore è
// operativo e non modifica lo SLA, la policy o lo stato della vulnerabilità.
type CampaignReference struct {
	At    time.Time `json:"at"`
	DueAt time.Time `json:"due_at"`
	Rule  string    `json:"rule"`
}

func campaignReference(finds []campaignFinding, now time.Time) CampaignReference {
	var ref CampaignReference
	for _, f := range finds {
		switch f.stage {
		case "open", "taken", "in_progress", "resolved":
		default:
			continue
		}
		if f.due != nil && (ref.Rule == "" || f.due.Before(ref.DueAt) || f.due.Equal(ref.DueAt) && ref.Rule != "sla") {
			ref = CampaignReference{At: f.first, DueAt: *f.due, Rule: "sla"}
		}
		if due := f.first.Add(48 * time.Hour); f.severity == "critical" && (ref.Rule == "" || due.Before(ref.DueAt)) {
			ref = CampaignReference{At: f.first, DueAt: due, Rule: "sample48"}
		}
	}
	if ref.Rule == "" {
		return CampaignReference{At: now, DueAt: now.Add(14 * 24 * time.Hour), Rule: "planning"}
	}
	return ref
}

// OpenCampaign apre una campagna (chi fa sicurezza).
func (s *Service) OpenCampaign(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CampaignInput) (*CampaignDetail, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	cve := strings.ToUpper(strings.TrimSpace(in.CVE))
	pkg := clip(in.Package, 300)
	if cve == "" && pkg == "" {
		return nil, engine.InvalidCode("validation.devsecops.campaign_subject", "cve", "indica la CVE o il pacchetto vulnerabile")
	}
	if cve != "" && !cveRe.MatchString(cve) {
		return nil, engine.InvalidCode("validation.devsecops.vex_cve", "cve", "identificativo non valido (es. CVE-2024-3094 o GHSA-…)")
	}
	title := clip(in.Title, 200)
	if title == "" {
		title = strings.TrimSpace(cve + " " + pkg)
	}
	now := s.now()
	finds, err := loadCampaignFindings(ctx, tx, cve, pkg, now)
	if err != nil {
		return nil, err
	}
	ref := campaignReference(finds, now)
	due := ref.DueAt
	if in.DueAt != nil {
		due = in.DueAt.UTC()
		if due.Before(now.Add(-time.Hour)) || due.After(now.AddDate(1, 0, 1)) {
			return nil, engine.InvalidCode("validation.devsecops.campaign_due", "due_at", "la scadenza va da oggi a un anno")
		}
	}
	open := 0
	for _, f := range finds {
		if f.stage == "open" || f.stage == "taken" || f.stage == "in_progress" || f.stage == "resolved" {
			open++
		}
	}
	if open == 0 {
		return nil, engine.InvalidCode("validation.devsecops.campaign_no_targets", "cve", "nessun servizio ha questa vulnerabilità da correggere: non c'è niente da coordinare")
	}
	owner := strings.TrimSpace(in.Owner)
	if owner == "" {
		owner = actor.MemberID
	} else {
		var ok bool
		if err := tx.QueryRow(ctx, "select exists (select 1 from members where id::text = $1)", owner).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.InvalidValue("owner", "responsabile non valido")
		}
	}
	var recipeID *string
	switch {
	case in.Recipe != nil:
		r, err := s.SaveRecipe(ctx, tx, actor, "", *in.Recipe)
		if err != nil {
			return nil, err
		}
		recipeID = &r.ID
	case strings.TrimSpace(in.RecipeID) != "":
		var id string
		err := tx.QueryRow(ctx, "select id::text from vuln_recipes where id::text = $1 or ('RC-' || number) = upper($1)", strings.TrimSpace(in.RecipeID)).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidValue("recipe_id", "ricetta inesistente")
		}
		if err != nil {
			return nil, err
		}
		recipeID = &id
	}
	var upID *string
	if u := strings.TrimSpace(in.UpstreamService); u != "" {
		si, err := resolveService(ctx, tx, u)
		if errors.Is(err, engine.ErrNotFound) {
			return nil, engine.InvalidCode("validation.devsecops.campaign_upstream", "upstream_service", "servizio a monte inesistente")
		}
		if err != nil {
			return nil, err
		}
		upID = &si.ID
	}
	if err := lock(ctx, tx, "dso/campaign-number"); err != nil {
		return nil, err
	}
	id := db.NewID()
	var number int
	if err := tx.QueryRow(ctx, `insert into vuln_campaigns (tenant_id, id, number, title, cve, package, recipe_id, due_at, initial_due_at, reference_at, reference_due_at, reference_rule, owner_id, upstream_service_id,
		upstream_package, upstream_version, created_by, created_at)
		values (app_tenant(), $1, (select coalesce(max(number), 0) + 1 from vuln_campaigns), $2, $3, $4, $5, $6, $6, $13, $14, $15, $7, $8, $9, $10, $11, $12) returning number`,
		id, title, cve, pkg, recipeID, due, sqlval.NullableTrim(owner), upID, clip(in.UpstreamPackage, 300), clip(in.UpstreamVersion, 120), sqlval.NullableTrim(actor.MemberID), now, ref.At, ref.DueAt, ref.Rule).
		Scan(&number); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
		select app_tenant(), f.id, $1, $2::uuid, 'campaign', f.stage, f.stage, $3 from findings f
		where f.id = any($4::uuid[]) and f.stage in ('open','taken','in_progress','resolved')`,
		now, sqlval.NullableTrim(actor.MemberID), fmt.Sprintf("CMP-%d: entra nella campagna «%s»", number, title), findingIDs(finds)); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.campaign_open", "vuln_campaign", id, map[string]any{"number": number, "title": title, "cve": cve,
		"package": pkg, "due_at": due, "targets": open, "upstream": upID != nil}); err != nil {
		return nil, err
	}
	return s.CampaignDetail(ctx, tx, actor, id)
}

func findingIDs(fs []campaignFinding) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.id)
	}
	return out
}

// CloseCampaign chiude una campagna. Se non tutti i bersagli sono chiusi o esclusi serve una nota.
func (s *Service) CloseCampaign(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*CampaignDetail, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	d, err := s.CampaignDetail(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if d.Status == "closed" {
		return nil, engine.InvalidCode("validation.devsecops.campaign_closed", "id", "la campagna è già chiusa")
	}
	note = clip(note, 2000)
	if !d.Summary.Complete && note == "" {
		return nil, engine.InvalidParams("validation.devsecops.campaign_close_note", "note", map[string]any{"count": d.Summary.Total - d.Summary.Done},
			"%d bersagli non sono ancora chiusi: spiega perché chiudi lo stesso", d.Summary.Total-d.Summary.Done)
	}
	if _, err := tx.Exec(ctx, "update vuln_campaigns set status = 'closed', closed_at = $2, closed_by = $3, close_note = $4 where id = $1",
		d.ID, s.now(), sqlval.NullableTrim(actor.MemberID), note); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.campaign_close", "vuln_campaign", d.ID, map[string]any{"number": d.Number, "complete": d.Summary.Complete,
		"done": d.Summary.Done, "total": d.Summary.Total, "note": note}); err != nil {
		return nil, err
	}
	return s.CampaignDetail(ctx, tx, actor, d.ID)
}

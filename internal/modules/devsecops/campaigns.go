package devsecops

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/remedysql"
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

func recipeFromRow(r remedysql.RecipeByIDRow) Recipe {
	return Recipe{ID: r.ID, Number: int(r.Number), Code: fmt.Sprintf("RC-%d", r.Number), Package: r.Package, SafeVersion: r.SafeVersion, Strategy: r.Strategy,
		Parent: r.Parent, Notes: r.Notes, UpdatedBy: r.UpdatedByName, UpdatedAt: r.UpdatedAt, Campaigns: int(r.Campaigns)}
}

// ListRecipes elenca le ricette; pkg filtra per pacchetto (le ricette di quel pacchetto prima).
func (s *Service) ListRecipes(ctx context.Context, tx pgx.Tx, actor engine.Actor, pkg string) ([]Recipe, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := remedysql.New(tx).ListRecipes(ctx, strings.TrimSpace(pkg))
	if err != nil {
		return nil, err
	}
	out := make([]Recipe, 0, len(rows))
	for _, r := range rows {
		out = append(out, recipeFromRow(remedysql.RecipeByIDRow(r)))
	}
	return out, nil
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
		if err := remedysql.New(tx).InsertRecipe(ctx, remedysql.InsertRecipeParams{ID: id, Package: in.Package, SafeVersion: in.SafeVersion,
			Strategy: in.Strategy, Parent: in.Parent, Notes: in.Notes, ActorID: sqlval.OptionalString(actor.MemberID), At: now}); err != nil {
			return nil, err
		}
	} else {
		n, err := remedysql.New(tx).UpdateRecipe(ctx, remedysql.UpdateRecipeParams{Ref: id, Package: in.Package, SafeVersion: in.SafeVersion,
			Strategy: in.Strategy, Parent: in.Parent, Notes: in.Notes, ActorID: sqlval.OptionalString(actor.MemberID), At: now})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, engine.ErrNotFound
		}
	}
	row, err := remedysql.New(tx).RecipeByRef(ctx, id)
	if err != nil {
		return nil, err
	}
	r := recipeFromRow(remedysql.RecipeByIDRow(row))
	if err := remedyAudit(ctx, tx, actor, "devsecops.recipe_save", "vuln_recipe", r.ID, recipeSaveAudit{Number: r.Number, Package: r.Package,
		Strategy: r.Strategy, SafeVersion: r.SafeVersion, Parent: r.Parent}); err != nil {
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

func campaignFromRow(r remedysql.CampaignByRefRow) (CampaignItem, *string) {
	return CampaignItem{ID: r.ID, Number: int(r.Number), Code: fmt.Sprintf("CMP-%d", r.Number), Title: r.Title, CVE: r.Cve, Package: r.Package, DueAt: r.DueAt,
		InitialDueAt: r.InitialDueAt, ReferenceAt: r.ReferenceAt, ReferenceDueAt: r.ReferenceDueAt, ReferenceRule: r.ReferenceRule, OwnerID: r.OwnerID, Owner: r.OwnerName,
		Status: r.Status, CreatedBy: r.CreatedByName, CreatedAt: r.CreatedAt, ClosedAt: r.ClosedAt, ClosedBy: r.ClosedByName, CloseNote: r.CloseNote,
		UpstreamID: r.UpstreamServiceID, Upstream: r.UpstreamName, UpstreamPackage: r.UpstreamPackage, UpstreamVersion: r.UpstreamVersion}, r.RecipeID
}

// I finding della campagna, dal più grave. Contano quelli ancora aperti o esclusi, e quelli chiusi da un
// mese prima dell'apertura in poi (chi ha già corretto conta).
type campaignFinding struct {
	id, service, stage, severity, pkg string
	first                             time.Time
	due                               *time.Time
}

func loadCampaignFindings(ctx context.Context, tx pgx.Tx, cve, pkg string, since time.Time) ([]campaignFinding, error) {
	rows, err := remedysql.New(tx).CampaignFindings(ctx, remedysql.CampaignFindingsParams{Cve: cve, Package: pkg, Since: since})
	if err != nil {
		return nil, err
	}
	out := make([]campaignFinding, 0, len(rows))
	for _, r := range rows {
		out = append(out, campaignFinding{id: r.ID, service: r.ServiceID, stage: r.Stage, severity: r.Severity, pkg: r.Package, first: r.FirstSeen, due: r.DueAt})
	}
	return out, nil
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
	svcs, err := loadCampaignServices(ctx, tx, svcIDs)
	if err != nil {
		return nil, nil, err
	}
	fixRows, err := loadCampaignFixes(ctx, tx, svcIDs, findIDs, c.CVE)
	if err != nil {
		return nil, nil, err
	}
	fixes := map[string]campaignFixRow{}
	for _, x := range fixRows {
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
	}
	up, uses, err := loadCampaignUpstream(ctx, tx, c, svcIDs, fixes)
	if err != nil {
		return nil, nil, err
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
	row, err := remedysql.New(tx).RecipeByID(ctx, *id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r := recipeFromRow(row)
	return &r, nil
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
	status := ""
	switch fl.Status {
	case "", "open":
		status = "open"
	case "closed":
		status = "closed"
	}
	cve := strings.ToUpper(strings.TrimSpace(fl.CVE))
	limit := int64(fl.Limit)
	if fl.Limit < 1 || fl.Limit > 200 {
		limit = 100
	}
	q := remedysql.New(tx)
	offset := int64(0)
	if fl.Page != nil {
		total, err := q.CountCampaigns(ctx, remedysql.CountCampaignsParams{Status: status, Cve: cve})
		if err != nil {
			return nil, err
		}
		fl.Page.Total = int(total)
		// window porta limite e posizione della pagina entro i valori ammessi.
		fl.Page.window("")
		limit, offset = int64(fl.Page.Limit), int64(fl.Page.Offset)
	}
	rows, err := q.ListCampaigns(ctx, remedysql.ListCampaignsParams{Status: status, Cve: cve, RowLimit: limit, RowOffset: offset})
	if err != nil {
		return nil, err
	}
	var items []CampaignItem
	var recipes []*string
	for _, r := range rows {
		c, recipe := campaignFromRow(remedysql.CampaignByRefRow(r))
		items = append(items, c)
		recipes = append(recipes, recipe)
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
	row, err := remedysql.New(tx).CampaignByRef(ctx, strings.TrimSpace(ref))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c, recipe := campaignFromRow(row)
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
		ok, err := remedysql.New(tx).MemberExists(ctx, owner)
		if err != nil {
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
		id, err := remedysql.New(tx).RecipeExists(ctx, strings.TrimSpace(in.RecipeID))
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
	number, err := remedysql.New(tx).InsertCampaign(ctx, remedysql.InsertCampaignParams{ID: id, Title: title, Cve: cve, Package: pkg, RecipeID: recipeID, DueAt: due,
		ReferenceAt: &ref.At, ReferenceDueAt: &ref.DueAt, ReferenceRule: &ref.Rule, OwnerID: sqlval.OptionalString(owner), UpstreamServiceID: upID,
		UpstreamPackage: clip(in.UpstreamPackage, 300), UpstreamVersion: clip(in.UpstreamVersion, 120), CreatedBy: sqlval.OptionalString(actor.MemberID), CreatedAt: now})
	if err != nil {
		return nil, err
	}
	if err := remedysql.New(tx).InsertCampaignEvents(ctx, remedysql.InsertCampaignEventsParams{At: now, ActorID: sqlval.OptionalString(actor.MemberID),
		Note: fmt.Sprintf("CMP-%d: entra nella campagna «%s»", number, title), FindingIds: findingIDs(finds)}); err != nil {
		return nil, err
	}
	if err := remedyAudit(ctx, tx, actor, "devsecops.campaign_open", "vuln_campaign", id, campaignOpenAudit{Number: number, Title: title, CVE: cve,
		Package: pkg, DueAt: due, Targets: open, Upstream: upID != nil}); err != nil {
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
		return nil, engine.InvalidParam("validation.devsecops.campaign_close_note", "note", "count", d.Summary.Total-d.Summary.Done,
			"%d bersagli non sono ancora chiusi: spiega perché chiudi lo stesso", d.Summary.Total-d.Summary.Done)
	}
	closedAt := s.now()
	if err := remedysql.New(tx).CloseCampaign(ctx, remedysql.CloseCampaignParams{ID: d.ID, At: &closedAt, ActorID: sqlval.OptionalString(actor.MemberID), Note: note}); err != nil {
		return nil, err
	}
	if err := remedyAudit(ctx, tx, actor, "devsecops.campaign_close", "vuln_campaign", d.ID, campaignCloseAudit{Number: d.Number, Complete: d.Summary.Complete,
		Done: d.Summary.Done, Total: d.Summary.Total, Note: note}); err != nil {
		return nil, err
	}
	return s.CampaignDetail(ctx, tx, actor, d.ID)
}

// campaignSvcRow è un servizio colpito da una campagna con la sua applicazione e il suo team.
type campaignSvcRow struct {
	name                     string
	appID, appKey, app, team *string
	origin                   string
}

// campaignFixRow è una correzione dei servizi che toccano la campagna, con le strade delle librerie mosse.
type campaignFixRow struct {
	TargetFix
	service    string
	version    string
	strategies []string
	first      time.Time
}

func loadCampaignServices(ctx context.Context, tx pgx.Tx, svcIDs []string) (map[string]campaignSvcRow, error) {
	rows, err := remedysql.New(tx).CampaignServices(ctx, svcIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]campaignSvcRow, len(rows))
	for _, r := range rows {
		out[r.ID] = campaignSvcRow{name: r.Name, appID: r.ApplicationElementID, appKey: r.ApplicationRef, app: r.ApplicationTitle, team: r.TeamName, origin: r.Origin}
	}
	return out, nil
}

// loadCampaignFixes legge le correzioni che dichiarano uno dei finding della campagna o la sua CVE, nell'ordine di arrivo.
func loadCampaignFixes(ctx context.Context, tx pgx.Tx, svcIDs, findIDs []string, cve string) ([]campaignFixRow, error) {
	rows, err := remedysql.New(tx).CampaignFixes(ctx, remedysql.CampaignFixesParams{ServiceIds: svcIDs, FindingIds: findIDs, Cve: cve})
	if err != nil {
		return nil, err
	}
	out := make([]campaignFixRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, campaignFixRow{
			TargetFix: TargetFix{ID: r.ID, Code: r.Code, Status: r.Status, Verdict: r.Verdict, Pending: r.Pending != nil && *r.Pending, Rejected: r.Rejected, URL: r.Url},
			service:   r.ServiceID, version: r.Version, strategies: r.Strategies, first: r.FirstAt})
	}
	return out, nil
}

// loadCampaignUpstream calcola il monte: chi lo usa (escluso il monte stesso) e se la versione corretta è rilasciata.
func loadCampaignUpstream(ctx context.Context, tx pgx.Tx, c *CampaignItem, svcIDs []string, fixes map[string]campaignFixRow) (*UpstreamView, map[string]bool, error) {
	uses := map[string]bool{}
	if c.UpstreamID == nil {
		return nil, uses, nil
	}
	q := remedysql.New(tx)
	up := &UpstreamView{ServiceID: *c.UpstreamID, Package: c.UpstreamPackage, Version: c.UpstreamVersion}
	if c.Upstream != nil {
		up.Service = *c.Upstream
	}
	if up.Package == "" {
		up.Package = up.Service
	}
	dep, err := q.UpstreamUsers(ctx, remedysql.UpstreamUsersParams{ServiceIds: svcIDs, Package: up.Package})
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
		rel, err = q.UpstreamReleaseAt(ctx, remedysql.UpstreamReleaseAtParams{ServiceID: up.ServiceID, Version: up.Version})
	} else if f, ok := fixes[up.ServiceID]; ok && f.Status == "released" {
		var at time.Time
		if at, err = q.FixReleasedAt(ctx, f.ID); err == nil {
			rel = &at
		}
	}
	if err != nil {
		return nil, nil, err
	}
	up.Released, up.ReleasedAt = rel != nil, rel
	return up, uses, nil
}

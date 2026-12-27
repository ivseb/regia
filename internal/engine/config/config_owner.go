package config

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/controlsql"
	"regia/internal/platform/sqlval"
)

// Responsabili della configurazione (docs/development/config-owners.md).
//
// Chi non è amministratore può configurare una parte di Regia se ha un incarico di gestore sull'area o
// sull'oggetto: è un incarico come gli altri (ruoli «Gestore …», role_assignments; la vista
// config_assignments li elenca) e lo tiene una persona, un gruppo o un'unità. CanConfigure è
// l'unico punto in cui si decide; i moduli la chiamano al posto dei controlli «ha il permesso X».
// I permessi d'area (process.admin, requirements.admin...) continuano a valere su tutto.

// Aree della configurazione.
const (
	AreaProcesses    = "processes"
	AreaReviews      = "reviews"
	AreaRequirements = "requirements"
	AreaDevsecops    = "devsecops"
	AreaApprovals    = "approvals"
	AreaPortal       = "portal"
	AreaGovernance   = "governance"
	// AreaOrganization: organigramma e calendario aziendale (area intera, nessun oggetto).
	AreaOrganization = "organization"
	// Aree intere (migrazione 0185): conformità, rischi,
	// continuità e documenti. Le prime tre valgono il permesso del modulo (grc.admin,
	// risk.admin, continuity.admin, internal/platform/auth/config_owners.go); i documenti
	// danno i modelli di pagina di tutti gli spazi.
	AreaCompliance = "compliance"
	AreaRisks      = "risks"
	AreaContinuity = "continuity"
	AreaDocuments  = "documents"
)

// Tipi di oggetto delegabili.
const (
	KindProcess        = "process"
	KindReviewTemplate = "review_template"
	KindReviewType     = "review_type"
	KindReqCatalog     = "requirements_catalog"
	KindApprovalPolicy = "approval_policy"
	KindPortalEntry    = "portal_entry"
	KindGovernanceBody = "governance_body"
)

const (
	// PermTenantAdminKey è il permesso di chi amministra l'organizzazione.
	PermTenantAdminKey  = "tenant.admin"
	permRequirementsKey = "requirements.admin"
	permDevsecopsKey    = "devsecops.admin"
	// PermPortfolioKey è il permesso di chi amministra il portafoglio.
	PermPortfolioKey  = "portfolio.admin"
	permGRCAdminKey   = "grc.admin"
	permRiskAdminKey  = "risk.admin"
	permContinuityKey = "continuity.admin"
)

// AreaKinds: tipi di oggetto che ogni area ammette (DevSecOps: solo l'area intera).
var AreaKinds = map[string][]string{
	AreaProcesses:    {KindProcess},
	AreaReviews:      {KindReviewTemplate, KindReviewType},
	AreaRequirements: {KindReqCatalog},
	AreaDevsecops:    {},
	AreaApprovals:    {KindApprovalPolicy},
	AreaPortal:       {KindPortalEntry},
	AreaGovernance:   {KindGovernanceBody},
	AreaOrganization: {},
	AreaCompliance:   {},
	AreaRisks:        {},
	AreaContinuity:   {},
	AreaDocuments:    {},
}

// AreaOrder: l'ordine in cui le aree si mostrano.
var AreaOrder = []string{AreaProcesses, AreaReviews, AreaRequirements, AreaDevsecops, AreaApprovals, AreaPortal, AreaGovernance, AreaOrganization,
	AreaCompliance, AreaRisks, AreaContinuity, AreaDocuments}

// areaPerm è il permesso globale che dà la configurazione di tutta l'area. Le approvazioni
// non ne hanno uno solo (dipende dall'iter: approval.AdminPerm): le gestisce il loro pacchetto. L'organizzazione non
// ne ha nessuno: la struttura dell'azienda la cambia chi amministra o chi ne riceve l'incarico, non chi tiene i budget.
var areaPerm = map[string]string{
	AreaProcesses:    PermProcessAdmin,
	AreaReviews:      PermProcessAdmin,
	AreaRequirements: permRequirementsKey,
	AreaDevsecops:    permDevsecopsKey,
	AreaPortal:       PermPortfolioKey,
	AreaGovernance:   PermPortfolioKey,
	AreaCompliance:   permGRCAdminKey,
	AreaRisks:        permRiskAdminKey,
	AreaContinuity:   permContinuityKey,
}

// ConfigRef è un'area (Kind e Key vuoti) o un oggetto di un'area.
type ConfigRef struct {
	Area string `json:"area"`
	Kind string `json:"kind"`
	Key  string `json:"key"`
}

// ConfigScope è ciò che un attore può configurare, letto una volta per richiesta: così gli
// elenchi marcano can_edit oggetto per oggetto senza una query ciascuno.
type ConfigScope struct {
	actor core.Actor
	owned []ConfigRef
	// Responsabile di team valutatore: team, tipi e modelli che ne dipendono (implicito).
	leadTeams, leadTypes, leadTemplates map[string]bool
}

// LoadConfigScope legge le deleghe dell'attore: gli incarichi di gestore tenuti di persona, per gruppo o per unità.
func LoadConfigScope(ctx context.Context, tx pgx.Tx, a core.Actor) (*ConfigScope, error) {
	c := &ConfigScope{actor: a, leadTeams: map[string]bool{}, leadTypes: map[string]bool{}, leadTemplates: map[string]bool{}}
	if !IsUUID(a.MemberID) || a.Has(PermTenantAdminKey) {
		return c, nil
	}
	q := controlsql.New(tx)
	held, err := q.ConfigAssignmentsHeld(ctx, a.MemberID)
	if err != nil {
		return nil, err
	}
	for _, h := range held {
		c.owned = append(c.owned, ConfigRef{Area: sqlval.Deref(h.Area), Kind: sqlval.Deref(h.Kind), Key: sqlval.Deref(h.Key)})
	}
	// Il responsabile di un team valutatore lo è, in modo implicito, dei suoi tipi e dei
	// modelli che solo i suoi team usano.
	teams, err := q.LeadReviewTeams(ctx, a.MemberID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, t := range teams {
		ids = append(ids, t.ID)
		c.leadTeams[t.Code], c.leadTeams[t.ID] = true, true
	}
	if len(ids) == 0 {
		return c, nil
	}
	types, err := q.ReviewTypeKeysOfUnits(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, k := range types {
		c.leadTypes[k] = true
	}
	// Un modello usato anche da un team di un altro responsabile non è del solo team: serve
	// essere responsabile di tutti i team che lo usano.
	tpls, err := q.ReviewTemplateKeysOfUnits(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, k := range tpls {
		c.leadTemplates[k] = true
	}
	return c, nil
}

// admin: tenant.admin e «*» possono tutto.
func (c *ConfigScope) admin() bool { return c.actor.Has(PermTenantAdminKey) }

// Global: l'attore ha il permesso che copre tutta l'area (o è amministratore).
func (c *ConfigScope) Global(area string) bool {
	if c.admin() {
		return true
	}
	p := areaPerm[area]
	return p != "" && c.actor.Has(p)
}

// OwnsArea: responsabile dell'area intera.
func (c *ConfigScope) OwnsArea(area string) bool {
	return slices.ContainsFunc(c.owned, func(r ConfigRef) bool { return r.Area == area && r.Kind == "" })
}

// Owns: responsabile (per delega o implicito) dell'area o dell'oggetto, senza contare i
// permessi globali. Serve alle aree dove il permesso dipende dall'oggetto (le approvazioni).
func (c *ConfigScope) Owns(area, kind, key string) bool {
	if c.OwnsArea(area) {
		return true
	}
	if kind == "" || key == "" {
		return false
	}
	if slices.Contains(c.owned, ConfigRef{Area: area, Kind: kind, Key: key}) {
		return true
	}
	if area == AreaReviews {
		switch kind {
		case KindReviewType:
			return c.leadTypes[key]
		case KindReviewTemplate:
			return c.leadTemplates[key]
		}
	}
	return false
}

// Can: l'attore configura quell'area (kind e key vuoti) o quell'oggetto.
func (c *ConfigScope) Can(area, kind, key string) bool {
	return c.Global(area) || c.Owns(area, kind, key)
}

// HasAny: l'attore ha almeno una delega nell'area (o la gestisce tutta). Chi ne ha una vede
// l'elenco degli oggetti dell'area, anche se può modificarne solo alcuni.
func (c *ConfigScope) HasAny(area string) bool {
	if c.Global(area) {
		return true
	}
	if slices.ContainsFunc(c.owned, func(r ConfigRef) bool { return r.Area == area }) {
		return true
	}
	return area == AreaReviews && len(c.leadTeams) > 0
}

// OwnsTeam: responsabile del team valutatore (chiave o id).
func (c *ConfigScope) OwnsTeam(ref string) bool { return c.leadTeams[ref] }

// Owned: le deleghe esplicite dell'attore.
func (c *ConfigScope) Owned() []ConfigRef { return c.owned }

// CanConfigure è la funzione unica: l'attore configura l'area (kind e key vuoti) o l'oggetto?
func CanConfigure(ctx context.Context, tx pgx.Tx, a core.Actor, area, kind, key string) (bool, error) {
	if a.Has(PermTenantAdminKey) {
		return true, nil
	}
	if p := areaPerm[area]; p != "" && a.Has(p) {
		return true, nil
	}
	c, err := LoadConfigScope(ctx, tx, a)
	if err != nil {
		return false, err
	}
	return c.Can(area, kind, key), nil
}

// RequireConfigure è CanConfigure che restituisce ErrForbidden.
func RequireConfigure(ctx context.Context, tx pgx.Tx, a core.Actor, area, kind, key string) error {
	ok, err := CanConfigure(ctx, tx, a, area, kind, key)
	if err != nil {
		return err
	}
	if !ok {
		return core.ErrForbidden
	}
	return nil
}

// RequireAnyConfigure: almeno una delega nell'area (per gli elenchi).
func RequireAnyConfigure(ctx context.Context, tx pgx.Tx, a core.Actor, area string) (*ConfigScope, error) {
	c, err := LoadConfigScope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	if !c.HasAny(area) {
		return nil, core.ErrForbidden
	}
	return c, nil
}

// RequireAnyConfigureArea è RequireAnyConfigure per chi non serve lo scope.
func RequireAnyConfigureArea(ctx context.Context, tx pgx.Tx, a core.Actor, area string) error {
	_, err := RequireAnyConfigure(ctx, tx, a, area)
	return err
}

// ---------------------------------------------------------------------------
// Assegnazioni

// ConfigOwner è un incarico di gestore della configurazione con i nomi da mostrare.
type ConfigOwner struct {
	ID         string  `json:"id"`
	Area       string  `json:"area"`
	Kind       string  `json:"kind"`
	Key        string  `json:"key"`
	ObjectName string  `json:"object_name"`
	GroupID    *string `json:"group_id"`
	Group      *string `json:"group"`
	MemberID   *string `json:"member_id"`
	Member     *string `json:"member"`
	// HolderUnitID e Unit: il titolare è un'unità (gli altri due titolari sono GroupID e MemberID).
	HolderUnitID *string   `json:"holder_unit_id"`
	Unit         *string   `json:"unit"`
	People       int       `json:"people"`
	Note         *string   `json:"note"`
	CreatedAt    time.Time `json:"created_at"`
	CreatedBy    *string   `json:"created_by"`
	// Implicit: responsabile di un team valutatore (non è un incarico).
	Implicit bool `json:"implicit,omitempty"`
}

// ConfigOwnerFilter restringe l'elenco.
type ConfigOwnerFilter struct{ Area, Kind, Key string }

// ListConfigOwners elenca le assegnazioni, con il nome dell'oggetto, e ci aggiunge i
// responsabili impliciti dei team valutatori quando l'elenco riguarda i modelli o i tipi.
func ListConfigOwners(ctx context.Context, tx pgx.Tx, f ConfigOwnerFilter) ([]ConfigOwner, error) {
	rows, err := controlsql.New(tx).ListConfigOwners(ctx, controlsql.ListConfigOwnersParams{Area: f.Area, Kind: f.Kind, Key: f.Key})
	if err != nil {
		return nil, err
	}
	out := make([]ConfigOwner, len(rows))
	for i, r := range rows {
		out[i] = configOwnerFromRow(r)
	}
	names := map[string]string{}
	for i := range out {
		k := out[i].Kind + "|" + out[i].Key
		n, ok := names[k]
		if !ok {
			n = ConfigObjectName(ctx, tx, out[i].Kind, out[i].Key)
			names[k] = n
		}
		out[i].ObjectName = n
	}
	if f.Area == "" || f.Area == AreaReviews {
		imp, err := implicitLeads(ctx, tx, f)
		if err != nil {
			return nil, err
		}
		out = append(out, imp...)
	}
	if out == nil {
		out = []ConfigOwner{}
	}
	return out, nil
}

// implicitLeads: i responsabili dei team valutatori come responsabili dei loro tipi e modelli.
func implicitLeads(ctx context.Context, tx pgx.Tx, f ConfigOwnerFilter) ([]ConfigOwner, error) {
	if f.Kind != "" && f.Kind != KindReviewType && f.Kind != KindReviewTemplate {
		return nil, nil
	}
	rows, err := controlsql.New(tx).ImplicitReviewLeads(ctx)
	if err != nil {
		return nil, err
	}
	var out []ConfigOwner
	seen := map[string]bool{}
	for _, r := range rows {
		kind, key, name, mid, mname := r.Kind, r.Key, r.Name, r.ManagerID, r.ManagerName
		if (f.Kind != "" && f.Kind != kind) || (f.Key != "" && f.Key != key) || seen[kind+"|"+key+"|"+mid] {
			continue
		}
		seen[kind+"|"+key+"|"+mid] = true
		out = append(out, ConfigOwner{Area: AreaReviews, Kind: kind, Key: key, ObjectName: name, MemberID: &mid, Member: &mname, People: 1, Implicit: true})
	}
	return out, nil
}

// ConfigObjectName dà il nome leggibile di un oggetto (la chiave se non lo trova).
func ConfigObjectName(ctx context.Context, tx pgx.Tx, kind, key string) string {
	if kind == "" {
		return ""
	}
	q := controlsql.New(tx)
	var name string
	var err error
	switch kind {
	case KindProcess:
		name, err = q.ConfigProcessLabel(ctx, key)
	case KindReviewTemplate:
		name, err = q.ConfigReviewTemplateLabel(ctx, key)
	case KindReviewType:
		name, err = q.ConfigReviewTypeLabel(ctx, key)
	case KindReqCatalog:
		name, err = q.ConfigCatalogLabel(ctx, key)
	case KindApprovalPolicy:
		name, err = q.ConfigApprovalPolicyLabel(ctx, key)
	case KindPortalEntry:
		name, err = q.ConfigPortalEntryLabel(ctx, key)
	case KindGovernanceBody:
		name, err = q.ConfigGovernanceBodyLabel(ctx, key)
	default:
		return key
	}
	if err != nil || name == "" {
		return key
	}
	return name
}

// ConfigObject è un oggetto a cui si può assegnare un responsabile.
type ConfigObject struct {
	Area string `json:"area"`
	Kind string `json:"kind"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ConfigObjects elenca gli oggetti assegnabili di un'area (vuota = tutte).
func ConfigObjects(ctx context.Context, tx pgx.Tx, area string) ([]ConfigObject, error) {
	q := controlsql.New(tx)
	qs := []struct {
		area string
		load func() ([]ConfigObject, error)
	}{
		{AreaProcesses, func() ([]ConfigObject, error) {
			r, err := q.ConfigProcessObjects(ctx)
			return configObjectsOf(AreaProcesses, KindProcess, r, err)
		}},
		{AreaReviews, func() ([]ConfigObject, error) {
			r, err := q.ConfigReviewTemplateObjects(ctx)
			return configObjectsOf(AreaReviews, KindReviewTemplate, r, err)
		}},
		{AreaReviews, func() ([]ConfigObject, error) {
			r, err := q.ConfigReviewTypeObjects(ctx)
			return configObjectsOf(AreaReviews, KindReviewType, r, err)
		}},
		{AreaRequirements, func() ([]ConfigObject, error) {
			r, err := q.ConfigCatalogObjects(ctx)
			return configObjectsOf(AreaRequirements, KindReqCatalog, r, err)
		}},
		{AreaApprovals, func() ([]ConfigObject, error) {
			r, err := q.ConfigApprovalPolicyObjects(ctx)
			return configObjectsOf(AreaApprovals, KindApprovalPolicy, r, err)
		}},
		{AreaPortal, func() ([]ConfigObject, error) {
			r, err := q.ConfigPortalEntryObjects(ctx)
			return configObjectsOf(AreaPortal, KindPortalEntry, r, err)
		}},
		{AreaGovernance, func() ([]ConfigObject, error) {
			r, err := q.ConfigGovernanceBodyObjects(ctx)
			return configObjectsOf(AreaGovernance, KindGovernanceBody, r, err)
		}},
	}
	out := []ConfigObject{}
	for _, x := range qs {
		if area != "" && area != x.area {
			continue
		}
		objs, err := x.load()
		if err != nil {
			return nil, err
		}
		out = append(out, objs...)
	}
	return out, nil
}

// ConfigMine è ciò che la persona gestisce: per area, se tutta o solo alcuni oggetti.
type ConfigMine struct {
	// Admin: gestisce tutto (amministratore).
	Admin bool             `json:"admin"`
	Areas []ConfigMineArea `json:"areas"`
}

// ConfigMineArea: All = tutta l'area (permesso d'area o delega sull'area); Objects = le singole deleghe.
type ConfigMineArea struct {
	Area    string         `json:"area"`
	All     bool           `json:"all"`
	Objects []ConfigObject `json:"objects"`
}

// ConfigOf dice cosa l'attore gestisce: serve a «Le mie aree» e al menu di configurazione.
func ConfigOf(ctx context.Context, tx pgx.Tx, a core.Actor) (*ConfigMine, error) {
	c, err := LoadConfigScope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	out := &ConfigMine{Admin: c.admin(), Areas: []ConfigMineArea{}}
	for _, area := range AreaOrder {
		if !c.HasAny(area) {
			continue
		}
		x := ConfigMineArea{Area: area, All: c.Global(area) || c.OwnsArea(area), Objects: []ConfigObject{}}
		if !x.All {
			seen := map[ConfigRef]bool{}
			add := func(kind, key string) {
				r := ConfigRef{Area: area, Kind: kind, Key: key}
				if !seen[r] {
					seen[r] = true
					x.Objects = append(x.Objects, ConfigObject{Area: area, Kind: kind, Key: key, Name: ConfigObjectName(ctx, tx, kind, key)})
				}
			}
			for _, r := range c.owned {
				if r.Area == area {
					add(r.Kind, r.Key)
				}
			}
			if area == AreaReviews {
				for k := range c.leadTypes {
					add(KindReviewType, k)
				}
				for k := range c.leadTemplates {
					add(KindReviewTemplate, k)
				}
			}
			slices.SortFunc(x.Objects, func(p, q ConfigObject) int {
				if c := strings.Compare(strings.ToLower(p.Name), strings.ToLower(q.Name)); c != 0 {
					return c
				}
				return strings.Compare(p.Key, q.Key)
			})
		}
		out.Areas = append(out.Areas, x)
	}
	return out, nil
}

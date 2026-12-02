package engine

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// Responsabili della configurazione (docs/sviluppo/responsabili-configurazione.md).
//
// Chi non è amministratore può configurare una parte di Regia se è responsabile dell'area o
// dell'oggetto: la tabella config_owners dice chi (una persona o un gruppo). CanConfigure è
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
	// AreaOrganization: il calendario aziendale (area intera, nessun oggetto).
	AreaOrganization = "organization"
	// Aree intere della verifica di usabilità (F23, migrazione 0185): conformità, rischi,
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
	permTenantAdminKey  = "tenant.admin"
	permRequirementsKey = "requirements.admin"
	permDevsecopsKey    = "devsecops.admin"
	permPortfolioKey    = "portfolio.admin"
	permFinanceWriteKey = "finance.write"
	permGRCAdminKey     = "grc.admin"
	permRiskAdminKey    = "risk.admin"
	permContinuityKey   = "continuity.admin"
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
// non ne hanno uno solo (dipende dall'iter: approval.AdminPerm): le gestisce il loro pacchetto.
var areaPerm = map[string]string{
	AreaProcesses:    PermProcessAdmin,
	AreaReviews:      PermProcessAdmin,
	AreaRequirements: permRequirementsKey,
	AreaDevsecops:    permDevsecopsKey,
	AreaPortal:       permPortfolioKey,
	AreaGovernance:   permPortfolioKey,
	AreaOrganization: permFinanceWriteKey,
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
	actor Actor
	owned []ConfigRef
	// Responsabile di team valutatore: team, tipi e modelli che ne dipendono (implicito).
	leadTeams, leadTypes, leadTemplates map[string]bool
}

// LoadConfigScope legge le deleghe dell'attore: le sue e quelle dei suoi gruppi.
func LoadConfigScope(ctx context.Context, tx pgx.Tx, a Actor) (*ConfigScope, error) {
	c := &ConfigScope{actor: a, leadTeams: map[string]bool{}, leadTypes: map[string]bool{}, leadTemplates: map[string]bool{}}
	if !IsUUID(a.MemberID) || a.Has(permTenantAdminKey) {
		return c, nil
	}
	rows, err := tx.Query(ctx, `select area, kind, key from config_owners
		where member_id = $1::uuid or group_id in (select member_groups($1::uuid))`, a.MemberID)
	if err != nil {
		return nil, err
	}
	c.owned, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ConfigRef])
	if err != nil {
		return nil, err
	}
	// Il responsabile di un team valutatore lo è, in modo implicito, dei suoi tipi e dei
	// modelli che solo i suoi team usano.
	trows, err := tx.Query(ctx, `select id::text, key from review_teams where lead_id = $1::uuid and not archived`, a.MemberID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for trows.Next() {
		var id, key string
		if err := trows.Scan(&id, &key); err != nil {
			trows.Close()
			return nil, err
		}
		ids = append(ids, id)
		c.leadTeams[key], c.leadTeams[id] = true, true
	}
	trows.Close()
	if err := trows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return c, nil
	}
	yrows, err := tx.Query(ctx, `select key from review_types where team_id::text = any($1)`, ids)
	if err != nil {
		return nil, err
	}
	types, err := pgx.CollectRows(yrows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, k := range types {
		c.leadTypes[k] = true
	}
	// Un modello usato anche da un team di un altro responsabile non è del solo team: serve
	// essere responsabile di tutti i team che lo usano.
	mrows, err := tx.Query(ctx, `select template_key from review_types group by template_key
		having bool_and(team_id::text = any($1))`, ids)
	if err != nil {
		return nil, err
	}
	tpls, err := pgx.CollectRows(mrows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, k := range tpls {
		c.leadTemplates[k] = true
	}
	return c, nil
}

// admin: tenant.admin e «*» possono tutto.
func (c *ConfigScope) admin() bool { return c.actor.Has(permTenantAdminKey) }

// Global: l'attore ha il permesso che copre tutta l'area (o è amministratore).
func (c *ConfigScope) Global(area string) bool {
	if c.admin() {
		return true
	}
	p := areaPerm[area]
	return p != "" && c.actor.Has(p)
}

// ownsArea: responsabile dell'area intera.
func (c *ConfigScope) ownsArea(area string) bool {
	return slices.ContainsFunc(c.owned, func(r ConfigRef) bool { return r.Area == area && r.Kind == "" })
}

// Owns: responsabile (per delega o implicito) dell'area o dell'oggetto, senza contare i
// permessi globali. Serve alle aree dove il permesso dipende dall'oggetto (le approvazioni).
func (c *ConfigScope) Owns(area, kind, key string) bool {
	if c.ownsArea(area) {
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
func CanConfigure(ctx context.Context, tx pgx.Tx, a Actor, area, kind, key string) (bool, error) {
	if a.Has(permTenantAdminKey) {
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
func RequireConfigure(ctx context.Context, tx pgx.Tx, a Actor, area, kind, key string) error {
	ok, err := CanConfigure(ctx, tx, a, area, kind, key)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}

// RequireAnyConfigure: almeno una delega nell'area (per gli elenchi).
func RequireAnyConfigure(ctx context.Context, tx pgx.Tx, a Actor, area string) (*ConfigScope, error) {
	c, err := LoadConfigScope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	if !c.HasAny(area) {
		return nil, ErrForbidden
	}
	return c, nil
}

// RequireAnyConfigureArea è RequireAnyConfigure per chi non serve lo scope.
func RequireAnyConfigureArea(ctx context.Context, tx pgx.Tx, a Actor, area string) error {
	_, err := RequireAnyConfigure(ctx, tx, a, area)
	return err
}

// ---------------------------------------------------------------------------
// Assegnazioni

// ConfigOwner è una riga di config_owners con i nomi da mostrare.
type ConfigOwner struct {
	ID         string    `json:"id"`
	Area       string    `json:"area"`
	Kind       string    `json:"kind"`
	Key        string    `json:"key"`
	ObjectName string    `json:"object_name"`
	GroupID    *string   `json:"group_id"`
	Group      *string   `json:"group"`
	MemberID   *string   `json:"member_id"`
	Member     *string   `json:"member"`
	People     int       `json:"people"`
	Note       *string   `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
	CreatedBy  *string   `json:"created_by"`
	// Implicit: responsabile di un team valutatore (non è una riga della tabella).
	Implicit bool `json:"implicit,omitempty"`
}

// ConfigOwnerFilter restringe l'elenco.
type ConfigOwnerFilter struct{ Area, Kind, Key string }

const selectConfigOwner = `
	select o.id::text, o.area, o.kind, o.key, o.group_id::text, g.name, o.member_id::text, m.display_name,
	       case when o.group_id is not null then (select count(*) from group_effective_members(o.group_id))::int else 1 end,
	       o.note, o.created_at, cb.display_name
	from config_owners o
	left join groups g on g.tenant_id = o.tenant_id and g.id = o.group_id
	left join members m on m.tenant_id = o.tenant_id and m.id = o.member_id
	left join members cb on cb.tenant_id = o.tenant_id and cb.id = o.created_by`

func scanConfigOwner(r pgx.CollectableRow) (ConfigOwner, error) {
	var o ConfigOwner
	err := r.Scan(&o.ID, &o.Area, &o.Kind, &o.Key, &o.GroupID, &o.Group, &o.MemberID, &o.Member, &o.People, &o.Note, &o.CreatedAt, &o.CreatedBy)
	return o, err
}

// ListConfigOwners elenca le assegnazioni, con il nome dell'oggetto, e ci aggiunge i
// responsabili impliciti dei team valutatori quando l'elenco riguarda i modelli o i tipi.
func ListConfigOwners(ctx context.Context, tx pgx.Tx, f ConfigOwnerFilter) ([]ConfigOwner, error) {
	rows, err := tx.Query(ctx, selectConfigOwner+`
		where ($1 = '' or o.area = $1) and ($2 = '' or o.kind = $2) and ($3 = '' or o.key = $3)
		order by o.area, o.kind, o.key, lower(coalesce(g.name, m.display_name))`, f.Area, f.Kind, f.Key)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, scanConfigOwner)
	if err != nil {
		return nil, err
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
	rows, err := tx.Query(ctx, `
		select 'review_type', y.key, y.name, t.lead_id::text, m.display_name
		from review_types y join review_teams t on t.tenant_id = y.tenant_id and t.id = y.team_id
		join members m on m.tenant_id = t.tenant_id and m.id = t.lead_id
		where t.lead_id is not null and not y.archived
		union all
		select 'review_template', y.template_key, coalesce((select q.name from questionnaire_templates q where q.key = y.template_key order by q.version desc limit 1), y.template_key),
		       t.lead_id::text, m.display_name
		from review_types y join review_teams t on t.tenant_id = y.tenant_id and t.id = y.team_id
		join members m on m.tenant_id = t.tenant_id and m.id = t.lead_id
		where t.lead_id is not null and not y.archived
		  and not exists (select 1 from review_types y2 join review_teams t2 on t2.tenant_id = y2.tenant_id and t2.id = y2.team_id
		                  where y2.template_key = y.template_key and t2.lead_id is distinct from t.lead_id)
		order by 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConfigOwner
	seen := map[string]bool{}
	for rows.Next() {
		var kind, key, name, mid, mname string
		if err := rows.Scan(&kind, &key, &name, &mid, &mname); err != nil {
			return nil, err
		}
		if (f.Kind != "" && f.Kind != kind) || (f.Key != "" && f.Key != key) || seen[kind+"|"+key+"|"+mid] {
			continue
		}
		seen[kind+"|"+key+"|"+mid] = true
		out = append(out, ConfigOwner{Area: AreaReviews, Kind: kind, Key: key, ObjectName: name, MemberID: &mid, Member: &mname, People: 1, Implicit: true})
	}
	return out, rows.Err()
}

// ConfigObjectName dà il nome leggibile di un oggetto (la chiave se non lo trova).
func ConfigObjectName(ctx context.Context, tx pgx.Tx, kind, key string) string {
	if kind == "" {
		return ""
	}
	q := map[string]string{
		KindProcess:        `select name from process_definitions where key = $1`,
		KindReviewTemplate: `select name from questionnaire_templates where key = $1 order by version desc limit 1`,
		KindReviewType:     `select name from review_types where key = $1`,
		KindReqCatalog:     `select name from requirement_catalogs where key = $1 order by version desc limit 1`,
		KindApprovalPolicy: `select name from approval_policies where id::text = $1`,
		KindPortalEntry:    `select coalesce(nullif(label, ''), key) from portal_entries where key = $1`,
		KindGovernanceBody: `select name from governance_bodies where id::text = $1`,
	}[kind]
	if q == "" {
		return key
	}
	var name string
	if err := tx.QueryRow(ctx, q, key).Scan(&name); err != nil || name == "" {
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
	qs := []struct{ area, kind, q string }{
		{AreaProcesses, KindProcess, `select key, name from process_definitions where not archived order by lower(name)`},
		{AreaReviews, KindReviewTemplate, `select key, name from (select distinct on (key) key, name from questionnaire_templates order by key, version desc) t order by lower(name)`},
		{AreaReviews, KindReviewType, `select key, name from review_types where not archived order by lower(name)`},
		{AreaRequirements, KindReqCatalog, `select key, name from (select distinct on (key) key, name from requirement_catalogs order by key, version desc) t order by lower(name)`},
		{AreaApprovals, KindApprovalPolicy, `select id::text, name from approval_policies where active order by lower(name)`},
		{AreaPortal, KindPortalEntry, `select key, coalesce(nullif(label, ''), key) from portal_entries order by lower(coalesce(nullif(label, ''), key))`},
		{AreaGovernance, KindGovernanceBody, `select id::text, name from governance_bodies where not archived order by lower(name)`},
	}
	out := []ConfigObject{}
	for _, x := range qs {
		if area != "" && area != x.area {
			continue
		}
		rows, err := tx.Query(ctx, x.q)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			o := ConfigObject{Area: x.area, Kind: x.kind}
			if err := rows.Scan(&o.Key, &o.Name); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, o)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ConfigOwnerInput è una nuova assegnazione: gruppo oppure persona.
type ConfigOwnerInput struct {
	Area     string `json:"area"`
	Kind     string `json:"kind"`
	Key      string `json:"key"`
	GroupID  string `json:"group_id"`
	MemberID string `json:"member_id"`
	Note     string `json:"note"`
}

// AddConfigOwner assegna un responsabile. Solo chi amministra l'organizzazione.
func AddConfigOwner(ctx context.Context, tx pgx.Tx, actor Actor, in ConfigOwnerInput) (*ConfigOwner, error) {
	if !actor.Has(permTenantAdminKey) {
		return nil, ErrForbidden
	}
	kinds, ok := AreaKinds[in.Area]
	if !ok {
		return nil, InvalidCode("validation.responsabili.area", "area", "area non valida")
	}
	if in.Kind != "" && !slices.Contains(kinds, in.Kind) {
		return nil, InvalidCode("validation.responsabili.kind", "kind", "questa area non ammette quel tipo di oggetto")
	}
	if (in.Kind == "") != (in.Key == "") {
		return nil, InvalidCode("validation.responsabili.key", "key", "indica il tipo e la chiave dell'oggetto, oppure nessuno dei due per tutta l'area")
	}
	if (in.GroupID == "") == (in.MemberID == "") {
		return nil, InvalidCode("validation.responsabili.owner", "group_id", "scegli un gruppo oppure una persona")
	}
	if in.Kind != "" {
		objs, err := ConfigObjects(ctx, tx, in.Area)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(objs, func(o ConfigObject) bool { return o.Kind == in.Kind && o.Key == in.Key }) {
			return nil, NotFound("key", "", "oggetto inesistente")
		}
	}
	var gid, mid any
	if in.GroupID != "" {
		var ok bool
		if !IsUUID(in.GroupID) {
			return nil, NotFound("group_id", "group", "gruppo inesistente")
		}
		if err := tx.QueryRow(ctx, `select exists (select 1 from groups where id = $1::uuid)`, in.GroupID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, NotFound("group_id", "group", "gruppo inesistente")
		}
		gid = in.GroupID
	} else {
		var ok bool
		if !IsUUID(in.MemberID) {
			return nil, NotFound("member_id", "member", "persona inesistente")
		}
		if err := tx.QueryRow(ctx, `select exists (select 1 from members where id = $1::uuid and status = 'active'
			and member_type not in ('requester', 'service', 'auditor'))`, in.MemberID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, NotFound("member_id", "member", "persona inesistente o non attiva")
		}
		mid = in.MemberID
	}
	var note any
	if n := strings.TrimSpace(in.Note); n != "" {
		if len(n) > 500 {
			return nil, TooLong("note", 500, "la nota è lunga al massimo 500 caratteri")
		}
		note = n
	}
	id := db.NewID()
	var created any
	if IsUUID(actor.MemberID) {
		created = actor.MemberID
	}
	if _, err := tx.Exec(ctx, `insert into config_owners (tenant_id, id, area, kind, key, group_id, member_id, note, created_by)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8)`, id, in.Area, in.Kind, in.Key, gid, mid, note, created); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return nil, Duplicate("owner", "è già responsabile di questa area o di questo oggetto")
		}
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "config_owner.assign", EntityType: "config_owner", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"area": in.Area, "kind": in.Kind, "key": in.Key, "group_id": in.GroupID, "member_id": in.MemberID}}); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, selectConfigOwner+` where o.id = $1::uuid`, id)
	if err != nil {
		return nil, err
	}
	o, err := pgx.CollectOneRow(rows, scanConfigOwner)
	if err != nil {
		return nil, err
	}
	o.ObjectName = ConfigObjectName(ctx, tx, o.Kind, o.Key)
	return &o, nil
}

// RemoveConfigOwner toglie un responsabile. Solo chi amministra l'organizzazione.
func RemoveConfigOwner(ctx context.Context, tx pgx.Tx, actor Actor, id string) error {
	if !actor.Has(permTenantAdminKey) {
		return ErrForbidden
	}
	if !IsUUID(id) {
		return ErrNotFound
	}
	var area, kind, key string
	var gid, mid *string
	err := tx.QueryRow(ctx, `delete from config_owners where id = $1::uuid returning area, kind, key, group_id::text, member_id::text`, id).
		Scan(&area, &kind, &key, &gid, &mid)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "config_owner.revoke", EntityType: "config_owner", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"area": area, "kind": kind, "key": key, "group_id": gid, "member_id": mid}})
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
func ConfigOf(ctx context.Context, tx pgx.Tx, a Actor) (*ConfigMine, error) {
	c, err := LoadConfigScope(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	out := &ConfigMine{Admin: c.admin(), Areas: []ConfigMineArea{}}
	for _, area := range AreaOrder {
		if !c.HasAny(area) {
			continue
		}
		x := ConfigMineArea{Area: area, All: c.Global(area) || c.ownsArea(area), Objects: []ConfigObject{}}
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

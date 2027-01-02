package gate

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/i18n"
	"regia/internal/platform/rbac"
)

// ---------------------------------------------------------------------------
// Configurazione → Gate di rilascio

// GateConfig è tutto ciò che serve alla pagina di configurazione.
type GateConfig struct {
	Policies     []GatePolicy    `json:"policies"`
	Environments []vulns.EnvView `json:"environments"`
	Phases       []PhaseOption   `json:"request_phases"`
	Approvers    []GateApprover  `json:"approvers"`
	Roles        []NamedKey      `json:"roles"`
	Evidence     *EvidenceConfig `json:"evidence"`
	Defaults     []GateRule      `json:"default_rules"`
	// Fatti per le condizioni libere, per tipo (application, business_request).
	Facts   map[string][]engine.FactInfo `json:"facts"`
	Samples map[string]string            `json:"samples"`
	CanEdit bool                         `json:"can_edit"`
	// AppsByEnv: per ogni ambiente (nome), le applicazioni con un'installazione in esercizio;
	// serve a dire «Cosa cambia: tocca N applicazioni».
	AppsByEnv map[string][]string `json:"apps_by_env"`
}

// PhaseOption è una fase della richiesta in cui il change può dirsi approvato.
type PhaseOption struct {
	Name     string `json:"name"`
	Category string `json:"category"`
}

// NamedKey è una chiave con il suo nome.
type NamedKey struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// GateConfig legge la configurazione del gate.
func (s *Service) GateConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*GateConfig, error) {
	if !actor.Has(core.PermRead) && !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	c := &GateConfig{CanEdit: core.CanConfigure(actor), Defaults: DefaultGateRules(true), Facts: map[string][]engine.FactInfo{}, Samples: map[string]string{}}
	var err error
	for _, typ := range []string{"application", "business_request", "change", "project"} {
		var sample string
		if c.Facts[typ], sample, err = s.Eng.TypeFacts(ctx, tx, actor, typ); err != nil {
			return nil, err
		}
		c.Samples[typ] = sample
	}
	if c.Policies, err = LoadPolicies(ctx, tx); err != nil {
		return nil, err
	}
	if c.Approvers, err = loadApprovers(ctx, tx); err != nil {
		return nil, err
	}
	if c.Evidence, err = s.evidenceConfig(ctx, tx); err != nil {
		return nil, err
	}
	if !core.CanConfigure(actor) && !actor.Has(rbac.GRCRead) {
		c.Evidence.hideControls()
	}
	if c.AppsByEnv, err = appsByEnvironment(ctx, tx); err != nil {
		return nil, err
	}
	gq := gatesql.New(tx)
	if c.Environments, err = environmentViews(ctx, gq); err != nil {
		return nil, err
	}
	// Le fasi in cui si trovano le richieste (in ordine) e quelle degli stati del loro insieme di valori.
	phases, err := gq.RequestPhases(ctx)
	if err != nil {
		return nil, err
	}
	c.Phases = []PhaseOption{}
	for _, p := range phases {
		c.Phases = append(c.Phases, PhaseOption{Name: p.Name, Category: p.Category})
	}
	roles, err := gq.ObjectScopedRoles(ctx)
	if err != nil {
		return nil, err
	}
	c.Roles = []NamedKey{}
	for _, r := range roles {
		c.Roles = append(c.Roles, NamedKey{Key: r.Key, Name: r.Name})
	}
	return c, nil
}

// environmentViews elenca gli ambienti nell'ordine del catalogo.
func environmentViews(ctx context.Context, gq *gatesql.Queries) ([]vulns.EnvView, error) {
	rows, err := gq.ListEnvironments(ctx)
	if err != nil {
		return nil, err
	}
	out := []vulns.EnvView{}
	for _, e := range rows {
		out = append(out, vulns.EnvView{ID: e.ID, Name: e.Name, Production: e.IsProduction, Ordinal: e.Ordinal})
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Decisioni

// DecisionView è una decisione registrata.
type DecisionView struct {
	History     *DecisionHistory `json:"history,omitempty"`
	Digest      string           `json:"artifact_digest,omitempty"`
	ID          string           `json:"id"`
	Application GateRef          `json:"application"`
	Request     *GateRef         `json:"request,omitempty"`
	Service     string           `json:"service,omitempty"`
	Environment string           `json:"environment"`
	Version     string           `json:"version,omitempty"`
	Commit      string           `json:"commit,omitempty"`
	Change      string           `json:"change,omitempty"`
	Result      string           `json:"result"`
	RawResult   string           `json:"raw_result"`
	Mode        string           `json:"mode"`
	Overridden  bool             `json:"overridden"`
	Reasons     []GateReason     `json:"reasons"`
	Actor       string           `json:"actor"`
	At          time.Time        `json:"at"`
	CanOverride bool             `json:"can_override"`
	// OverrideBy: l'override si potrebbe chiedere ma non lo puoi fare tu (serve il permesso di modificare gli
	// elementi). Dice a chi chiederlo: i responsabili dell'applicazione, o vuoto se non ce ne sono.
	OverrideBy *[]string `json:"override_by,omitempty"`
	// OverrideMaxHours: la durata massima dell\'override nell\'ambiente, per il modulo.
	OverrideMaxHours int `json:"override_max_hours,omitempty"`
	// OverrideApprovers: chi approva l'override, per nome. Solo con CanOverride.
	OverrideApprovers []string      `json:"override_approvers,omitempty"`
	Override          *OverrideView `json:"override,omitempty"`
	// CanLinkChange e CanPlan: le azioni nella riga del motivo «Change autorizzato» (verifica per
	// compiti): collegare il change a una richiesta e, senza change, pianificare il rilascio.
	CanLinkChange bool `json:"can_link_change"`
	CanPlan       bool `json:"can_plan"`
	// ReleaseID: il rilascio della pipeline con questo servizio, ambiente e versione, se c'è.
	ReleaseID string `json:"release_id,omitempty"`
	// AfterInstall: chiesta quando la versione girava già lì. Non dice niente su come è uscita (decisionAtInstall): vale
	// la risposta di prima.
	AfterInstall bool `json:"after_install,omitempty"`
}

// DecisionHistory riassume le decisioni precedenti della stessa consegna, che l'elenco compatto non
// mostra una per una: quante sono e se una di esse è fallita prima dell'installazione.
type DecisionHistory struct {
	Older       int  `json:"older"`
	PriorFailed bool `json:"prior_failed"`
}

// GatePage è la finestra dell'elenco delle decisioni: si pagina per consegna, non per evento.
// Total e Blocks contano le consegne; con Leader l'elenco è quello delle decisioni precedenti di una
// sola consegna, e Total conta quelle.
type GatePage struct {
	Compact bool   `json:"-"`
	Leader  string `json:"-"`
	history map[string]*DecisionHistory
	Offset  int `json:"offset"`
	Blocks  int `json:"blocks"`
	Total   int `json:"total"`
}

// DecisionFilter restringe le decisioni a un'applicazione, una richiesta, un change o un esito;
// con Page si pagina per consegna, altrimenti conta Limit.
type DecisionFilter struct {
	Page        *GatePage
	Application string
	Request     string
	Change      string // numero del change
	Result      string
	Search      string // parole di applicazione, servizio, versione, ambiente, change o richiesta
	Limit       int
}

// Decisions elenca le decisioni di cancello con l'ultimo override, i permessi di chi legge e le azioni
// possibili. Serve il permesso di lettura; Limit fuori da 1-200 vale 20.
func (s *Service) Decisions(ctx context.Context, tx pgx.Tx, actor engine.Actor, f DecisionFilter) ([]DecisionView, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 20
	}
	q, args, empty, err := s.decisionsQuery(ctx, tx, f)
	if err != nil {
		return nil, err
	}
	if empty {
		return []DecisionView{}, nil
	}
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	list, err := scanDecisions(rows)
	if err != nil {
		return nil, err
	}
	b := &decisionsBuild{s: s, ctx: ctx, tx: tx, actor: actor, f: f, refs: map[string]GateRef{}}
	// Override per decisione: l'ultimo.
	ids := make([]string, len(list))
	for i, r := range list {
		ids[i] = r.v.ID
	}
	if b.ovs, err = s.latestOverrides(ctx, tx, ids); err != nil {
		return nil, err
	}
	if b.policies, err = LoadPolicies(ctx, tx); err != nil {
		return nil, err
	}
	// Una versione che gira già non si sblocca: sulle sue decisioni passate non si chiede l'override, da qualunque
	// pagina le si guardi (applicazione, richiesta, change, elenco).
	b.live = map[string]string{}
	b.canPlan = plan.CanManageReleases(actor)
	if len(list) > 0 {
		if b.canLink, err = plan.CanLinkChange(ctx, tx, actor, ""); err != nil {
			return nil, err
		}
	}
	out := make([]DecisionView, 0, len(list))
	for _, r := range list {
		v, err := b.view(r)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// decisionsQuery compone la query delle decisioni con i filtri; empty = la pagina richiesta non ha decisioni.
func (s *Service) decisionsQuery(ctx context.Context, tx pgx.Tx, f DecisionFilter) (q string, args []any, empty bool, err error) {
	// Testuale: i filtri facoltativi, l'ordine e il limite si compongono a runtime (vedi gatePage per la paginazione).
	q = `select d.id::text, d.application_element_id::text, d.request_element_id::text, coalesce(sv.name, ''), d.environment, coalesce(d.version, ''),
		coalesce(d.commit, ''), coalesce(d.change_number, ''), d.outcome, d.raw_outcome, d.mode, d.overridden, d.reasons, coalesce(m.display_name, 'Pipeline'), d.created_at,
		coalesce((select r.release_id::text from release_arrivals r join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
			where r.service_id = d.service_id and lower(en.name) = lower(d.environment) and lower(r.version) = lower(d.version) limit 1), ''),
		coalesce(d.created_at > (select max(dl.started_at) + interval '10 minutes' from application_deployments_live dl
			join environments en on en.tenant_id = dl.tenant_id and en.id = dl.environment_id
			where dl.application_element_id = d.application_element_id and lower(en.name) = lower(d.environment)
			  and lower(dl.version) = lower(d.version) and (d.service_id is null or dl.service_id=d.service_id) and dl.status = 'succeeded'), false), d.override_scope is not null,coalesce(d.artifact_digest,'')
		from gate_decisions d left join members m on m.tenant_id = d.tenant_id and m.id = d.actor_member_id
		left join services sv on sv.tenant_id = d.tenant_id and sv.id = d.service_id where `
	where := `exists(select 1 from elements a where a.id=d.application_element_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id)))
and (d.request_element_id is null or exists(select 1 from elements a where a.id=d.request_element_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))))`
	args = []any{}
	if f.Application != "" {
		args = append(args, f.Application)
		where += ` and d.application_element_id::text = $` + core.Itoa(len(args))
	}
	if f.Request != "" {
		args = append(args, f.Request)
		where += ` and d.request_element_id::text = $` + core.Itoa(len(args))
	}
	if f.Change != "" {
		args = append(args, f.Change)
		where += ` and d.change_number = upper($` + core.Itoa(len(args)) + `)`
	}
	if f.Result != "" {
		args = append(args, f.Result)
		where += ` and d.outcome = $` + core.Itoa(len(args))
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		// A schermo la produzione si legge «Produzione» (o «Production») comunque la chiami la pipeline: si cerca com'è scritta lì.
		args = append(args, strings.Fields(strings.ToLower(core.Clip(s, 200))))
		where += ` and not exists (select 1 from unnest($` + core.Itoa(len(args)) + `::text[]) word where strpos(lower(concat_ws(' ', d.environment,
			case when lower(trim(d.environment)) in ('prod', 'production', 'produzione') then 'produzione production' end, d.version, d.change_number,
			(select concat_ws(' ', a.title, a.ref, xa.code) from elements a left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id where a.id = d.application_element_id),
			(select concat_ws(' ', a.title, a.ref) from elements a where a.id = d.request_element_id),
			(select sv.name from services sv where sv.id = d.service_id))), word) = 0)`
	}
	q += where
	if f.Page != nil {
		ids, err := s.gatePage(ctx, tx, f.Page, f.Limit, where, args)
		if err != nil {
			return "", nil, false, err
		}
		if len(ids) == 0 {
			return "", nil, true, nil
		}
		args = append(args, ids)
		q += " and d.id=any($" + core.Itoa(len(args)) + "::uuid[]) order by d.created_at desc,d.id desc"
	} else {
		args = append(args, f.Limit)
		q += ` order by d.created_at desc,d.id desc limit $` + core.Itoa(len(args))
	}
	return q, args, false, nil
}

// decisionRaw è una riga di decisione letta dal database, prima di completarla con riferimenti e override.
type decisionRaw struct {
	v              DecisionView
	app, req       string
	hasReq, scoped bool
	reasons        []byte
}

func scanDecisions(rows pgx.Rows) ([]decisionRaw, error) {
	var list []decisionRaw
	for rows.Next() {
		var r decisionRaw
		var req *string
		if err := rows.Scan(&r.v.ID, &r.app, &req, &r.v.Service, &r.v.Environment, &r.v.Version, &r.v.Commit, &r.v.Change, &r.v.Result,
			&r.v.RawResult, &r.v.Mode, &r.v.Overridden, &r.reasons, &r.v.Actor, &r.v.At, &r.v.ReleaseID, &r.v.AfterInstall, &r.scoped, &r.v.Digest); err != nil {
			rows.Close()
			return nil, err
		}
		if req != nil {
			r.req, r.hasReq = *req, true
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

// latestOverrides carica, per ogni decisione, l'ultimo override.
func (s *Service) latestOverrides(ctx context.Context, tx pgx.Tx, ids []string) (map[string]OverrideView, error) {
	ovs := map[string]OverrideView{}
	if len(ids) > 0 {
		all, err := s.loadOverrides(ctx, tx, nil, "o.id in (select distinct on (decision_id) id from gate_overrides where decision_id=any($1::uuid[]) order by decision_id, requested_at desc,id desc)", ids)
		if err != nil {
			return nil, err
		}
		for i := len(all) - 1; i >= 0; i-- { // le più recenti per ultime
			ovs[all[i].DecisionID] = all[i]
		}
	}
	return ovs, nil
}

// decisionsBuild tiene i valori condivisi dai passi che completano le decisioni lette.
type decisionsBuild struct {
	s        *Service
	ctx      context.Context
	tx       pgx.Tx
	actor    engine.Actor
	f        DecisionFilter
	refs     map[string]GateRef
	ovs      map[string]OverrideView
	policies []GatePolicy
	live     map[string]string
	canPlan  bool
	canLink  bool
}

func (b *decisionsBuild) ref(id string) (GateRef, error) {
	if g, ok := b.refs[id]; ok {
		return g, nil
	}
	g, err := b.s.elementRefByID(b.ctx, b.tx, id)
	b.refs[id] = g
	return g, err
}

// runs dice se la versione gira già in quell'ambiente.
func (b *decisionsBuild) runs(app, env, version, service string) (bool, error) {
	k := app + "|" + strings.ToLower(env) + "|" + service
	v, ok := b.live[k]
	if !ok {
		var err error
		v, err = gatesql.New(b.tx).LiveVersion(b.ctx, gatesql.LiveVersionParams{AppID: app, Env: env, Service: service})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
		b.live[k] = v
	}
	return v != "" && strings.EqualFold(v, version), nil
}

// view completa una decisione con riferimenti, motivi, override e permessi.
func (b *decisionsBuild) view(r decisionRaw) (DecisionView, error) {
	var err error
	if b.f.Page != nil {
		r.v.History = b.f.Page.history[r.v.ID]
	}
	if r.v.Application, err = b.ref(r.app); err != nil {
		return DecisionView{}, err
	}
	if r.hasReq {
		g, err := b.ref(r.req)
		if err != nil {
			return DecisionView{}, err
		}
		r.v.Request = &g
	}
	r.v.Reasons = []GateReason{}
	_ = json.Unmarshal(r.reasons, &r.v.Reasons)
	localizeReasons(i18n.Lang(b.ctx), r.v.Reasons)
	if o, ok := b.ovs[r.v.ID]; ok {
		oc := o
		r.v.Override = &oc
	}
	r.v.CanPlan, r.v.CanLinkChange = b.canPlan, b.canLink
	if err := b.overrideAccess(&r); err != nil {
		return DecisionView{}, err
	}
	return r.v, nil
}

// overrideAccess stabilisce se la decisione ammette un override e chi lo può chiedere.
func (b *decisionsBuild) overrideAccess(r *decisionRaw) error {
	pol := policyFor(b.policies, r.v.Environment)
	possible := r.scoped && r.v.RawResult == "fail" && r.v.Result == "fail" && pol != nil && pol.OverrideEnabled &&
		(r.v.Override == nil || r.v.Override.Status == "rejected" || r.v.Override.Status == "revoked" || r.v.Override.Status == "expired")
	if possible {
		on, err := b.runs(r.app, r.v.Environment, r.v.Version, r.v.Service)
		if err != nil {
			return err
		}
		possible = !on
	}
	var err error
	// Il pulsante solo a chi può chiedere davvero (RequestOverride vuole element.write); agli altri il nome di chi può.
	r.v.CanOverride = possible && b.actor.Has("element.write")
	if r.v.CanOverride {
		r.v.OverrideMaxHours = pol.OverrideHours
		if r.v.OverrideApprovers, err = overrideApprovers(b.ctx, b.tx); err != nil {
			return err
		}
	}
	if possible && !r.v.CanOverride {
		_, names, err := engine.RoleHolders(b.ctx, b.tx, r.app, []string{"application_owner"})
		if err != nil {
			return err
		}
		if names == nil {
			names = []string{}
		}
		r.v.OverrideBy = &names
	}
	return nil
}

// overrideApprovers sono i nomi di chi approva un override.
func overrideApprovers(ctx context.Context, tx pgx.Tx) ([]string, error) {
	list, err := loadApprovers(ctx, tx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, a := range list {
		if a.Name != "" && !slices.Contains(out, a.Name) {
			out = append(out, a.Name)
		}
	}
	return out, nil
}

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

type DecisionHistory struct {
	Older       int  `json:"older"`
	PriorFailed bool `json:"prior_failed"`
}

type GatePage struct {
	Compact bool   `json:"-"`
	Leader  string `json:"-"`
	history map[string]*DecisionHistory
	Offset  int `json:"offset"`
	Blocks  int `json:"blocks"`
	Total   int `json:"total"`
}

type DecisionFilter struct {
	Page        *GatePage
	Application string
	Request     string
	Change      string // numero del change
	Result      string
	Limit       int
}

func (s *Service) Decisions(ctx context.Context, tx pgx.Tx, actor engine.Actor, f DecisionFilter) ([]DecisionView, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 20
	}
	// Testuale: i filtri facoltativi, l'ordine e il limite si compongono a runtime (vedi gatePage per la paginazione).
	q := `select d.id::text, d.application_element_id::text, d.request_element_id::text, coalesce(sv.name, ''), d.environment, coalesce(d.version, ''),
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
	args := []any{}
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
	q += where
	if f.Page != nil {
		ids, err := s.gatePage(ctx, tx, f.Page, f.Limit, where, args)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return []DecisionView{}, nil
		}
		args = append(args, ids)
		q += " and d.id=any($" + core.Itoa(len(args)) + "::uuid[]) order by d.created_at desc,d.id desc"
	} else {
		args = append(args, f.Limit)
		q += ` order by d.created_at desc,d.id desc limit $` + core.Itoa(len(args))
	}
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	type raw struct {
		v              DecisionView
		app, req       string
		hasReq, scoped bool
		reasons        []byte
	}
	var list []raw
	for rows.Next() {
		var r raw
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
	refs := map[string]GateRef{}
	ref := func(id string) (GateRef, error) {
		if g, ok := refs[id]; ok {
			return g, nil
		}
		g, err := s.elementRefByID(ctx, tx, id)
		refs[id] = g
		return g, err
	}
	// Override per decisione: l'ultimo.
	ids := make([]string, len(list))
	for i, r := range list {
		ids[i] = r.v.ID
	}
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
	policies, err := LoadPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Una versione che gira già non si sblocca: sulle sue decisioni passate non si chiede l'override, da qualunque
	// pagina le si guardi (applicazione, richiesta, change, elenco).
	live := map[string]string{}
	runs := func(app, env, version, service string) (bool, error) {
		k := app + "|" + strings.ToLower(env) + "|" + service
		v, ok := live[k]
		if !ok {
			var err error
			v, err = gatesql.New(tx).LiveVersion(ctx, gatesql.LiveVersionParams{AppID: app, Env: env, Service: service})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return false, err
			}
			live[k] = v
		}
		return v != "" && strings.EqualFold(v, version), nil
	}
	canPlan := plan.CanManageReleases(actor)
	canLink := false
	if len(list) > 0 {
		if canLink, err = plan.CanLinkChange(ctx, tx, actor, ""); err != nil {
			return nil, err
		}
	}
	out := make([]DecisionView, 0, len(list))
	for _, r := range list {
		if f.Page != nil {
			r.v.History = f.Page.history[r.v.ID]
		}
		if r.v.Application, err = ref(r.app); err != nil {
			return nil, err
		}
		if r.hasReq {
			g, err := ref(r.req)
			if err != nil {
				return nil, err
			}
			r.v.Request = &g
		}
		r.v.Reasons = []GateReason{}
		_ = json.Unmarshal(r.reasons, &r.v.Reasons)
		localizeReasons(i18n.Lang(ctx), r.v.Reasons)
		if o, ok := ovs[r.v.ID]; ok {
			oc := o
			r.v.Override = &oc
		}
		r.v.CanPlan, r.v.CanLinkChange = canPlan, canLink
		pol := policyFor(policies, r.v.Environment)
		possible := r.scoped && r.v.RawResult == "fail" && r.v.Result == "fail" && pol != nil && pol.OverrideEnabled &&
			(r.v.Override == nil || r.v.Override.Status == "rejected" || r.v.Override.Status == "revoked" || r.v.Override.Status == "expired")
		if possible {
			on, err := runs(r.app, r.v.Environment, r.v.Version, r.v.Service)
			if err != nil {
				return nil, err
			}
			possible = !on
		}
		// Il pulsante solo a chi può chiedere davvero (RequestOverride vuole element.write); agli altri il nome di chi può.
		r.v.CanOverride = possible && actor.Has("element.write")
		if r.v.CanOverride {
			r.v.OverrideMaxHours = pol.OverrideHours
			if r.v.OverrideApprovers, err = overrideApprovers(ctx, tx); err != nil {
				return nil, err
			}
		}
		if possible && !r.v.CanOverride {
			_, names, err := engine.RoleHolders(ctx, tx, r.app, []string{"application_owner"})
			if err != nil {
				return nil, err
			}
			if names == nil {
				names = []string{}
			}
			r.v.OverrideBy = &names
		}
		out = append(out, r.v)
	}
	return out, nil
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

package coverage

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/catalog"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Applicabilità di requisiti normativi e controlli a perimetri (tabella applicability):
//   - senza regole né decisioni un requisito di una normativa abilitata vale per tutto il
//     tenant; un controllo vale ovunque;
//   - le regole (grc_applicability_rules) applicano un insieme di requisiti o di controlli
//     ai perimetri i cui fatti soddisfano la condizione, nel linguaggio delle condizioni dei
//     processi (es. "critical_function: sì"); un requisito citato da una regola attiva vale
//     solo dove la regola lo porta;
//   - le decisioni a mano (rule_key null) prevalgono sulle regole: "applicabile",
//     "non applicabile" con motivazione, "da valutare".
// Le righe delle regole si ricalcolano quando cambiano regole o cataloghi, a richiesta e
// ogni ora (RunRecompute), perché i fatti delle applicazioni cambiano nel tempo.

var scopeKinds = []string{"tenant", "legal_entity", "application", "process"}

// ScopeNames sono i nomi italiani dei perimetri.
var ScopeNames = map[string]string{"tenant": "Tutta l'organizzazione", "legal_entity": "Entità legale", "application": "Applicazione", "process": "Processo"}

var applicabilityStatuses = []string{"applicable", "not_applicable", "under_review"}

// Scope è un perimetro: il tenant, un'entità legale (org_units), un'applicazione o un processo.
type Scope struct {
	Kind string `json:"kind"`
	ID   string `json:"id,omitempty"`
	Key  string `json:"key,omitempty"` // chiave dell'elemento (ARC-3) o codice dell'entità
	Name string `json:"name"`
}

// Id è la chiave del perimetro nella forma «tipo:identificativo».
func (sc Scope) Id() string { return sc.Kind + ":" + sc.ID }

// TenantScope è il perimetro di tutta l'organizzazione.
var TenantScope = Scope{Kind: "tenant", Name: ScopeNames["tenant"]}

// ResolveScope trova il perimetro indicato da tipo e destinazione (chiave o id dell'elemento,
// id o codice dell'entità legale).
func (s *Service) ResolveScope(ctx context.Context, tx pgx.Tx, kind, target string) (Scope, error) {
	target = strings.TrimSpace(target)
	switch kind {
	case "tenant", "":
		return TenantScope, nil
	case "legal_entity":
		row, err := grcsql.New(tx).LegalEntityByTarget(ctx, target)
		sc := Scope{ID: row.ID, Key: row.Code, Name: row.Name}
		if errors.Is(err, pgx.ErrNoRows) {
			return sc, engine.NotFound("target", "", "entità legale %q inesistente", target)
		}
		sc.Kind = kind
		return sc, err
	case "application", "process":
		el, err := s.Eng.Get(ctx, tx, core.SysActor, target)
		if errors.Is(err, engine.ErrNotFound) && kind == "application" {
			// Anche per codice del catalogo (API-CLI).
			if id, e := grcsql.New(tx).ApplicationElementByCode(ctx, target); e == nil {
				el, err = s.Eng.Get(ctx, tx, core.SysActor, id)
			}
		}
		if err != nil {
			if errors.Is(err, engine.ErrNotFound) {
				return Scope{}, engine.NotFound("target", "element", "elemento %q inesistente", target)
			}
			return Scope{}, err
		}
		if kind == "application" && el.TypeKey != core.AppType {
			return Scope{}, engine.InvalidParams("validation.grc.target_not_application", "target", map[string]any{"key": el.Key}, "%s non è un'applicazione", el.Key)
		}
		if kind == "process" {
			st, err := core.LoadSettings(ctx, tx)
			if err != nil {
				return Scope{}, err
			}
			if !slices.Contains(st.ProcessTypes, el.TypeKey) {
				return Scope{}, engine.InvalidParams("validation.grc.target_not_process", "target", map[string]any{"key": el.Key, "types": strings.Join(st.ProcessTypes, ", ")}, "%s non è un processo (tipi ammessi: %s)", el.Key, strings.Join(st.ProcessTypes, ", "))
			}
		}
		return Scope{Kind: kind, ID: el.ID, Key: el.Key, Name: el.Title}, nil
	}
	return Scope{}, engine.InvalidValue("scope", "perimetro non ammesso (%s)", strings.Join(scopeKinds, ", "))
}

// scopedFacts è un perimetro con i suoi fatti.
type scopedFacts struct {
	Scope
	facts engine.Facts
}

// scopesOf elenca i perimetri di un tipo con i fatti, per valutare le regole.
func (s *Service) scopesOf(ctx context.Context, tx pgx.Tx, kind string, st *core.Settings) ([]scopedFacts, error) {
	var out []scopedFacts
	switch kind {
	case "legal_entity":
		rows, err := grcsql.New(tx).LegalEntityScopes(ctx)
		if err != nil {
			return nil, err
		}
		for _, sc := range rows {
			f := engine.Facts{}
			f.Set("name", sc.Name)
			f.Set("code", sc.Code)
			f.Set("type", "legal_entity", "entità legale")
			out = append(out, scopedFacts{Scope{Kind: kind, ID: sc.ID, Key: sc.Code, Name: sc.Name}, f})
		}
		return out, nil
	case "application", "process":
		types := []string{core.AppType}
		if kind == "process" {
			types = st.ProcessTypes
		}
		ids, err := grcsql.New(tx).ScopeElementIDs(ctx, types)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			el, err := s.Eng.Get(ctx, tx, core.SysActor, id)
			if err != nil {
				return nil, err
			}
			f, err := s.Eng.ElementFacts(ctx, tx, el)
			if err != nil {
				return nil, err
			}
			out = append(out, scopedFacts{Scope{Kind: kind, ID: el.ID, Key: el.Key, Name: el.Title}, f})
		}
		return out, nil
	}
	return nil, nil
}

// ---------------------------------------------------------------------
// Regole

// RuleInput è una regola di applicabilità.
type RuleInput struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Framework   string   `json:"framework,omitempty"` // requisiti di questa normativa…
	Refs        []string `json:"refs,omitempty"`      // …tutti, o solo questi riferimenti
	Controls    []string `json:"controls,omitempty"`  // oppure questi controlli (chiavi, es. GRC-3)
	Scope       string   `json:"scope"`               // legal_entity | application | process
	Condition   string   `json:"condition,omitempty"`
	Active      *bool    `json:"active,omitempty"`
}

// RuleView è una regola con i perimetri che oggi la soddisfano.
type RuleView struct {
	RuleInput
	ID      string   `json:"id"`
	Matches int      `json:"matches"`
	Missing []string `json:"missing"`
}

// RulesView è la pagina delle regole.
type RulesView struct {
	Items        []RuleView `json:"items"`
	RecomputedAt *time.Time `json:"recomputed_at"`
	CanEdit      bool       `json:"can_edit"`
}

type ruleRow struct {
	id                         string
	in                         RuleInput
	controlIDs                 []string
	reqIDs                     []string
	cond                       engine.Condition
	missing                    []string
	frameworkMissing, inactive bool
}

func (s *Service) loadRules(ctx context.Context, tx pgx.Tx) ([]*ruleRow, error) {
	rows, err := grcsql.New(tx).ListRules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*ruleRow, 0, len(rows))
	for _, row := range rows {
		active := row.Active
		r := &ruleRow{id: row.ID, controlIDs: row.ControlIds, inactive: !active,
			in: RuleInput{Key: row.Key, Name: row.Name, Description: row.Description, Framework: row.FrameworkKey, Refs: row.Refs,
				Scope: row.ScopeKind, Condition: row.Condition, Active: &active, Controls: row.ControlKeys}}
		out = append(out, r)
	}
	for _, r := range out {
		r.cond, _ = engine.ParseCondition(r.in.Condition)
		if r.in.Framework == "" {
			continue
		}
		ids, missing, err := frameworkTargets(ctx, tx, r.in.Framework, r.in.Refs)
		if err != nil {
			return nil, err
		}
		r.reqIDs, r.missing, r.frameworkMissing = ids, missing, ids == nil && len(missing) == 0
	}
	return out, nil
}

// frameworkTargets restituisce i requisiti valutabili della versione pubblicata (tutti, o
// i riferimenti indicati) e i riferimenti che non ci sono.
func frameworkTargets(ctx context.Context, tx pgx.Tx, key string, refs []string) ([]string, []string, error) {
	rows, err := grcsql.New(tx).FrameworkLeafRequirements(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	byRef := map[string]string{}
	var all []string
	for _, row := range rows {
		if _, ok := byRef[row.Ref]; !ok {
			byRef[row.Ref] = row.ID
			all = append(all, row.ID)
		}
	}
	if len(refs) == 0 {
		return all, []string{}, nil
	}
	ids, missing := []string{}, []string{}
	for _, r := range refs {
		if id, ok := byRef[r]; ok {
			ids = append(ids, id)
		} else {
			missing = append(missing, r)
		}
	}
	return ids, missing, nil
}

// Rules elenca le regole con il numero di perimetri che le soddisfano oggi.
func (s *Service) Rules(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*RulesView, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	rs, err := s.loadRules(ctx, tx)
	if err != nil {
		return nil, err
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &RulesView{Items: []RuleView{}, RecomputedAt: st.RecomputedAt, CanEdit: actor.Has(core.PermAdmin)}
	counts := map[string]int{}
	matches, err := grcsql.New(tx).RuleMatchCounts(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range matches {
		counts[sqlval.Deref(m.RuleKey)] = int(m.Matches)
	}
	for _, r := range rs {
		missing := r.missing
		if missing == nil {
			missing = []string{}
		}
		if r.frameworkMissing {
			missing = append(missing, r.in.Framework)
		}
		out.Items = append(out.Items, RuleView{RuleInput: r.in, ID: r.id, Matches: counts[r.in.Key], Missing: missing})
	}
	return out, nil
}

// checkRule valida una regola e risolve i controlli citati.
func (s *Service) checkRule(ctx context.Context, tx pgx.Tx, r *RuleInput) ([]string, error) {
	r.Key, r.Name = strings.TrimSpace(r.Key), strings.TrimSpace(r.Name)
	if !core.KeyRe.MatchString(r.Key) {
		return nil, engine.InvalidValue("key", "chiave della regola %q non valida (minuscole, cifre e _)", r.Key)
	}
	if r.Name == "" || len(r.Name) > 200 {
		return nil, engine.TooLong("name", 200, "nome della regola %s obbligatorio (massimo 200 caratteri)", r.Key)
	}
	if !slices.Contains([]string{"legal_entity", "application", "process"}, r.Scope) {
		return nil, engine.InvalidValue("scope", "perimetro della regola %s non ammesso (legal_entity, application, process)", r.Key)
	}
	if _, err := engine.ParseCondition(r.Condition); err != nil {
		return nil, engine.InvalidValue("condition", "condizione della regola %s non valida: %v", r.Key, err)
	}
	if (r.Framework == "") == (len(r.Controls) == 0) {
		return nil, engine.InvalidParams("validation.grc.rule_scope", "framework", map[string]any{"key": r.Key}, "la regola %s si applica ai requisiti di una normativa oppure a dei controlli", r.Key)
	}
	if r.Framework != "" {
		ids, missing, err := frameworkTargets(ctx, tx, r.Framework, r.Refs)
		if err != nil {
			return nil, err
		}
		if ids == nil && len(missing) == 0 {
			return nil, engine.InvalidParams("validation.grc.framework_unpublished", "framework", map[string]any{"framework": r.Framework}, "normativa %q senza versione pubblicata", r.Framework)
		}
		if len(missing) > 0 {
			return nil, engine.InvalidParams("validation.grc.refs_missing", "refs", map[string]any{"framework": r.Framework, "refs": strings.Join(missing, ", ")}, "riferimenti inesistenti in %s: %s", r.Framework, strings.Join(missing, ", "))
		}
		return nil, nil
	}
	ids := []string{}
	for _, k := range r.Controls {
		c, err := s.ControlRef(ctx, tx, k)
		if err != nil {
			return nil, engine.NotFound("controls", "control", "controllo %q inesistente", k)
		}
		ids = append(ids, c)
	}
	return ids, nil
}

// SaveRules sostituisce le regole e ricalcola l'applicabilità.
func (s *Service) SaveRules(ctx context.Context, tx pgx.Tx, actor engine.Actor, rules []RuleInput) (*RulesView, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, r := range rules {
		if seen[r.Key] {
			return nil, engine.InvalidParams("validation.grc.key_repeated", "key", map[string]any{"key": r.Key}, "chiave %q ripetuta", r.Key)
		}
		seen[r.Key] = true
	}
	if err := grcsql.New(tx).DeleteAllRules(ctx); err != nil {
		return nil, err
	}
	if _, err := s.AddRules(ctx, tx, actor, rules); err != nil {
		return nil, err
	}
	if _, err := s.Recompute(ctx, tx, actor); err != nil {
		return nil, err
	}
	return s.Rules(ctx, tx, actor)
}

// AddRules crea le regole, sostituendo quelle con la stessa chiave.
func (s *Service) AddRules(ctx context.Context, tx pgx.Tx, actor engine.Actor, rules []RuleInput) ([]string, error) {
	keys := []string{}
	for i := range rules {
		r := rules[i]
		ctrl, err := s.checkRule(ctx, tx, &r)
		if err != nil {
			return nil, err
		}
		active := r.Active == nil || *r.Active
		if r.Refs == nil {
			r.Refs = []string{}
		}
		if ctrl == nil {
			ctrl = []string{}
		}
		if err := grcsql.New(tx).UpsertRule(ctx, grcsql.UpsertRuleParams{ID: db.NewID(), Key: r.Key, Name: r.Name, Description: r.Description,
			FrameworkKey: sqlval.OptionalString(r.Framework), Refs: r.Refs, ControlIds: ctrl, ScopeKind: r.Scope,
			Condition: strings.TrimSpace(r.Condition), Active: active, Ordinal: int32(i), UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return nil, err
		}
		keys = append(keys, r.Key)
	}
	if len(keys) > 0 {
		if err := core.Audited(ctx, tx, actor, "grc.rules.save", "grc_applicability_rule", "", map[string]any{"rules": keys}); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// PreviewItem è un perimetro con l'esito di una condizione.
type PreviewItem struct {
	Scope
	Matched bool                `json:"matched"`
	Facts   map[string][]string `json:"facts"`
}

// Preview valuta una condizione sui perimetri di un tipo, senza salvare.
func (s *Service) Preview(ctx context.Context, tx pgx.Tx, actor engine.Actor, scope, condition string) ([]PreviewItem, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	cond, err := engine.ParseCondition(condition)
	if err != nil {
		return nil, engine.InvalidValue("condition", "condizione non valida: %v", err)
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	scs, err := s.scopesOf(ctx, tx, scope, st)
	if err != nil {
		return nil, err
	}
	out := []PreviewItem{}
	for _, sc := range scs {
		facts := map[string][]string{}
		for _, k := range cond.Keys() {
			for _, v := range sc.facts[k] {
				facts[k] = append(facts[k], factString(v))
			}
		}
		out = append(out, PreviewItem{Scope: sc.Scope, Matched: cond.Eval(sc.facts), Facts: facts})
	}
	return out, nil
}

func factString(v any) string {
	switch x := v.(type) {
	case bool:
		if x {
			return "sì"
		}
		return "no"
	case string:
		return x
	default:
		b, _ := core.JsonMarshal(x)
		return string(b)
	}
}

// Recompute ricalcola le righe di applicabilità delle regole. Le decisioni a mano restano.
func (s *Service) Recompute(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*catalog.RecomputeResult, error) {
	if ok, err := core.Configured(ctx, tx); err != nil || !ok {
		return &catalog.RecomputeResult{At: s.Now()}, err
	}
	rules, err := s.loadRules(ctx, tx)
	if err != nil {
		return nil, err
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	cache := map[string][]scopedFacts{}
	var reqIDs, ctrlIDs, kinds, targets, ruleKeys []string
	for _, r := range rules {
		if r.inactive || len(r.reqIDs)+len(r.controlIDs) == 0 {
			continue
		}
		scs, ok := cache[r.in.Scope]
		if !ok {
			if scs, err = s.scopesOf(ctx, tx, r.in.Scope, st); err != nil {
				return nil, err
			}
			cache[r.in.Scope] = scs
		}
		for _, sc := range scs {
			if !r.cond.Eval(sc.facts) {
				continue
			}
			for _, id := range r.reqIDs {
				reqIDs, ctrlIDs = append(reqIDs, id), append(ctrlIDs, "")
				kinds, targets, ruleKeys = append(kinds, sc.Kind), append(targets, sc.ID), append(ruleKeys, r.in.Key)
			}
			for _, id := range r.controlIDs {
				reqIDs, ctrlIDs = append(reqIDs, ""), append(ctrlIDs, id)
				kinds, targets, ruleKeys = append(kinds, sc.Kind), append(targets, sc.ID), append(ruleKeys, r.in.Key)
			}
		}
	}
	q := grcsql.New(tx)
	if err := q.DeleteRuleApplicability(ctx); err != nil {
		return nil, err
	}
	rows, err := q.InsertRuleApplicability(ctx, grcsql.InsertRuleApplicabilityParams{Reqs: reqIDs, Ctrls: ctrlIDs, Kinds: kinds, Targets: targets, Rules: ruleKeys})
	if err != nil {
		return nil, err
	}
	now := s.Now()
	if err := q.SetRecomputedAt(ctx, &now); err != nil {
		return nil, err
	}
	if actor.MemberID != "" {
		if err := core.Audited(ctx, tx, actor, "grc.applicability.recompute", "grc", "", map[string]any{"rows": rows}); err != nil {
			return nil, err
		}
	}
	return &catalog.RecomputeResult{Rows: int(rows), At: now}, nil
}

// ---------------------------------------------------------------------
// Decisioni a mano

// Decision è una decisione di applicabilità su un perimetro.
type Decision struct {
	Scope         string `json:"scope"`
	Target        string `json:"target,omitempty"`
	Status        string `json:"status"`
	Justification string `json:"justification,omitempty"`
}

// SetRequirementApplicability sostituisce le decisioni a mano su un requisito normativo.
func (s *Service) SetRequirementApplicability(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID string, items []Decision) error {
	if err := core.RequireAdmin(actor); err != nil {
		return err
	}
	ok, err := grcsql.New(tx).RequirementExists(ctx, reqID)
	if err != nil || !ok {
		return errors.Join(err, engine.ErrNotFound)
	}
	return s.SetApplicability(ctx, tx, actor, "requirement_id", reqID, items)
}

// SetApplicability registra le decisioni di applicabilità di un requisito o di un controllo.
func (s *Service) SetApplicability(ctx context.Context, tx pgx.Tx, actor engine.Actor, col, subject string, items []Decision) error {
	if len(items) > 1000 {
		return engine.InvalidCode("validation.grc.too_many_decisions", "items", "troppe decisioni")
	}
	store := decisionStore{q: grcsql.New(tx), control: col == "control_element_id"}
	if err := store.clear(ctx, subject); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, d := range items {
		if !slices.Contains(applicabilityStatuses, d.Status) {
			return engine.InvalidValue("status", "stato non ammesso (applicable, not_applicable, under_review)")
		}
		d.Justification = strings.TrimSpace(d.Justification)
		if d.Status == "not_applicable" && d.Justification == "" {
			return engine.InvalidCode("validation.grc.not_applicable_reason", "justification", "motiva la non applicabilità")
		}
		if len(d.Justification) > 2000 {
			return engine.InvalidCode("validation.grc.text_too_long", "justification", "motivazione troppo lunga")
		}
		sc, err := s.ResolveScope(ctx, tx, d.Scope, d.Target)
		if err != nil {
			return err
		}
		if seen[sc.Id()] {
			return engine.InvalidParams("validation.grc.scope_repeated", "target", map[string]any{"name": sc.Name}, "perimetro %s ripetuto", sc.Name)
		}
		seen[sc.Id()] = true
		el, ou := ScopeTargets(sc)
		// La decisione prende il posto della riga calcolata da una regola.
		if err := store.replaceRuleRow(ctx, subject, sc.Kind, el, ou); err != nil {
			return err
		}
		if err := store.insert(ctx, subject, sc.Kind, el, ou, d.Status, d.Justification, actor.MemberID); err != nil {
			return err
		}
	}
	// Le righe delle regole tolte da una decisione ritirata tornano.
	if _, err := s.Recompute(ctx, tx, engine.Actor{}); err != nil {
		return err
	}
	return core.Audited(ctx, tx, actor, "grc.applicability.set", col, subject, map[string]any{"decisions": len(items)})
}

// decisionStore scrive le decisioni a mano su un requisito normativo o su un controllo: le due
// colonne di destinazione hanno query separate perché sqlc non accetta nomi di colonna a runtime.
type decisionStore struct {
	q       *grcsql.Queries
	control bool
}

func (d decisionStore) clear(ctx context.Context, subject string) error {
	if d.control {
		return d.q.ClearControlDecisions(ctx, &subject)
	}
	return d.q.ClearRequirementDecisions(ctx, &subject)
}

func (d decisionStore) replaceRuleRow(ctx context.Context, subject, kind string, el, ou *string) error {
	if d.control {
		return d.q.ReplaceControlRuleRow(ctx, grcsql.ReplaceControlRuleRowParams{Subject: &subject, ScopeKind: &kind, TargetElementID: el, TargetOrgUnitID: ou})
	}
	return d.q.ReplaceRequirementRuleRow(ctx, grcsql.ReplaceRequirementRuleRowParams{Subject: &subject, ScopeKind: &kind, TargetElementID: el, TargetOrgUnitID: ou})
}

func (d decisionStore) insert(ctx context.Context, subject, kind string, el, ou *string, status, justification, memberID string) error {
	if d.control {
		return d.q.InsertControlDecision(ctx, grcsql.InsertControlDecisionParams{ID: db.NewID(), Subject: &subject, ScopeKind: &kind,
			TargetElementID: el, TargetOrgUnitID: ou, Status: status, Justification: sqlval.OptionalString(justification), DecidedBy: sqlval.OptionalString(memberID)})
	}
	return d.q.InsertRequirementDecision(ctx, grcsql.InsertRequirementDecisionParams{ID: db.NewID(), Subject: &subject, ScopeKind: &kind,
		TargetElementID: el, TargetOrgUnitID: ou, Status: status, Justification: sqlval.OptionalString(justification), DecidedBy: sqlval.OptionalString(memberID)})
}

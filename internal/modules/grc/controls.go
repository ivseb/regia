package grc

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// Controlli interni: elementi "control" dello spazio GRC con il loro processo (pacchetto
// control_standard), un responsabile, la frequenza di verifica, il tipo, l'automazione e
// l'efficacia valutata dalla compliance. Un controllo copre requisiti di più normative
// (control_requirements) e vale ovunque, salvo decisioni o regole di applicabilità.

var CollectorRe = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,62}$`)

// MappedInput è un requisito coperto da un controllo.
type MappedInput struct {
	Ref      string `json:"ref"`                // "dora:Art. 9"
	Coverage string `json:"coverage,omitempty"` // full (default) | partial
	Note     string `json:"note,omitempty"`
}

// ControlInput crea un controllo.
type ControlInput struct {
	Title        string        `json:"title"`
	Text         string        `json:"text"`
	OwnerID      string        `json:"owner_id"`
	Frequency    string        `json:"frequency"`
	Kind         string        `json:"kind"`
	Automation   string        `json:"automation"`
	Collectors   []string      `json:"collectors"`
	Requirements []MappedInput `json:"requirements"`
}

// ControlUpdate modifica i dati del controllo (titolo e testo con PATCH dell'elemento).
type ControlUpdate struct {
	OwnerID    *string   `json:"owner_id"`
	Frequency  *string   `json:"frequency"`
	Kind       *string   `json:"kind"`
	Automation *string   `json:"automation"`
	Collectors *[]string `json:"collectors"`
}

func checkControlFields(freq, kind, auto string, collectors []string) error {
	if _, ok := Frequencies[freq]; !ok {
		return engine.InvalidValue("frequency", "frequenza non ammessa (continuous, monthly, quarterly, semiannual, annual, biennial)")
	}
	if _, ok := ControlKinds[kind]; !ok {
		return engine.InvalidValue("kind", "tipo non ammesso (preventive, detective, corrective)")
	}
	if _, ok := Automations[auto]; !ok {
		return engine.InvalidValue("automation", "automazione non ammessa (manual, semi, automatic)")
	}
	if len(collectors) > 20 {
		return engine.InvalidCode("validation.grc.collectors_too_many", "collectors", "al massimo 20 raccolte automatiche")
	}
	for _, c := range collectors {
		if !CollectorRe.MatchString(c) {
			return engine.InvalidValue("collectors", "raccolta %q non valida (es. devsecops.release)", c)
		}
	}
	return nil
}

// ControlRef trova l'id di un controllo per chiave (GRC-3) o id.
func (s *Service) ControlRef(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	el, err := s.Eng.Get(ctx, tx, SysActor, ref)
	if err != nil {
		return "", err
	}
	if el.TypeKey != ControlType {
		return "", engine.ErrNotFound
	}
	return el.ID, nil
}

// CreateControl crea un controllo con il responsabile e i requisiti coperti (grc.admin).
func (s *Service) CreateControl(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ControlInput) (*ControlView, error) {
	if err := RequireAdmin(actor); err != nil {
		return nil, err
	}
	if in.Frequency == "" {
		in.Frequency = "annual"
	}
	if in.Kind == "" {
		in.Kind = "preventive"
	}
	if in.Automation == "" {
		in.Automation = "manual"
	}
	if in.Collectors == nil {
		in.Collectors = []string{}
	}
	if err := checkControlFields(in.Frequency, in.Kind, in.Automation, in.Collectors); err != nil {
		return nil, err
	}
	if ok, err := Configured(ctx, tx); err != nil || !ok {
		return nil, errors.Join(err, engine.InvalidCode("validation.grc.module_not_configured", "type", "modulo della conformità non configurato nel tenant"))
	}
	el, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: ControlType, Title: in.Title,
		BodyText: strings.TrimSpace(in.Text), DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := grcsql.New(tx).InsertControl(ctx, grcsql.InsertControlParams{ElementID: el.ID, OwnerID: sqlval.OptionalString(in.OwnerID),
		Frequency: in.Frequency, ControlKind: in.Kind, Automation: in.Automation, Collectors: in.Collectors}); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, engine.InvalidCode("validation.member_not_found", "owner_id", "membro inesistente")
		}
		return nil, err
	}
	if in.OwnerID != "" {
		if err := engine.SetStakeholder(ctx, tx, actor, el.ID, RoleOwner, in.OwnerID, "", true); err != nil {
			return nil, err
		}
	}
	if len(in.Requirements) > 0 {
		if err := s.setMapped(ctx, tx, el.ID, in.Requirements); err != nil {
			return nil, err
		}
	}
	if _, err := s.Eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := Audited(ctx, tx, actor, "grc.control.create", ControlType, el.ID, map[string]any{"key": el.Key, "requirements": len(in.Requirements)}); err != nil {
		return nil, err
	}
	return s.Control(ctx, tx, actor, el.ID)
}

// UpdateControl modifica responsabile, frequenza, tipo, automazione e raccolte (grc.admin).
func (s *Service) UpdateControl(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ControlUpdate) (*ControlView, error) {
	if err := RequireAdmin(actor); err != nil {
		return nil, err
	}
	id, err := s.ControlRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	q := grcsql.New(tx)
	cur, err := q.LockControl(ctx, id)
	if err != nil {
		return nil, err
	}
	owner, freq, kind, auto, coll := cur.OwnerID, cur.Frequency, cur.ControlKind, cur.Automation, cur.Collectors
	if in.Frequency != nil {
		freq = *in.Frequency
	}
	if in.Kind != nil {
		kind = *in.Kind
	}
	if in.Automation != nil {
		auto = *in.Automation
	}
	if in.Collectors != nil {
		coll = *in.Collectors
		if coll == nil {
			coll = []string{}
		}
	}
	if err := checkControlFields(freq, kind, auto, coll); err != nil {
		return nil, err
	}
	newOwner := owner
	if in.OwnerID != nil {
		newOwner = nil
		if *in.OwnerID != "" {
			newOwner = in.OwnerID
		}
	}
	if err := q.UpdateControlFields(ctx, grcsql.UpdateControlFieldsParams{ElementID: id, OwnerID: newOwner, Frequency: freq,
		ControlKind: kind, Automation: auto, Collectors: coll}); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, engine.InvalidCode("validation.member_not_found", "owner_id", "membro inesistente")
		}
		return nil, err
	}
	if err := s.changeControlOwner(ctx, tx, actor, q, id, owner, in.OwnerID); err != nil {
		return nil, err
	}
	if err := Audited(ctx, tx, actor, "grc.control.update", ControlType, id, map[string]any{"frequency": freq, "kind": kind, "automation": auto}); err != nil {
		return nil, err
	}
	return s.Control(ctx, tx, actor, id)
}

// changeControlOwner riallinea il ruolo di responsabile quando il responsabile cambia davvero e lo scrive nella storia.
func (s *Service) changeControlOwner(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *grcsql.Queries, id string, owner, newOwner *string) error {
	if newOwner == nil || sqlval.Deref(owner) == *newOwner {
		return nil
	}
	roleKey := RoleOwner
	if err := q.ClearControlOwnerRole(ctx, grcsql.ClearControlOwnerRoleParams{ElementID: &id, RoleKey: &roleKey}); err != nil {
		return err
	}
	if *newOwner != "" {
		if err := engine.SetStakeholder(ctx, tx, actor, id, RoleOwner, *newOwner, "", true); err != nil {
			return err
		}
	}
	return engine.AddActivity(ctx, tx, id, actor.MemberID, "grc", "owner", newOwner, owner)
}

// Assess registra la valutazione dell'efficacia (grc.admin).
func (s *Service) Assess(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, effectiveness, note string) (*ControlView, error) {
	if err := RequireAdmin(actor); err != nil {
		return nil, err
	}
	if _, ok := EffectivenessNames[effectiveness]; !ok || effectiveness == "not_assessed" {
		return nil, engine.InvalidValue("effectiveness", "efficacia non ammessa (effective, partial, ineffective)")
	}
	note = strings.TrimSpace(note)
	if effectiveness != "effective" && note == "" {
		return nil, engine.InvalidCode("validation.grc.effectiveness_note", "note", "spiega perché l'efficacia non è piena")
	}
	if len(note) > 10000 {
		return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	id, err := s.ControlRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	q := grcsql.New(tx)
	old, err := q.LockControlEffectiveness(ctx, id)
	if err != nil {
		return nil, err
	}
	assessedAt := s.Now()
	if err := q.AssessControl(ctx, grcsql.AssessControlParams{ElementID: id, Effectiveness: effectiveness, Note: note,
		AssessedBy: sqlval.OptionalString(actor.MemberID), AssessedAt: &assessedAt}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "grc", "effectiveness", EffectivenessNames[effectiveness], EffectivenessNames[old]); err != nil {
		return nil, err
	}
	if err := Audited(ctx, tx, actor, "grc.control.assess", ControlType, id, map[string]any{"effectiveness": effectiveness}); err != nil {
		return nil, err
	}
	return s.Control(ctx, tx, actor, id)
}

// SetControlRequirements sostituisce i requisiti coperti dal controllo (grc.admin).
func (s *Service) SetControlRequirements(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, items []MappedInput) (*ControlView, error) {
	if err := RequireAdmin(actor); err != nil {
		return nil, err
	}
	id, err := s.ControlRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if err := s.setMapped(ctx, tx, id, items); err != nil {
		return nil, err
	}
	refs := make([]string, 0, len(items))
	for _, it := range items {
		refs = append(refs, NormRef(it.Ref))
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "grc", "requirements", refs, nil); err != nil {
		return nil, err
	}
	if err := Audited(ctx, tx, actor, "grc.control.requirements", ControlType, id, map[string]any{"count": len(items)}); err != nil {
		return nil, err
	}
	return s.Control(ctx, tx, actor, id)
}

func (s *Service) setMapped(ctx context.Context, tx pgx.Tx, controlID string, items []MappedInput) error {
	if len(items) > 500 {
		return engine.InvalidCode("validation.grc.requirements_too_many", "requirements", "al massimo 500 requisiti per controllo")
	}
	refs := make([]string, 0, len(items))
	for i := range items {
		if items[i].Coverage == "" {
			items[i].Coverage = "full"
		}
		if items[i].Coverage != "full" && items[i].Coverage != "partial" {
			return engine.InvalidValue("coverage", "copertura non ammessa (full, partial)")
		}
		if len(items[i].Note) > 2000 {
			return engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
		}
		refs = append(refs, items[i].Ref)
	}
	found, err := ResolveRefs(ctx, tx, refs)
	if err != nil {
		return err
	}
	// Si tolgono le mappature verso le versioni pubblicate; quelle verso versioni superate
	// (riferimenti spariti nella nuova versione) restano come storia.
	q := grcsql.New(tx)
	if err := q.DeletePublishedControlMappings(ctx, controlID); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, it := range items {
		r, ok := found[NormRef(it.Ref)]
		if !ok {
			return engine.NotFound("requirements", "requirement", "requisito %q inesistente nelle versioni pubblicate", it.Ref)
		}
		if !r.Assessable {
			return engine.InvalidParams("validation.grc.item_is_group", "requirements", map[string]any{"ref": it.Ref}, "%s raggruppa altre voci: collega le voci sotto", it.Ref)
		}
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		if err := q.InsertControlMapping(ctx, grcsql.InsertControlMappingParams{ControlID: controlID, RequirementID: r.ID, Coverage: it.Coverage,
			Note: sqlval.OptionalString(strings.TrimSpace(it.Note))}); err != nil {
			return err
		}
	}
	return nil
}

// SetControlScopes sostituisce le decisioni a mano sui perimetri del controllo (grc.admin).
func (s *Service) SetControlScopes(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, items []Decision) (*ControlView, error) {
	if err := RequireAdmin(actor); err != nil {
		return nil, err
	}
	id, err := s.ControlRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if err := s.SetApplicability(ctx, tx, actor, "control_element_id", id, items); err != nil {
		return nil, err
	}
	return s.Control(ctx, tx, actor, id)
}

// ---------------------------------------------------------------------
// Viste

// ControlSummary è un controllo nell'elenco.
type ControlSummary struct {
	ID               string     `json:"id"`
	Key              string     `json:"key"`
	Title            string     `json:"title"`
	Phase            string     `json:"phase"`
	Operational      bool       `json:"operational"`
	OwnerID          string     `json:"owner_id"`
	Owner            string     `json:"owner"`
	Frequency        string     `json:"frequency"`
	Kind             string     `json:"kind"`
	Automation       string     `json:"automation"`
	Effectiveness    string     `json:"effectiveness"`
	AssessedAt       *time.Time `json:"assessed_at"`
	Frameworks       []string   `json:"frameworks"`
	Requirements     int        `json:"requirements"`
	ValidEvidence    int        `json:"valid_evidence"`
	ExpiringEvidence int        `json:"expiring_evidence"`
	MissingScopes    int        `json:"missing_scopes"` // perimetri in cui serve e non ha evidenza valida
	NextExpiry       *time.Time `json:"next_expiry"`
	NextReview       *time.Time `json:"next_review"`
}

func (m *Model) Summary(c *CtrlModel) ControlSummary {
	cs := ControlSummary{ID: c.ID, Key: c.Key, Title: c.Title, Phase: c.Phase, Operational: c.Operational(), OwnerID: c.OwnerID, Owner: c.Owner,
		Frequency: c.Frequency, Kind: c.Kind, Automation: c.Automation, Effectiveness: c.Effectiveness, AssessedAt: c.AssessedAt,
		Frameworks: []string{}, Requirements: len(c.Reqs)}
	for _, r := range c.Reqs {
		if !ContainsStr(cs.Frameworks, r.Fw.Key) {
			cs.Frameworks = append(cs.Frameworks, r.Fw.Key)
		}
	}
	for _, ev := range c.Evidence {
		if !ev.Valid(m.Now) {
			continue
		}
		cs.ValidEvidence++
		if ev.ValidUntil != nil {
			if ev.ValidUntil.Before(m.Notice) {
				cs.ExpiringEvidence++
			}
			if cs.NextExpiry == nil || ev.ValidUntil.Before(*cs.NextExpiry) {
				t := *ev.ValidUntil
				cs.NextExpiry = &t
			}
		}
	}
	if c.AssessedAt != nil {
		t := c.AssessedAt.AddDate(0, 0, ValidityDays(c.Frequency, m.Settings))
		cs.NextReview = &t
	}
	if c.Operational() {
		missing := map[string]bool{}
		for _, r := range c.Reqs {
			for _, p := range m.Pairs(r) {
				for _, pc := range p.Controls {
					if pc.C == c && len(pc.Evidence) == 0 {
						missing[p.Scope] = true
					}
				}
			}
		}
		cs.MissingScopes = len(missing)
	}
	return cs
}

// Controls elenca i controlli con lo stato delle evidenze.
func (s *Service) Controls(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]ControlSummary, error) {
	if err := RequireRead(actor); err != nil {
		return nil, err
	}
	m, err := s.LoadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := make([]ControlSummary, 0, len(m.CtrlOrder))
	for _, c := range m.CtrlOrder {
		out = append(out, m.Summary(c))
	}
	return out, nil
}

// MappedReq è un requisito coperto dal controllo.
type MappedReq struct {
	ID            string `json:"id"`
	Ref           string `json:"ref"` // "dora:Art. 9"
	Framework     string `json:"framework"`
	FrameworkName string `json:"framework_name"`
	ReqRef        string `json:"req_ref"`
	Title         string `json:"title"`
	Coverage      string `json:"coverage"`
	Note          string `json:"note"`
	Current       bool   `json:"current"` // versione pubblicata (non superata)
	Enabled       bool   `json:"enabled"` // normativa abilitata nel tenant
}

// ScopeNeed è un perimetro in cui il controllo serve, con le evidenze valide.
type ScopeNeed struct {
	Scope        Scope         `json:"scope"`
	Requirements []string      `json:"requirements"`
	Evidence     []EvidenceRef `json:"evidence"`
	Status       string        `json:"status"` // ok | expiring | missing
}

// ControlView è il dettaglio di un controllo.
type ControlView struct {
	ControlSummary
	Text              string         `json:"text"`
	EffectivenessNote string         `json:"effectiveness_note"`
	AssessedBy        string         `json:"assessed_by"`
	Collectors        []string       `json:"collectors"`
	Mapped            []MappedReq    `json:"requirements"`
	Scopes            []DecisionView `json:"scopes"`
	Needs             []ScopeNeed    `json:"needs"`
	Evidence          []EvidenceRef  `json:"evidence"`
	Can               ControlCan     `json:"can"`
}

// ControlCan sono le azioni permesse all'attore.
type ControlCan struct {
	Edit        bool `json:"edit"`
	AddEvidence bool `json:"add_evidence"`
	Validate    bool `json:"validate"`
}

// Control restituisce il dettaglio di un controllo: chi ha grc.read lo vede, e anche il suo
// responsabile.
func (s *Service) Control(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ControlView, error) {
	id, err := s.ControlRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	q := grcsql.New(tx)
	row, err := q.ControlDetailRow(ctx, id)
	if err != nil {
		return nil, err
	}
	owner, note, assessedBy, collectors, text := row.OwnerID, row.EffectivenessNote, row.AssessedBy, row.Collectors, row.BodyText
	isOwner := owner != nil && *owner == actor.MemberID && actor.MemberID != ""
	if !CanRead(actor) && !isOwner {
		return nil, engine.ErrForbidden
	}
	m, err := s.LoadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	c := m.Ctrls[id]
	if c == nil {
		return nil, engine.ErrNotFound
	}
	v := &ControlView{ControlSummary: m.Summary(c), Text: text, EffectivenessNote: note, AssessedBy: assessedBy, Collectors: collectors,
		Mapped: []MappedReq{}, Scopes: m.Decisions(c.Rows), Needs: []ScopeNeed{}, Evidence: []EvidenceRef{},
		Can: ControlCan{Edit: actor.Has(PermAdmin), AddEvidence: actor.Has(PermAdmin) || isOwner, Validate: actor.Has(PermAdmin)}}
	mapped, err := q.ControlMappedRequirements(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, mr := range mapped {
		v.Mapped = append(v.Mapped, MappedReq{ID: mr.ID, Ref: mr.FrameworkKey + ":" + mr.Ref, Framework: mr.FrameworkKey, FrameworkName: mr.FrameworkName,
			ReqRef: mr.Ref, Title: mr.Title, Coverage: mr.Coverage, Note: mr.Note, Current: mr.Current, Enabled: mr.Enabled})
	}
	v.Needs = controlNeeds(m, c)
	for _, ev := range c.Evidence {
		v.Evidence = append(v.Evidence, m.EvRef(ev))
	}
	return v, nil
}

// controlNeeds elenca i perimetri in cui il controllo serve (quelli delle coppie dei requisiti coperti) con lo stato delle evidenze.
func controlNeeds(m *Model, c *CtrlModel) []ScopeNeed {
	out := []ScopeNeed{}
	needs := map[string]*ScopeNeed{}
	order := []string{}
	for _, r := range c.Reqs {
		for _, p := range m.Pairs(r) {
			for _, pc := range p.Controls {
				if pc.C != c {
					continue
				}
				n := needs[p.Scope]
				if n == nil {
					n = &ScopeNeed{Scope: m.Scopes[p.Scope], Requirements: []string{}, Evidence: []EvidenceRef{}}
					needs[p.Scope] = n
					order = append(order, p.Scope)
					for _, ev := range pc.Evidence {
						n.Evidence = append(n.Evidence, m.EvRef(ev))
					}
				}
				n.Requirements = append(n.Requirements, r.Fw.Key+":"+r.Ref)
			}
		}
	}
	for _, sid := range order {
		n := needs[sid]
		n.Status = "missing"
		for _, e := range n.Evidence {
			if e.Status == "valid" {
				n.Status = "ok"
				break
			}
			if e.Status == "expiring" {
				n.Status = "expiring"
			}
		}
		out = append(out, *n)
	}
	return out
}

// ControlFacts: fatti del controllo per i gate del processo.
func (s *Service) ControlFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	row, err := grcsql.New(tx).ControlFactsRow(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	owner, freq, eff, fws := row.Owner, row.Frequency, row.Effectiveness, row.Frameworks
	if owner != "" {
		f.Set("owner", owner)
	}
	// Codice e nome italiano: le condizioni salvate con il nome continuano a valere.
	if freq != "" {
		f.Set("frequency", freq, Frequencies[freq].Name)
	}
	f.Set("effectiveness", eff, EffectivenessNames[eff])
	f.Set("requirements", int(row.Requirements))
	vals := make([]any, len(fws))
	for i, k := range fws {
		vals[i] = k
	}
	f.Set("regulations", vals...)
	f.Set("valid_evidence", int(row.ValidEvidence))
	f.Set("expiring_evidence", int(row.ExpiringEvidence))
	return nil
}

// AppFacts: normative a cui l'applicazione è soggetta (righe di applicabilità del perimetro).
func (s *Service) AppFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	keys, err := grcsql.New(tx).ApplicationRegulations(ctx, &el.ID)
	if err != nil {
		return err
	}
	if len(keys) > 0 {
		vals := make([]any, len(keys))
		for i, k := range keys {
			vals[i] = k
		}
		f.Set("regulations", vals...)
	}
	return nil
}

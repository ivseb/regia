package process

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/sqlval"
)

// «Tutto ciò che si configura evolve nel tempo» (migrazione 0069), applicato ai processi.
//
// Il ciclo è sempre lo stesso: modifica → anteprima → pubblica con data → transizione.
//   - La pubblicazione ha una data di entrata in vigore (oggi o futura) e, se serve, una data di fine.
//     Con la data futura la versione resta «programmata» (status scheduled) e quella in vigore
//     continua a valere; alla data diventa quella in vigore e la precedente è «deprecata».
//   - La regola di transizione dice, per fase, che cosa accade alle richieste già avviate:
//     auto (passano alla versione nuova), resta (restano sulla vecchia), manuale (le sposta
//     l'amministratore con la migrazione esistente). Predefinita: le fasi iniziali (categoria
//     «da fare») e quelle di cui la bozza cambia i passaggi in uscita passano da sole, le altre restano.
//   - L'entrata in vigore la applica ActivateDue: dal lavoratore periodico (RunVersioni) e, in modo
//     pigro e idempotente, all'avvio di una richiesta. La migrazione è quella esistente (moveGroups).
//
// La logica non dipende dai processi nel codice: un modulo che versiona altro (questionari, scorecard,
// politiche, matrici SLA, cataloghi...) riusa Lifecycle e TransitionRule e applica il proprio spostamento.

// Modi della regola di transizione per una fase.
const (
	ModeAuto   = "auto"
	ModeStay   = "stay"
	ModeManual = "manual"
)

// Stati derivati di una versione (Lifecycle).
const (
	LifeDraft      = "draft"      // bozza, non ancora pubblicata
	LifeScheduled  = "scheduled"  // pubblicata con una data di entrata in vigore futura
	LifeInForce    = "in_force"   // quella che usano le richieste nuove
	LifeDeprecated = "deprecated" // sostituita da una versione più nuova, ancora in uso dalle richieste avviate
	LifeConcluded  = "concluded"  // la data di fine è passata
	LifeWithdrawn  = "withdrawn"  // sostituita prima di entrare in vigore
)

// TransitionRule è la regola di transizione di una pubblicazione.
type TransitionRule struct {
	// Default: che cosa accade alle fasi non elencate (auto | stay | manual; vuoto = resta).
	Default string `json:"default,omitempty"`
	// Phases: modo per nome di fase (delle versioni di partenza).
	Phases map[string]string `json:"phases,omitempty"`
}

func validMode(m string) bool { return m == ModeAuto || m == ModeStay || m == ModeManual }

// ModeOf è il modo della fase, senza distinguere maiuscole.
func (r TransitionRule) ModeOf(phase string) string {
	for k, v := range r.Phases {
		if strings.EqualFold(k, phase) {
			return v
		}
	}
	if r.Default == "" {
		return ModeStay
	}
	return r.Default
}

// Check controlla che i modi siano quelli ammessi.
func (r TransitionRule) Check() error {
	if r.Default != "" && !validMode(r.Default) {
		return core.Invalid("transition", "modo di transizione non valido: %q", r.Default)
	}
	for k, v := range r.Phases {
		if !validMode(v) {
			return core.Invalid("transition", "modo di transizione non valido per la fase %q: %q", k, v)
		}
	}
	return nil
}

// DefaultTransitionRule è la regola predefinita, dalla versione in vigore (prev) alla bozza (next):
//   - le fasi iniziali (categoria «da fare», sul percorso principale) passano alla versione nuova;
//   - passano anche le fasi, presenti in entrambe le versioni, di cui la bozza cambia i passaggi in
//     uscita (ChangedExits): chi è fermo lì vede subito i passaggi nuovi (es. «Riprendi» da Ritirata);
//   - le altre restano dove sono.
//
// Il modo vale per nome di fase, quindi anche per le richieste ferme su versioni più vecchie. Una fase
// che la bozza non ha più non diventa «auto» per le uscite; se è iniziale resta «auto» come prima e
// l'anteprima la segna «manuale» (Missing). Con next nil contano solo le fasi iniziali.
func DefaultTransitionRule(prev, next *core.Workflow) TransitionRule {
	r := TransitionRule{Default: ModeStay, Phases: map[string]string{}}
	if prev == nil {
		return r
	}
	for _, p := range prev.Phases {
		if p.Category == "todo" && !p.OffPath {
			r.Phases[p.Name] = ModeAuto
		} else {
			r.Phases[p.Name] = ModeStay
		}
	}
	for _, name := range ChangedExits(prev, next) {
		r.Phases[name] = ModeAuto
	}
	return r
}

// ChangedExits elenca le fasi presenti in entrambe le versioni (con il nome che hanno in prev) i cui
// passaggi in uscita cambiano da prev a next. Un passaggio esce dalla fase se la cita in From, o se
// parte da «*» e la fase non è terminale (come nel motore); non conta quello che torna nella fase.
//
// Conta ciò che decide chi può uscire, a quali condizioni e dove si arriva: destinazione, ruoli,
// passaggio di sistema, condizione (when), controlli (chiave più condizione e controllo del codice di
// ciascuno), requisiti, approvazione e commento obbligatorio. Non contano l'etichetta del passaggio né
// il nome o il messaggio di un controllo: cambiano le parole, non il percorso, e da soli non bastano a
// spostare richieste. Il confronto non dipende dall'ordine dei passaggi, dei ruoli o dei controlli, né
// dalle maiuscole dei nomi di fase.
func ChangedExits(prev, next *core.Workflow) []string {
	if prev == nil || next == nil {
		return nil
	}
	var out []string
	for _, p := range prev.Phases {
		i := slices.IndexFunc(next.Phases, func(n core.Phase) bool { return strings.EqualFold(n.Name, p.Name) })
		if i < 0 {
			continue
		}
		if !slices.Equal(exitSignatures(prev, p), exitSignatures(next, next.Phases[i])) {
			out = append(out, p.Name)
		}
	}
	return out
}

// exitSignatures descrive i passaggi in uscita dalla fase come testi ordinati, confrontabili tra versioni.
func exitSignatures(w *core.Workflow, p core.Phase) []string {
	from := core.State{Name: p.Name, Category: p.Category}
	sorted := func(in []string) []string {
		c := make([]string, len(in))
		for i, v := range in {
			c[i] = strings.TrimSpace(v)
		}
		slices.Sort(c)
		return c
	}
	var out []string
	for _, t := range w.Transitions {
		if !t.StartsFrom(from) {
			continue
		}
		gates := make([]string, 0, len(t.Gates))
		for _, k := range t.Gates {
			g := k
			if j := slices.IndexFunc(w.Gates, func(x core.Gate) bool { return x.Key == k }); j >= 0 {
				g += "=" + strings.TrimSpace(w.Gates[j].Condition) + "|" + w.Gates[j].Check
			}
			gates = append(gates, g)
		}
		sig, _ := json.Marshal([]any{
			strings.ToLower(strings.TrimSpace(t.To)), sorted(t.Roles), t.System, strings.TrimSpace(t.When),
			sorted(gates), sorted(t.Requires), t.Approval, t.CommentRequired, t.Confirm, t.Back,
		})
		out = append(out, string(sig))
	}
	slices.Sort(out)
	return out
}

// Lifecycle ricava lo stato di una versione dalla colonna di stato e dalle date.
func Lifecycle(status string, from, to, deprecated *time.Time, now time.Time) string {
	switch status {
	case "draft":
		return LifeDraft
	case "scheduled":
		return LifeScheduled
	case "published":
		if to != nil && !to.After(now) {
			return LifeConcluded
		}
		return LifeInForce
	case "superseded":
		switch {
		case deprecated == nil:
			return LifeWithdrawn
		case to != nil && !to.After(now):
			return LifeConcluded
		}
		return LifeDeprecated
	}
	return status
}

// ParseVigoreDate legge una data di vigore: RFC 3339 oppure solo il giorno (AAAA-MM-GG, a mezzanotte
// ora italiana). Vuoto = nessuna data.
func ParseVigoreDate(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return &t, nil
	}
	loc, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		loc = time.UTC
	}
	t, err := time.ParseInLocation("2006-01-02", s, loc)
	if err != nil {
		return nil, core.Invalid("effective_from", "data non valida: usa AAAA-MM-GG")
	}
	return &t, nil
}

// PublishInput è la pubblicazione di una bozza.
type PublishInput struct {
	Notes string `json:"notes"`
	// EffectiveFrom: entrata in vigore (vuoto o passata = subito).
	EffectiveFrom *time.Time `json:"-"`
	EffectiveTo   *time.Time `json:"-"`
	// Transition: regola per le richieste già avviate. Assente = nessuno spostamento (comportamento storico).
	Transition *TransitionRule `json:"transition,omitempty"`
}

// TransitionGroup è un gruppo di richieste: stessa versione di partenza, stessa fase.
type TransitionGroup struct {
	FromVersion int    `json:"from_version"`
	Phase       string `json:"phase"`
	Count       int    `json:"count"`
	Mode        string `json:"mode"` // auto | stay | manual (effettivo)
	TargetPhase string `json:"target_phase,omitempty"`
	// Missing: la regola dice «auto» ma la versione nuova non ha la fase; il gruppo passa a «manuale».
	Missing bool `json:"missing,omitempty"`
}

// TransitionPlan è l'anteprima (o l'esito) della regola di transizione.
type TransitionPlan struct {
	ToVersion int               `json:"to_version"`
	Rule      TransitionRule    `json:"rule"`
	Groups    []TransitionGroup `json:"groups"`
	Total     int               `json:"total"`
	Auto      int               `json:"auto"`
	Stay      int               `json:"stay"`
	Manual    int               `json:"manual"`
}

// PublishPreview è l'anteprima di una pubblicazione.
type PublishPreview struct {
	Version       int            `json:"version"`
	Immediate     bool           `json:"immediate"`
	EffectiveFrom time.Time      `json:"effective_from"`
	EffectiveTo   *time.Time     `json:"effective_to,omitempty"`
	InForce       int            `json:"in_force"`  // versione oggi in vigore (0 = nessuna)
	Withdrawn     int            `json:"withdrawn"` // versione programmata che questa sostituirebbe (0 = nessuna)
	Plan          TransitionPlan `json:"plan"`
	Problems      []core.Problem `json:"problems"`
	// ExitsChanged: fasi di cui la bozza cambia i passaggi in uscita rispetto alla versione in vigore
	// (ChangedExits); la regola predefinita le fa passare alla versione nuova.
	ExitsChanged []string `json:"exits_changed"`
}

// PhaseMove dice quante richieste ferme in una fase (su versioni già pubblicate) passerebbero alla
// versione nuova perché la bozza ne cambia i passaggi in uscita.
type PhaseMove struct {
	Phase string `json:"phase"`
	Count int    `json:"count"`
}

// MovesOnPublish calcola, per la definizione in modifica, le fasi con le uscite cambiate rispetto alla
// versione in vigore e quante richieste vi sono ferme su qualunque versione pubblicata (in vigore o
// precedente). Serve all'editor per avvisare prima di pubblicare; una definizione illeggibile non ne ha.
func (s *Service) MovesOnPublish(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, raw []byte) ([]PhaseMove, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	out := []PhaseMove{}
	next, err := DecodeDefinition(raw)
	if err != nil {
		return out, nil
	}
	cur, err := processsql.New(tx).PublishedVersionOfProcess(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	prev, err := core.LoadVersion(ctx, tx, cur.ID)
	if err != nil {
		return nil, err
	}
	changed := ChangedExits(prev, next)
	if len(changed) == 0 {
		return out, nil
	}
	rows, err := elementsql.New(tx).CountElementsByPhase(ctx, id)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, r := range rows {
		counts[strings.ToLower(r.Phase)] += int(r.Total)
	}
	for _, p := range changed {
		if c := counts[strings.ToLower(p)]; c > 0 {
			out = append(out, PhaseMove{Phase: p, Count: c})
		}
	}
	return out, nil
}

// defaultRule è la regola proposta: se cambiano nomi di fase passano tutti alla versione nuova, perché le
// regole sui dati seguono i nomi nuovi.
func defaultRule(prev, next *core.Workflow, changes VersionChanges) TransitionRule {
	if len(changes.phases()) > 0 {
		return TransitionRule{Default: ModeAuto, Phases: map[string]string{}}
	}
	return DefaultTransitionRule(prev, next)
}

// enterForce mette in vigore ciò che accompagna una versione appena diventata quella corrente.
func (s *Service) enterForce(ctx context.Context, tx pgx.Tx, actor core.Actor, processID, typeID string, changes VersionChanges) error {
	if changes.empty() {
		return nil
	}
	t, err := core.LoadTypeByID(ctx, tx, typeID)
	if err != nil {
		return err
	}
	if err := s.remapPhases(ctx, tx, processID, t, changes.phases()); err != nil {
		return err
	}
	return s.applyChanges(ctx, tx, actor, processID, t, changes)
}

func (s *Service) transitionPlan(ctx context.Context, tx pgx.Tx, processID, excludeVersionID string, toNumber int, target *core.Workflow, rule TransitionRule, phases map[string]string) (*TransitionPlan, error) {
	rows, err := elementsql.New(tx).ListTransitionGroups(ctx, elementsql.ListTransitionGroupsParams{
		ProcessID: processID, ExcludeVersionID: sqlval.OptionalString(excludeVersionID)})
	if err != nil {
		return nil, err
	}
	plan := &TransitionPlan{ToVersion: toNumber, Rule: rule, Groups: []TransitionGroup{}}
	for _, r := range rows {
		tg := TransitionGroup{FromVersion: int(r.Number), Phase: r.Phase, Count: int(r.Total)}
		tg.Mode = rule.ModeOf(tg.Phase)
		if tg.Mode == ModeAuto {
			// Una fase rinominata o tolta porta i suoi elementi in quella che ne ha preso il posto.
			name := cmp.Or(phases[strings.ToLower(tg.Phase)], tg.Phase)
			for _, p := range target.Phases {
				if strings.EqualFold(p.Name, name) {
					tg.TargetPhase = p.Name
				}
			}
			if tg.TargetPhase == "" {
				tg.Mode, tg.Missing = ModeManual, true
			}
		}
		plan.Total += tg.Count
		switch tg.Mode {
		case ModeAuto:
			plan.Auto += tg.Count
		case ModeManual:
			plan.Manual += tg.Count
		default:
			plan.Stay += tg.Count
		}
		plan.Groups = append(plan.Groups, tg)
	}
	return plan, nil
}

// ApplyTransition sposta le richieste dei gruppi «auto» sulla versione che entra in vigore.
func (s *Service) ApplyTransition(ctx context.Context, tx pgx.Tx, actor core.Actor, processID, typeID, toID string, toNumber int, rule TransitionRule) (*TransitionPlan, error) {
	target, err := core.LoadVersion(ctx, tx, toID)
	if err != nil {
		return nil, err
	}
	changes, err := draftChanges(ctx, tx, toID)
	if err != nil {
		return nil, err
	}
	plan, err := s.transitionPlan(ctx, tx, processID, toID, toNumber, target, rule, changes.phases())
	if err != nil {
		return nil, err
	}
	var move []MigrationGroup
	for _, g := range plan.Groups {
		if g.Mode == ModeAuto {
			move = append(move, MigrationGroup{FromVersion: g.FromVersion, Phase: g.Phase, Count: g.Count, TargetPhase: g.TargetPhase, OK: true})
		}
	}
	if err := s.moveGroups(ctx, tx, actor, processID, typeID, toID, toNumber, target, move); err != nil {
		return nil, err
	}
	err = AuditProcess(ctx, tx, actor, "process.transition", processID, map[string]any{
		"to_version": toNumber, "auto": plan.Auto, "stay": plan.Stay, "manual": plan.Manual, "groups": plan.Groups})
	return plan, err
}

// publishVersion rende la bozza una versione pubblicata: subito, oppure programmata.
func (s *Service) publishVersion(ctx context.Context, tx pgx.Tx, actor core.Actor, processID, typeID, vid string, number int, in PublishInput, changes VersionChanges) error {
	q := elementsql.New(tx)
	now, err := q.DatabaseNow(ctx)
	if err != nil {
		return err
	}
	from := now
	if in.EffectiveFrom != nil && in.EffectiveFrom.After(now) {
		from = *in.EffectiveFrom
	}
	if in.EffectiveTo != nil && !in.EffectiveTo.After(from) {
		return core.Invalid("effective_to", "la data di fine deve essere dopo quella di entrata in vigore")
	}
	if in.Transition == nil && len(changes.phases()) > 0 {
		// Chi resta in una fase con il nome di prima perderebbe le regole sui dati, che seguono il nome nuovo.
		all := TransitionRule{Default: ModeAuto, Phases: map[string]string{}}
		in.Transition = &all
	}
	var rule []byte
	if in.Transition != nil {
		if err := in.Transition.Check(); err != nil {
			return err
		}
		rule, _ = json.Marshal(in.Transition)
	}
	immediate := !from.After(now)
	// Una nuova pubblicazione sostituisce la versione ancora programmata.
	if err := q.SupersedeScheduledVersions(ctx, processID); err != nil {
		return err
	}
	status := "scheduled"
	if immediate {
		status = "published"
		if err := q.SupersedePublishedVersions(ctx, elementsql.SupersedePublishedVersionsParams{ProcessID: processID, DeprecatedAt: &from}); err != nil {
			return err
		}
	}
	if err := q.SetVersionPublication(ctx, elementsql.SetVersionPublicationParams{ID: vid, Status: status, MemberID: sqlval.OptionalString(actor.MemberID),
		EffectiveFrom: &from, EffectiveTo: in.EffectiveTo, Transition: rule}); err != nil {
		return err
	}
	if err := processsql.New(tx).TouchProcessDefinition(ctx, processID); err != nil {
		return err
	}
	if err := AuditProcess(ctx, tx, actor, "process.publish", processID, map[string]any{
		"version": number, "version_id": vid, "effective_from": from, "effective_to": in.EffectiveTo, "scheduled": !immediate}); err != nil {
		return err
	}
	if !immediate {
		return nil
	}
	if err := s.enterForce(ctx, tx, actor, processID, typeID, changes); err != nil {
		return err
	}
	if in.Transition != nil {
		_, err := s.ApplyTransition(ctx, tx, actor, processID, typeID, vid, number, *in.Transition)
		return err
	}
	return nil
}

// PreviewPublish dice che cosa farebbe la pubblicazione della bozza: da quando vale, quale versione
// sostituisce e, per fase, quante richieste migrano, restano o vanno spostate a mano.
// Senza regola in input propone quella predefinita.
func (s *Service) PreviewPublish(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, in PublishInput) (*PublishPreview, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, typeID, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	draft, err := processsql.New(tx).DraftVersion(ctx, id)
	vid, number, raw := draft.ID, int(draft.Number), draft.Definition
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.Invalid("draft", "non c'è nessuna bozza da pubblicare")
	}
	if err != nil {
		return nil, err
	}
	w, err := DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	out := &PublishPreview{Version: number, Problems: Validate(w)}
	changes, err := draftChanges(ctx, tx, vid)
	if err != nil {
		return nil, err
	}
	refs, err := s.validateRefs(ctx, tx, w, typeID, changes)
	if err != nil {
		return nil, err
	}
	out.Problems = append(out.Problems, refs...)
	q := elementsql.New(tx)
	now, err := q.DatabaseNow(ctx)
	if err != nil {
		return nil, err
	}
	out.EffectiveFrom = now
	if in.EffectiveFrom != nil && in.EffectiveFrom.After(now) {
		out.EffectiveFrom = *in.EffectiveFrom
	}
	out.Immediate = !out.EffectiveFrom.After(now)
	out.EffectiveTo = in.EffectiveTo
	if in.EffectiveTo != nil && !in.EffectiveTo.After(out.EffectiveFrom) {
		return nil, core.Invalid("effective_to", "la data di fine deve essere dopo quella di entrata in vigore")
	}
	// Senza una versione in vigore o programmata le righe mancano: i numeri restano 0.
	cur, curErr := processsql.New(tx).PublishedVersionOfProcess(ctx, id)
	out.InForce = int(cur.Number)
	scheduled, _ := q.ScheduledVersionNumber(ctx, id)
	out.Withdrawn = int(scheduled)
	var prev *core.Workflow
	if curErr == nil {
		if prev, err = core.LoadVersion(ctx, tx, cur.ID); err != nil {
			return nil, err
		}
	}
	out.ExitsChanged = ChangedExits(prev, w)
	if out.ExitsChanged == nil {
		out.ExitsChanged = []string{}
	}
	var rule TransitionRule
	if in.Transition != nil {
		rule = *in.Transition
		if err := rule.Check(); err != nil {
			return nil, err
		}
	} else {
		rule = defaultRule(prev, w, changes)
	}
	plan, err := s.transitionPlan(ctx, tx, id, vid, number, w, rule, changes.phases())
	if err != nil {
		return nil, err
	}
	out.Plan = *plan
	return out, nil
}

// ---------------------------------------------------------------------------------------------
// Guide allegate

// ---------------------------------------------------------------------------------------------
// Avviso di versione deprecata

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/telemetry"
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
		return invalid("transition", "modo di transizione non valido: %q", r.Default)
	}
	for k, v := range r.Phases {
		if !validMode(v) {
			return invalid("transition", "modo di transizione non valido per la fase %q: %q", k, v)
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
func DefaultTransitionRule(prev, next *Workflow) TransitionRule {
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
func ChangedExits(prev, next *Workflow) []string {
	if prev == nil || next == nil {
		return nil
	}
	var out []string
	for _, p := range prev.Phases {
		i := slices.IndexFunc(next.Phases, func(n Phase) bool { return strings.EqualFold(n.Name, p.Name) })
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
func exitSignatures(w *Workflow, p Phase) []string {
	from := State{Name: p.Name, Category: p.Category}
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
		if !t.startsFrom(from) {
			continue
		}
		gates := make([]string, 0, len(t.Gates))
		for _, k := range t.Gates {
			g := k
			if j := slices.IndexFunc(w.Gates, func(x Gate) bool { return x.Key == k }); j >= 0 {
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
		return nil, invalid("effective_from", "data non valida: usa AAAA-MM-GG")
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
	Problems      []Problem      `json:"problems"`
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
func (s *Service) MovesOnPublish(ctx context.Context, tx pgx.Tx, actor Actor, ref string, raw []byte) ([]PhaseMove, error) {
	if err := requireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := resolveProcess(ctx, tx, ref)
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
	prev, err := loadVersion(ctx, tx, cur.ID)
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

func (s *Service) transitionPlan(ctx context.Context, tx pgx.Tx, processID, excludeVersionID string, toNumber int, target *Workflow, rule TransitionRule) (*TransitionPlan, error) {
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
			for _, p := range target.Phases {
				if strings.EqualFold(p.Name, tg.Phase) {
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

// applyTransition sposta le richieste dei gruppi «auto» sulla versione che entra in vigore.
func (s *Service) applyTransition(ctx context.Context, tx pgx.Tx, actor Actor, processID, typeID, toID string, toNumber int, rule TransitionRule) (*TransitionPlan, error) {
	target, err := loadVersion(ctx, tx, toID)
	if err != nil {
		return nil, err
	}
	plan, err := s.transitionPlan(ctx, tx, processID, toID, toNumber, target, rule)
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
	err = auditProcess(ctx, tx, actor, "process.transition", processID, map[string]any{
		"to_version": toNumber, "auto": plan.Auto, "stay": plan.Stay, "manual": plan.Manual, "groups": plan.Groups})
	return plan, err
}

// publishVersion rende la bozza una versione pubblicata: subito, oppure programmata.
func (s *Service) publishVersion(ctx context.Context, tx pgx.Tx, actor Actor, processID, typeID, vid string, number int, in PublishInput) error {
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
		return invalid("effective_to", "la data di fine deve essere dopo quella di entrata in vigore")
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
	if err := auditProcess(ctx, tx, actor, "process.publish", processID, map[string]any{
		"version": number, "version_id": vid, "effective_from": from, "effective_to": in.EffectiveTo, "scheduled": !immediate}); err != nil {
		return err
	}
	if immediate && in.Transition != nil {
		_, err := s.applyTransition(ctx, tx, actor, processID, typeID, vid, number, *in.Transition)
		return err
	}
	return nil
}

// PreviewPublish dice che cosa farebbe la pubblicazione della bozza: da quando vale, quale versione
// sostituisce e, per fase, quante richieste migrano, restano o vanno spostate a mano.
// Senza regola in input propone quella predefinita.
func (s *Service) PreviewPublish(ctx context.Context, tx pgx.Tx, actor Actor, ref string, in PublishInput) (*PublishPreview, error) {
	if err := requireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, typeID, err := resolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	draft, err := processsql.New(tx).DraftVersion(ctx, id)
	vid, number, raw := draft.ID, int(draft.Number), draft.Definition
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, invalid("draft", "non c'è nessuna bozza da pubblicare")
	}
	if err != nil {
		return nil, err
	}
	w, err := DecodeDefinition(raw)
	if err != nil {
		return nil, err
	}
	out := &PublishPreview{Version: number, Problems: Validate(w)}
	refs, err := s.validateRefs(ctx, tx, w, typeID)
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
		return nil, invalid("effective_to", "la data di fine deve essere dopo quella di entrata in vigore")
	}
	// Senza una versione in vigore o programmata le righe mancano: i numeri restano 0.
	cur, curErr := processsql.New(tx).PublishedVersionOfProcess(ctx, id)
	out.InForce = int(cur.Number)
	scheduled, _ := q.ScheduledVersionNumber(ctx, id)
	out.Withdrawn = int(scheduled)
	var prev *Workflow
	if curErr == nil {
		if prev, err = loadVersion(ctx, tx, cur.ID); err != nil {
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
		rule = DefaultTransitionRule(prev, w)
	}
	plan, err := s.transitionPlan(ctx, tx, id, vid, number, w, rule)
	if err != nil {
		return nil, err
	}
	out.Plan = *plan
	return out, nil
}

// ActivateDue porta in vigore le versioni programmate la cui data è arrivata: la precedente diventa
// deprecata e le richieste dei gruppi «auto» migrano (con storia e audit). È idempotente: una versione
// già attivata non è più «programmata». Restituisce quante versioni sono entrate in vigore.
func (s *Service) ActivateDue(ctx context.Context, tx pgx.Tx) (int, error) {
	q := elementsql.New(tx)
	list, err := q.ListDueVersions(ctx)
	if err != nil || len(list) == 0 {
		return 0, err
	}
	sys := Actor{Permissions: []string{"*"}}
	for _, d := range list {
		if err := q.SupersedePublishedVersions(ctx, elementsql.SupersedePublishedVersionsParams{ProcessID: d.ProcessID, DeprecatedAt: d.EffectiveFrom}); err != nil {
			return 0, err
		}
		if err := q.PublishVersion(ctx, d.ID); err != nil {
			return 0, err
		}
		if err := processsql.New(tx).TouchProcessDefinition(ctx, d.ProcessID); err != nil {
			return 0, err
		}
		if err := auditProcess(ctx, tx, sys, "process.activate", d.ProcessID, map[string]any{"version": int(d.Number), "version_id": d.ID}); err != nil {
			return 0, err
		}
		if len(d.Transition) > 0 {
			var rule TransitionRule
			if err := json.Unmarshal(d.Transition, &rule); err != nil {
				return 0, err
			}
			if _, err := s.applyTransition(ctx, tx, sys, d.ProcessID, d.TypeID, d.ID, int(d.Number), rule); err != nil {
				return 0, err
			}
		}
	}
	return len(list), nil
}

// RunVersions porta in vigore le versioni programmate a intervalli, finché ctx non è chiuso.
func (s *Service) RunVersions(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Minute
	}
	run := func() {
		finish := telemetry.Job(ctx, "versions")
		n, err := s.ActivateAllDue(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("entrata in vigore delle versioni dei processi", "error", err)
		} else if n > 0 {
			log.Info("versioni dei processi entrate in vigore", "count", n)
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// ActivateAllDue controlla i tenant che hanno una versione la cui data è arrivata. Solo l'elenco
// passa dal ruolo di piattaforma.
func (s *Service) ActivateAllDue(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := elementsql.New(d.Owner).ListTenantsWithDueVersions(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := s.ActivateDue(ctx, tx)
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// InForcePatch cambia le date di una versione già pubblicata.
type InForcePatch struct {
	From    *time.Time // solo per una versione programmata
	To      *time.Time
	ClearTo bool
}

// InForceSet cambia la data di entrata in vigore di una versione programmata e la data di fine di una
// versione pubblicata (il contenuto resta immutabile).
func (s *Service) InForceSet(ctx context.Context, tx pgx.Tx, actor Actor, ref string, number int, p InForcePatch) (*ProcessInfo, error) {
	if err := requireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := resolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	q := elementsql.New(tx)
	ver, err := q.LockVersionByNumber(ctx, elementsql.LockVersionByNumberParams{ProcessID: id, Number: int32(number)})
	vid, status, to := ver.ID, ver.Status, ver.EffectiveTo
	var from time.Time
	if ver.EffectiveFrom != nil {
		from = *ver.EffectiveFrom
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status == "draft" {
		return nil, invalid("number", "la bozza non ha date: si impostano pubblicando")
	}
	if p.From != nil {
		if status != "scheduled" {
			return nil, invalid("effective_from", "l'entrata in vigore si cambia solo prima che arrivi")
		}
		now, err := q.DatabaseNow(ctx)
		if err != nil {
			return nil, err
		}
		if !p.From.After(now) {
			return nil, invalid("effective_from", "la nuova data deve essere futura")
		}
		from = *p.From
	}
	if p.To != nil {
		to = p.To
	}
	if p.ClearTo {
		to = nil
	}
	if to != nil && !to.After(from) {
		return nil, invalid("effective_to", "la data di fine deve essere dopo quella di entrata in vigore")
	}
	if err := q.SetVersionValidity(ctx, elementsql.SetVersionValidityParams{ID: vid, EffectiveFrom: &from, EffectiveTo: to}); err != nil {
		return nil, err
	}
	if err := auditProcess(ctx, tx, actor, "process.validity", id, map[string]any{"version": number, "effective_from": from, "effective_to": to}); err != nil {
		return nil, err
	}
	return s.GetProcess(ctx, tx, actor, id)
}

// ---------------------------------------------------------------------------------------------
// Guide allegate

// Guide è un riferimento utile a chi lavora sulla richiesta: un documento, un link o una pagina Knowledge.
type Guide struct {
	ID       string  `json:"id"`
	Phase    *string `json:"phase"` // null = guida dell'intero processo
	Kind     string  `json:"kind"`  // document | link | knowledge
	Title    string  `json:"title"`
	Target   string  `json:"target"` // indirizzo, oppure chiave della pagina Knowledge
	Position int     `json:"position"`
}

// GuideInput crea o modifica una guida.
type GuideInput struct {
	Phase    *string `json:"phase"`
	Kind     string  `json:"kind"`
	Title    string  `json:"title"`
	Target   string  `json:"target"`
	Position *int    `json:"position"`
}

// Guides elenca le guide del processo (la lettura è di tutti, dentro il tenant).
func (s *Service) Guides(ctx context.Context, tx pgx.Tx, ref string) ([]Guide, error) {
	id, _, err := resolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	return guidesOf(ctx, tx, id)
}

func guidesOf(ctx context.Context, tx pgx.Tx, processID string) ([]Guide, error) {
	rows, err := elementsql.New(tx).ListProcessGuides(ctx, processID)
	if err != nil {
		return nil, err
	}
	list := make([]Guide, len(rows))
	for i, r := range rows {
		list[i] = Guide{ID: r.ID, Phase: r.Phase, Kind: r.Kind, Title: r.Title, Target: r.Target, Position: int(r.Position)}
	}
	return list, nil
}

// GuidesFor sono le guide che servono a chi lavora in una fase: quelle della fase e quelle di tutto il processo.
func (s *Service) GuidesFor(ctx context.Context, tx pgx.Tx, processID, phase string) ([]Guide, error) {
	all, err := guidesOf(ctx, tx, processID)
	if err != nil {
		return nil, err
	}
	out := []Guide{}
	for _, g := range all {
		if g.Phase == nil || strings.EqualFold(*g.Phase, phase) {
			out = append(out, g)
		}
	}
	return out, nil
}

func (in *GuideInput) check(ctx context.Context, tx pgx.Tx, processID string) error {
	in.Title, in.Target = strings.TrimSpace(in.Title), strings.TrimSpace(in.Target)
	if !slices.Contains([]string{"document", "link", "knowledge"}, in.Kind) {
		return invalid("kind", "tipo di guida non valido: documento, link o pagina Knowledge")
	}
	if in.Title == "" || len([]rune(in.Title)) > 200 {
		return invalid("title", "il titolo è obbligatorio (fino a 200 caratteri)")
	}
	if in.Target == "" || len(in.Target) > 2000 {
		return invalid("target", "la destinazione è obbligatoria")
	}
	if in.Kind == "knowledge" {
		if strings.ContainsAny(in.Target, " /?#\\") {
			return invalid("target", "indica la chiave della pagina Knowledge, per esempio DOC-12")
		}
	} else if !(strings.HasPrefix(in.Target, "https://") || strings.HasPrefix(in.Target, "http://") || (strings.HasPrefix(in.Target, "/") && !strings.HasPrefix(in.Target, "//"))) {
		return invalid("target", "l'indirizzo deve iniziare con https://, http:// o /")
	}
	if in.Phase != nil {
		ph := strings.TrimSpace(*in.Phase)
		if ph == "" {
			in.Phase = nil
		} else {
			in.Phase = &ph
			ok, err := elementsql.New(tx).GuidePhaseExists(ctx, elementsql.GuidePhaseExistsParams{ProcessID: processID, Phase: ph})
			if err != nil {
				return err
			}
			if !ok {
				return invalid("phase", "il processo non ha una fase %q", ph)
			}
		}
	}
	return nil
}

// CreateGuide allega una guida al processo o a una sua fase.
func (s *Service) CreateGuide(ctx context.Context, tx pgx.Tx, actor Actor, ref string, in GuideInput) (*Guide, error) {
	if err := requireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := resolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if err := in.check(ctx, tx, id); err != nil {
		return nil, err
	}
	q := elementsql.New(tx)
	pos := 0
	if in.Position != nil {
		pos = *in.Position
	} else {
		next, err := q.NextGuidePosition(ctx, id)
		if err != nil {
			return nil, err
		}
		pos = int(next)
	}
	g := &Guide{Phase: in.Phase, Kind: in.Kind, Title: in.Title, Target: in.Target, Position: pos}
	if g.ID, err = q.InsertGuide(ctx, elementsql.InsertGuideParams{ProcessID: id, Phase: in.Phase, Kind: in.Kind, Title: in.Title,
		Target: in.Target, Position: int32(pos), MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	return g, auditProcess(ctx, tx, actor, "process.guide.add", id, map[string]any{"guide": g.ID, "kind": g.Kind})
}

// UpdateGuide sostituisce i dati di una guida.
func (s *Service) UpdateGuide(ctx context.Context, tx pgx.Tx, actor Actor, ref, guideID string, in GuideInput) (*Guide, error) {
	if err := requireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := resolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if err := in.check(ctx, tx, id); err != nil {
		return nil, err
	}
	row, err := elementsql.New(tx).UpdateGuide(ctx, elementsql.UpdateGuideParams{ProcessID: id, GuideID: guideID, Phase: in.Phase,
		Kind: in.Kind, Title: in.Title, Target: in.Target, Position: optionalInt32(in.Position)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g := &Guide{ID: row.ID, Phase: row.Phase, Kind: row.Kind, Title: row.Title, Target: row.Target, Position: int(row.Position)}
	return g, auditProcess(ctx, tx, actor, "process.guide.update", id, map[string]any{"guide": g.ID})
}

// DeleteGuide toglie una guida.
func (s *Service) DeleteGuide(ctx context.Context, tx pgx.Tx, actor Actor, ref, guideID string) error {
	if err := requireProcess(ctx, tx, actor, ref); err != nil {
		return err
	}
	id, _, err := resolveProcess(ctx, tx, ref)
	if err != nil {
		return err
	}
	removed, err := elementsql.New(tx).DeleteGuide(ctx, elementsql.DeleteGuideParams{ProcessID: id, GuideID: guideID})
	if err != nil {
		return err
	}
	if removed == 0 {
		return ErrNotFound
	}
	return auditProcess(ctx, tx, actor, "process.guide.remove", id, map[string]any{"guide": guideID})
}

// ---------------------------------------------------------------------------------------------
// Avviso di versione deprecata

// VersionNotice avvisa chi lavora su una richiesta ancora su una versione sostituita.
type VersionNotice struct {
	Kind           string     `json:"kind"` // deprecated
	ProcessKey     string     `json:"process_key"`
	ProcessName    string     `json:"process_name"`
	Version        int        `json:"version"`         // quella della richiesta
	CurrentVersion int        `json:"current_version"` // quella in vigore
	Since          time.Time  `json:"since"`
	EndsAt         *time.Time `json:"ends_at,omitempty"`
	// PhaseExists: la fase attuale esiste anche nella versione in vigore (la migrazione è diretta).
	PhaseExists bool `json:"phase_exists"`
	// CanMigrate: chi guarda può chiedere la migrazione (amministratore di processo); gli altri la chiedono a lui.
	CanMigrate bool `json:"can_migrate"`
	// Owners: nomi di chi è responsabile del processo (gruppi o persone); vuoto = l'amministratore.
	Owners []string `json:"owners"`
}

// VersionNoticeOf restituisce l'avviso per l'elemento, o nil se è sulla versione in vigore (o senza processo).
func (s *Service) VersionNoticeOf(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) (*VersionNotice, error) {
	if el.ProcessVersionID == nil {
		return nil, nil
	}
	n := &VersionNotice{Kind: "deprecated", Owners: []string{}}
	row, err := elementsql.New(tx).VersionNoticeRow(ctx, *el.ProcessVersionID)
	if err != nil {
		return nil, err
	}
	processID, status, since := row.ID, row.Status, row.DeprecatedAt
	n.ProcessKey, n.ProcessName, n.Version, n.EndsAt = row.Key, row.Name, int(row.Number), row.EffectiveTo
	if status != "superseded" || since == nil || since.After(time.Now()) {
		return nil, nil
	}
	n.Since = *since
	if n.CanMigrate, err = canProcessKey(ctx, tx, actor, n.ProcessKey); err != nil {
		return nil, err
	}
	if n.Owners, err = ConfigOwnerNames(ctx, tx, AreaProcesses, KindProcess, n.ProcessKey); err != nil {
		return nil, err
	}
	published, err := processsql.New(tx).PublishedVersionOfProcess(ctx, processID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n.CurrentVersion = int(published.Number)
	cur, err := loadVersion(ctx, tx, published.ID)
	if err != nil {
		return nil, err
	}
	for _, p := range cur.Phases {
		if strings.EqualFold(p.Name, el.State) {
			n.PhaseExists = true
		}
	}
	return n, nil
}

// GuideProcessOf dà l'id del processo dell'elemento (vuoto se non ne ha uno).
func (s *Service) GuideProcessOf(ctx context.Context, tx pgx.Tx, el *Element) (string, error) {
	if el.ProcessVersionID == nil {
		return "", nil
	}
	id, err := elementsql.New(tx).ProcessIDOfVersion(ctx, *el.ProcessVersionID)
	if err != nil {
		return "", fmt.Errorf("processo dell'elemento: %w", err)
	}
	return id, nil
}

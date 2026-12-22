package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/processsql"
	"regia/internal/engine/internal/visibilitysql"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// TransitionOpts: System = la richiesta viene dal motore (es. esito di un'approvazione),
// non da una persona; solo così si eseguono le transizioni marcate "system".
type TransitionOpts struct {
	System bool
	// Rule: la richiesta viene dall'azione «cambia fase» di una regola (automation_actions.go).
	// Vale come una persona (niente passaggi di sistema; condizioni, gate, campi obbligatori e
	// motivazione come sempre) ma con l'autorità della versione pubblicata del processo: non
	// servono i ruoli del passaggio né i permessi di chi ha causato l'evento.
	Rule bool
	// Override: chi amministra l'organizzazione scavalca d'ufficio i controlli non superati (cancelli,
	// campi obbligatori della fase, blocchi dei moduli) con la motivazione (ufficio.go). Senza, anche
	// l'amministratore riceve l'errore del cancello: scavalcarlo è una scelta esplicita.
	Override bool
}

// Transition porta l'elemento nello stato "to" se il workflow lo consente.
// Controlli, nell'ordine: transizione esistente, autorizzazione (ruoli stakeholder
// o element.write), commento obbligatorio, guardie dei moduli. Poi stato, attività,
// audit e reazioni dei moduli, tutto nella stessa transazione.
func (s *Service) Transition(ctx context.Context, tx pgx.Tx, actor Actor, elementID, to, comment string, o TransitionOpts) (*Element, error) {
	el, err := s.lockForTransition(ctx, tx, actor, elementID, o)
	if err != nil {
		return nil, err
	}
	fl, err := s.flowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	from, ok := findStateByID(fl.states, sqlval.Deref(el.StateID))
	if !ok {
		return nil, invalid("state", "l'elemento non ha uno stato valido per il suo processo")
	}
	lf := &lazyFacts{s: s, el: el}
	list, err := resolveBack(ctx, tx, el, fl, from)
	if err != nil {
		return nil, err
	}
	tr, err := s.pickTransition(ctx, tx, fl, lf, list, from, to, o)
	if err != nil {
		return nil, err
	}
	override, err := s.authorizeTransition(ctx, tx, actor, el, tr, o)
	if err != nil {
		return nil, err
	}
	comment = strings.TrimSpace(comment)
	if tr.CommentRequired && comment == "" {
		return nil, Required("comment", "per questo passaggio serve una motivazione")
	}
	gates, err := s.checkGates(ctx, tx, el, fl.w, tr, lf)
	if err != nil {
		return nil, err
	}
	failed := failedGateMessages(gates)
	target, ok := findState(fl.states, tr.To)
	if !ok {
		return nil, NotFound("to", "", "stato %q inesistente", tr.To)
	}
	warnings, gates, failed, err := s.personNotices(ctx, tx, el, fl, from, target, tr, comment, gates, failed, o)
	if err != nil {
		return nil, err
	}
	if failed, err = s.phaseChecks(ctx, tx, el, fl, tr, target, lf, o, failed); err != nil {
		return nil, err
	}
	overridden, comment, err := overriddenChecks(ctx, actor, o, failed, comment)
	if err != nil {
		return nil, err
	}
	if err := writeState(ctx, tx, el.ID, target, actor.MemberID); err != nil {
		return nil, err
	}
	done := transitionDone{from: from, target: target, comment: comment, warnings: warnings, gates: gates,
		override: override, overridden: overridden}
	if err := s.recordTransition(ctx, tx, actor, el, fl, done, o); err != nil {
		return nil, err
	}
	el.State, el.StateID, el.StateCategory = target.Name, &target.ID, target.Category
	el.Version++
	if err := s.reactToTransition(ctx, tx, actor, el, fl, from, target); err != nil {
		return nil, err
	}
	ev := TransitionEvent{Element: el, From: from.Name, To: target.Name, Transition: tr, Actor: actor, Comment: comment, System: o.System,
		Overridden: len(overridden) > 0}
	for _, fn := range s.hooks.AfterTransition {
		if err := fn(ctx, tx, ev); err != nil {
			return nil, err
		}
	}
	return s.readAfterTransition(ctx, tx, actor, el.ID, o)
}

// readAfterTransition rilegge l'elemento dopo il passaggio: una regola lo legge come sistema, una persona con i suoi permessi.
func (s *Service) readAfterTransition(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, o TransitionOpts) (*Element, error) {
	if o.Rule {
		return s.Get(ctx, tx, SystemReader, elementID)
	}
	return s.Get(ctx, tx, readBack(actor), elementID)
}

// lockForTransition legge e blocca l'elemento: una regola lo legge come sistema, una persona con i suoi permessi di scrittura.
func (s *Service) lockForTransition(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, o TransitionOpts) (*Element, error) {
	if !o.Rule {
		return s.lockForWrite(ctx, tx, actor, elementID)
	}
	// La lettura riusa il frammento condiviso selectElement e il blocco per aggiornare l'elemento: non è esprimibile come query tipizzata.
	el, err := scanElement(tx.QueryRow(ctx, selectElement+` where e.id = $1 and e.deleted_at is null for update of e`, elementID))
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return el, err
}

// pickTransition sceglie il passaggio from→to la cui condizione è vera e che chi agisce può eseguire;
// se non ce n'è, distingue il passaggio di sola competenza del motore da quello che non esiste.
func (s *Service) pickTransition(ctx context.Context, tx pgx.Tx, fl *flow, lf *lazyFacts, list []Transition, from State, to string, o TransitionOpts) (Transition, error) {
	for _, cand := range findIn(list, from, to) {
		if cand.When != "" {
			f, err := lf.get(ctx, tx)
			if err != nil {
				return Transition{}, err
			}
			if !fl.w.cond(cand.When).Eval(f) {
				continue
			}
		}
		if cand.System && !o.System {
			continue // una persona non esegue i passaggi di sistema; il motore può eseguire anche gli altri
		}
		return cand, nil
	}
	for _, cand := range findIn(list, from, to) {
		if cand.System && !o.System {
			return Transition{}, invalid("to", "il passaggio a %q avviene solo con l'esito dell'approvazione", to)
		}
	}
	return Transition{}, invalid("to", "passaggio da %q a %q non previsto dal processo", from.Name, to)
}

// authorizeTransition controlla che chi agisce possa eseguire il passaggio (il motore e le regole hanno
// la loro autorità) e dice se lo fa forzando un passaggio riservato a un ruolo che non ha.
func (s *Service) authorizeTransition(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, tr Transition, o TransitionOpts) (override bool, err error) {
	if o.System || o.Rule {
		return false, nil
	}
	allowed, override, err := s.mayRun(ctx, tx, actor, el, tr)
	if err != nil {
		return false, err
	}
	if !allowed {
		return false, ErrForbidden
	}
	return override, nil
}

// failedGateMessages raccoglie i messaggi dei cancelli non superati.
func failedGateMessages(gates []GateResult) []string {
	var failed []string
	for _, g := range gates {
		if !g.Passed {
			failed = append(failed, g.Message)
		}
	}
	return failed
}

// personNotices applica gli avvisi dei moduli (transition_notices.go) al passaggio di una persona (per il motore e le regole non fa niente): i blocchi
// si aggiungono ai controlli non superati, e se gli avvisi chiedono una ragione senza blocchi la motivazione è obbligatoria.
func (s *Service) personNotices(ctx context.Context, tx pgx.Tx, el *Element, fl *flow, from, target State, tr Transition, comment string, gates []GateResult, failed []string, o TransitionOpts) ([]TransitionWarning, []GateResult, []string, error) {
	if o.System || o.Rule {
		return nil, gates, failed, nil
	}
	step := TransitionStep{From: from, To: target, Label: tr.Label, Confirm: confirmOf(fl.w, fl.states, tr)}
	warnings, err := s.transitionWarnings(ctx, tx, el, step)
	if err != nil {
		return nil, gates, failed, err
	}
	// I blocchi dei moduli fermano il passaggio come un controllo non superato.
	var blocks []TransitionWarning
	warnings, blocks = splitBlocks(warnings)
	for _, b := range blocks {
		failed = append(failed, b.Message)
	}
	if len(blocks) == 0 && comment == "" && warningsNeedReason(warnings) {
		return nil, gates, failed, InvalidParams("validation.transition_warning_reason", "comment", map[string]any{"warnings": warningMessages(warnings)},
			"per procedere scrivi perché: %s", strings.Join(warningMessages(warnings), "; "))
	}
	gates = append(gates, warningGates(warnings)...)
	return warnings, gates, failed, nil
}

// phaseChecks aggiunge ai controlli non superati i campi obbligatori della fase di arrivo (anche per i
// passaggi di sistema, come l'esito di un'approvazione: la regola non si aggira) e quelli dell'esito dell'approvazione.
func (s *Service) phaseChecks(ctx context.Context, tx pgx.Tx, el *Element, fl *flow, tr Transition, target State, lf *lazyFacts, o TransitionOpts, failed []string) ([]string, error) {
	missing, err := s.missingForPhase(ctx, tx, el, fl.states, target, lf)
	if err != nil {
		return failed, err
	}
	if len(missing) > 0 {
		failed = append(failed, requiredMessage(target.Name, missing))
	}
	if !o.System {
		msg, err := s.approvalExitMissing(ctx, tx, el, fl, tr, target, lf)
		if err != nil {
			return failed, err
		}
		if msg != "" {
			failed = append(failed, msg)
		}
	}
	return failed, nil
}

// overriddenChecks decide se i controlli non superati si scavalcano d'ufficio (ufficio.go): solo chi amministra,
// solo una persona, con la motivazione; restituisce i controlli scavalcati e la motivazione da registrare.
func overriddenChecks(ctx context.Context, actor Actor, o TransitionOpts, failed []string, comment string) ([]string, string, error) {
	if len(failed) == 0 {
		return nil, comment, nil
	}
	if !o.Override || o.System || o.Rule || !ActsAsAdmin(actor) {
		// Il code lascia al client il testo per chi non è tecnico; il detail in italiano elenca i controlli per chi legge l'API.
		return nil, comment, InvalidParams("validation.transition_gate", "gate", nil, "%s", strings.Join(failed, "; "))
	}
	if comment == "" {
		comment = ByAdminReasonOf(ctx)
	}
	if comment == "" {
		return nil, comment, ErrByAdminReason("")
	}
	return failed, comment, nil
}

// transitionDone raccoglie ciò che il passaggio ha deciso, per scriverlo nella storia e nel registro.
type transitionDone struct {
	from, target State
	comment      string
	warnings     []TransitionWarning
	gates        []GateResult
	override     bool
	overridden   []string
}

// recordTransition scrive l'attività, la voce di registro e gli avvisi del cambio di fase, in quest'ordine.
func (s *Service) recordTransition(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, fl *flow, d transitionDone, o TransitionOpts) error {
	added := transitionActivityPayload(ctx, d, o)
	if err := addActivity(ctx, tx, el.ID, actor.MemberID, "state", "state", added, map[string]any{"name": d.from.Name}); err != nil {
		return err
	}
	payload := transitionAuditPayload(ctx, d, o)
	if err := audit.Append(ctx, tx, audit.Event{Action: "element.transition", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return err
	}
	// Cancelli scavalcati d'ufficio: chi doveva sbloccarli (le voci dei cancelli, gate_approvers.go) lo sa.
	if len(d.overridden) > 0 {
		if err := notifyGateOverride(ctx, tx, actor, el.ID, d.gates, d.comment); err != nil {
			return err
		}
	}
	// Gli osservatori sanno del cambio di fase (chi lo fa escluso). Categoria della fase di arrivo e
	// ritorno alla prima fase servono al portale per dire «È tornata da te», «Approvata», «Respinta».
	_, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindPhase, ElementID: el.ID, ActorID: actor.MemberID,
		Followers: true, Payload: map[string]any{"from": d.from.Name, "to": d.target.Name, "to_category": d.target.Category,
			"to_first": fl.w != nil && strings.EqualFold(d.target.Name, fl.w.Initial),
			"approved": o.System && fl.w != nil && approvalPhase(fl.w, d.from.Name) && movesForward(fl.states, d.from, d.target.Name)}})
	return err
}

// transitionActivityPayload compone la voce di storia del cambio di fase.
func transitionActivityPayload(ctx context.Context, d transitionDone, o TransitionOpts) map[string]any {
	added := map[string]any{"name": d.target.Name, "comment": d.comment}
	if len(d.warnings) > 0 {
		added["warnings"] = warningMessages(d.warnings) // si è proceduto nonostante gli avvisi, con la motivazione
	}
	if d.override {
		added["override"] = true // forzato da chi amministra: il passaggio spettava a un ruolo che non ha
	}
	if d.override || len(d.overridden) > 0 {
		added["by_admin"] = true // d'ufficio (ufficio.go)
	}
	if len(d.overridden) > 0 {
		added["gates_overridden"] = d.overridden
	}
	if run, ok := RunOf(ctx); ok && o.Rule {
		added["rule"] = run.Rule.Name // la storia dice che il passaggio l'ha fatto una regola
	}
	return added
}

// transitionAuditPayload compone il contenuto della voce di registro del cambio di fase.
func transitionAuditPayload(ctx context.Context, d transitionDone, o TransitionOpts) map[string]any {
	payload := map[string]any{"from": d.from.Name, "to": d.target.Name}
	if d.override {
		payload["override"] = true
	}
	if d.override || len(d.overridden) > 0 {
		payload["by_admin"] = true
	}
	if len(d.overridden) > 0 {
		payload["gates_overridden"] = d.overridden
	}
	if o.System {
		payload["system"] = true
	}
	if len(d.gates) > 0 {
		payload["gates"] = d.gates
	}
	if (len(d.warnings) > 0 || d.override || len(d.overridden) > 0) && d.comment != "" {
		payload["reason"] = d.comment
	}
	if o.Rule {
		payload = withRuleAudit(ctx, payload)
	}
	return payload
}

// reactToTransition esegue le regole di uscita e di ingresso, quelle degli elementi collegati e gli avvisi dell'organizzazione.
func (s *Service) reactToTransition(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, fl *flow, from, target State) error {
	if err := s.runRules(ctx, tx, actor, el, fl.w, "exit:"+from.Name); err != nil {
		return err
	}
	if err := s.runRules(ctx, tx, actor, el, fl.w, "enter:"+target.Name); err != nil {
		return err
	}
	// Le regole degli elementi collegati che aspettano questo ingresso (linked.go).
	if err := s.runLinkedRules(ctx, tx, actor, el, target); err != nil {
		return err
	}
	// Avvisi dell'organizzazione: le regole «quando entra in <fase>, avvisa…» (una query sola).
	return s.NotifyOrgRules(ctx, tx, actor, el, OrgPhaseEnter, target.Name)
}

// writeState scrive la fase dell'elemento: la data di chiusura si fissa entrando in una fase finale
// (se non c'è già) e si azzera uscendone. È l'unica scrittura dello stato, per i passaggi e per le correzioni.
func writeState(ctx context.Context, tx pgx.Tx, elementID string, target State, memberID string) error {
	resolved := target.Category == "done" || target.Category == "cancelled"
	return processsql.New(tx).WriteElementState(ctx, processsql.WriteElementStateParams{
		ID: elementID, StateID: target.ID, UpdatedBy: sqlval.OptionalString(memberID), Resolved: resolved})
}

// mayRun dice se l'attore può eseguire la transizione. Con ruoli indicati serve uno
// di quei ruoli stakeholder sull'elemento; l'amministratore ("*") può forzare, e la
// forzatura resta nell'audit. Senza ruoli serve element.write.
func (s *Service) mayRun(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, tr Transition) (allowed, override bool, err error) {
	if len(tr.Roles) == 0 {
		ok, err := s.writeBySpace(ctx, tx, actor, el)
		return ok, false, err
	}
	ok, err := HasRole(ctx, tx, el.ID, actor.MemberID, tr.Roles)
	if err != nil || ok {
		return ok, false, err
	}
	if actor.Has(permTenantAdminKey) {
		return true, true, nil
	}
	return false, false, nil
}

// TransitionView è un passaggio disponibile per l'attore, da mostrare come pulsante.
// Blocked elenca i gate non superati: il pulsante si mostra disabilitato con il motivo.
type TransitionView struct {
	To              string       `json:"to"`
	Label           string       `json:"label"`
	CommentRequired bool         `json:"comment_required"`
	Gates           []GateResult `json:"gates"`
	Blocked         []string     `json:"blocked"`
	// Missing: i nomi dei campi obbligatori che mancano per arrivare alla fase (il portale li elenca sotto il pulsante).
	Missing []string `json:"missing,omitempty"`
	// Forward: il passaggio porta avanti nel percorso (la fase di arrivo viene dopo quella attuale e
	// non è fuori percorso). È quello che l'interfaccia mette in primo piano, non «Rimanda» o «Respingi».
	Forward bool `json:"forward"`
	// Confirm: il passaggio è importante e l'interfaccia chiede conferma (start, close, cancel, reject;
	// vuoto = no). Vedi go_back.go.
	Confirm string `json:"confirm,omitempty"`
	// Back: torna alla fase da cui l'elemento era arrivato (To è già quella fase).
	Back bool `json:"back,omitempty"`
	// Override e Roles: passaggio riservato a un ruolo che l'attore non ha (Reserved, reserved.go).
	// Override: chi amministra lo forza, con motivazione. Roles: a chi spetta, da leggere.
	Override bool   `json:"override,omitempty"`
	Roles    string `json:"roles,omitempty"`
	// CanOverride: il passaggio è bloccato (Blocked) ma chi guarda amministra l'organizzazione e può
	// scavalcare i controlli d'ufficio, con la motivazione (TransitionOpts.Override, ufficio.go).
	CanOverride bool `json:"can_override,omitempty"`
}

// Available elenca i passaggi che l'attore può avviare dallo stato attuale, con l'esito dei gate.
func (s *Service) Available(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) ([]TransitionView, error) {
	out, _, err := s.available(ctx, tx, actor, el, false)
	return out, err
}

// Reserved elenca i passaggi riservati a un ruolo che l'attore non ha sull'elemento (reserved.go):
// quelli che chi amministra può forzare (Override) e quelli che spettano ad altri.
func (s *Service) Reserved(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) ([]TransitionView, error) {
	_, held, err := s.available(ctx, tx, actor, el, true)
	return held, err
}

// available calcola i passaggi disponibili e, se withReserved, quelli riservati a un ruolo che l'attore non ha.
func (s *Service) available(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, withReserved bool) (out, reserved []TransitionView, err error) {
	fl, err := s.flowOf(ctx, tx, el)
	if err != nil {
		return nil, nil, err
	}
	out, reserved = []TransitionView{}, []TransitionView{}
	from, ok := findStateByID(fl.states, sqlval.Deref(el.StateID))
	if !ok {
		return out, reserved, nil
	}
	lf := &lazyFacts{s: s, el: el}
	seen := map[string]bool{}
	list, err := resolveBack(ctx, tx, el, fl, from)
	if err != nil {
		return nil, nil, err
	}
	b := viewBuilder{s: s, ctx: ctx, tx: tx, actor: actor, el: el, fl: fl, from: from, lf: lf}
	var held []heldTransition
	for _, tr := range list {
		if tr.System || !tr.startsFrom(from) || seen[strings.ToLower(tr.To)] {
			continue
		}
		if tr.When != "" {
			f, err := lf.get(ctx, tx)
			if err != nil {
				return nil, nil, err
			}
			if !fl.w.cond(tr.When).Eval(f) {
				continue
			}
		}
		allowed, override, err := s.mayRun(ctx, tx, actor, el, tr)
		if err != nil {
			return nil, nil, err
		}
		if !allowed || override {
			if withReserved && len(tr.Roles) > 0 {
				held = append(held, heldTransition{tr, override})
			}
			continue
		}
		v, err := b.build(tr)
		if err != nil {
			return nil, nil, err
		}
		seen[strings.ToLower(tr.To)] = true
		out = append(out, v)
	}
	// I riservati: solo verso fasi che l'attore non raggiunge già con un passaggio suo.
	for _, h := range held {
		if seen[strings.ToLower(h.tr.To)] {
			continue
		}
		seen[strings.ToLower(h.tr.To)] = true
		v, err := b.reservedView(h)
		if err != nil {
			return nil, nil, err
		}
		reserved = append(reserved, v)
	}
	return out, reserved, nil
}

// heldTransition è un passaggio riservato a un ruolo che l'attore non ha; override dice se chi amministra può forzarlo.
type heldTransition struct {
	tr       Transition
	override bool
}

// viewBuilder tiene il contesto con cui si preparano i pulsanti dei passaggi disponibili.
type viewBuilder struct {
	s     *Service
	ctx   context.Context
	tx    pgx.Tx
	actor Actor
	el    *Element
	fl    *flow
	from  State
	lf    *lazyFacts
}

// reservedView prepara la voce di un passaggio riservato: se chi amministra può forzarlo ha anche gate e blocchi, e sempre i ruoli a cui spetta.
func (b viewBuilder) reservedView(h heldTransition) (TransitionView, error) {
	v := TransitionView{To: h.tr.To, Label: h.tr.Label, Gates: []GateResult{}, Blocked: []string{}}
	var err error
	if h.override {
		if v, err = b.build(h.tr); err != nil {
			return v, err
		}
		v.Override, v.CommentRequired = true, true
	}
	if v.Roles, err = reservedFor(b.ctx, b.tx, b.el.ID, h.tr.Roles); err != nil {
		return v, err
	}
	return v, nil
}

// build prepara il pulsante di un passaggio: gate, avvisi, campi che mancano.
func (b viewBuilder) build(tr Transition) (v TransitionView, err error) {
	s, ctx, tx, el, fl := b.s, b.ctx, b.tx, b.el, b.fl
	gates, err := s.checkGates(ctx, tx, el, fl.w, tr, b.lf)
	if err != nil {
		return v, err
	}
	v = TransitionView{To: tr.To, Label: tr.Label, CommentRequired: tr.CommentRequired, Gates: gates, Blocked: []string{},
		Forward: movesForward(fl.states, b.from, tr.To), Confirm: confirmOf(fl.w, fl.states, tr), Back: tr.Back}
	if target, ok := findState(fl.states, tr.To); ok {
		ws, err := s.transitionWarnings(ctx, tx, el, TransitionStep{From: b.from, To: target, Label: tr.Label, Confirm: v.Confirm})
		if err != nil {
			return v, err
		}
		v.Gates = append(v.Gates, warningGates(ws)...)
		warns, blocks := splitBlocks(ws)
		for _, bl := range blocks {
			v.Blocked = append(v.Blocked, bl.Message)
		}
		v.CommentRequired = v.CommentRequired || warningsNeedReason(warns)
	}
	for _, g := range gates {
		if !g.Passed {
			v.Blocked = append(v.Blocked, g.Message)
		}
	}
	if target, ok := findState(fl.states, tr.To); ok {
		if err := b.phaseGates(&v, tr, target); err != nil {
			return v, err
		}
	}
	v.CanOverride = len(v.Blocked) > 0 && ActsAsAdmin(b.actor)
	return v, nil
}

// phaseGates aggiunge al pulsante i campi obbligatori della fase di arrivo e quelli dell'esito dell'approvazione.
func (b viewBuilder) phaseGates(v *TransitionView, tr Transition, target State) error {
	missing, err := b.s.missingForPhase(b.ctx, b.tx, b.el, b.fl.states, target, b.lf)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		msg := requiredMessage(target.Name, missing)
		v.Gates = append(v.Gates, GateResult{Key: "required_fields", Name: "Campi obbligatori", Message: msg})
		v.Blocked = append(v.Blocked, msg)
		v.Missing = missing
	}
	msg, err := b.s.approvalExitMissing(b.ctx, b.tx, b.el, b.fl, tr, target, b.lf)
	if err != nil {
		return err
	}
	if msg != "" {
		v.Gates = append(v.Gates, GateResult{Key: "outcome_fields", Name: "Campi della fase dopo l'approvazione", Message: msg})
		v.Blocked = append(v.Blocked, msg)
	}
	return nil
}

// Phases restituisce le fasi del processo dell'elemento e il riferimento alla versione.
func (s *Service) Phases(ctx context.Context, tx pgx.Tx, el *Element) ([]State, *ProcessRef, error) {
	fl, err := s.flowOf(ctx, tx, el)
	if err != nil {
		return nil, nil, err
	}
	if el.ProcessVersionID == nil {
		return fl.states, nil, nil
	}
	ref := &ProcessRef{VersionID: *el.ProcessVersionID}
	row, err := processsql.New(tx).ProcessRefOfVersion(ctx, *el.ProcessVersionID)
	ref.ID, ref.Key, ref.Name, ref.Version = row.ID, row.Key, row.Name, int(row.Number)
	return fl.states, ref, err
}

// stakeholderOf è la condizione SQL "il membro ha un ruolo stakeholder sull'elemento"
// (direttamente o tramite un gruppo).
func stakeholderOf(elementParam, memberParam string) string {
	return `element_assigned(` + elementParam + `, ` + memberParam + `)`
}

// HasRole dice se il membro ha uno dei ruoli stakeholder indicati sull'elemento.
func HasRole(ctx context.Context, tx pgx.Tx, elementID, memberID string, roles []string) (bool, error) {
	if memberID == "" {
		return false, nil
	}
	return visibilitysql.New(tx).HasRole(ctx, visibilitysql.HasRoleParams{
		ElementID: elementID, MemberID: memberID, Roles: roles,
	})
}

// Stakeholder è un ruolo su un elemento.
type Stakeholder struct {
	Role     string  `json:"role"`
	RoleName string  `json:"role_name"`
	MemberID *string `json:"member_id"`
	GroupID  *string `json:"group_id"`
	Name     string  `json:"name"`
}

// SetStakeholder assegna un ruolo a un membro o a un gruppo (sostituisce i titolari del ruolo
// se replace = true, utile per ruoli unici come lo sponsor).
func SetStakeholder(ctx context.Context, tx pgx.Tx, actor Actor, elementID, roleKey, memberID, groupID string, replace bool) error {
	q := processsql.New(tx)
	role, err := q.ObjectRoleByKey(ctx, roleKey)
	if err != nil {
		return invalidCode("validation.role_not_found", roleKey, "ruolo inesistente")
	}
	roleID, roleName := role.ID, role.Name
	// Chi aveva già il ruolo non riceve di nuovo la notifica (replace cancella e reinserisce).
	had, err := q.HasRoleAssignment(ctx, processsql.HasRoleAssignmentParams{
		ElementID: elementID, RoleID: roleID, MemberID: memberID, GroupID: groupID})
	if err != nil {
		return err
	}
	if replace {
		if err := q.DeleteRoleAssignments(ctx, processsql.DeleteRoleAssignmentsParams{ElementID: elementID, RoleID: roleID}); err != nil {
			return err
		}
	}
	if memberID != "" {
		ok, err := q.ActiveMemberExists(ctx, memberID)
		if err != nil {
			return err
		}
		if !ok {
			return invalidCode("validation.member_not_found", roleKey, "membro inesistente")
		}
	}
	err = q.InsertManualRoleAssignment(ctx, processsql.InsertManualRoleAssignmentParams{ElementID: elementID, RoleID: roleID,
		MemberID: sqlval.OptionalString(memberID), GroupID: sqlval.OptionalString(groupID), GrantedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return err
	}
	if !had {
		kind := notify.KindRole
		if roleKey == "team_lead" {
			kind = notify.KindReferent // nomina a referente del team su un impatto
		}
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: kind, ElementID: elementID, ActorID: actor.MemberID,
			Members: []string{memberID}, Groups: []string{groupID},
			Payload: map[string]any{"role": roleKey, "role_name": roleName, "group": groupID != ""}}); err != nil {
			return err
		}
	}
	return addActivity(ctx, tx, elementID, actor.MemberID, "stakeholder", roleKey, withReason(ctx, map[string]any{"member_id": memberID, "group_id": groupID}), nil)
}

// RemoveStakeholder toglie un titolare (persona o gruppo) da un ruolo dell'elemento. I permessi
// li controlla chi chiama (l'editor dei ruoli, internal/api/stakeholders.go). Nella storia resta
// una riga «stakeholder_removed» con il ruolo e chi lo aveva.
func RemoveStakeholder(ctx context.Context, tx pgx.Tx, actor Actor, elementID, roleKey, memberID, groupID string) error {
	if (memberID == "") == (groupID == "") {
		return invalidCode("validation.stakeholder_holder", "member_id", "indica una persona o un gruppo")
	}
	q := processsql.New(tx)
	roleID, err := q.ObjectRoleIDByKey(ctx, roleKey)
	if err != nil {
		return invalidCode("validation.role_not_found", roleKey, "ruolo inesistente")
	}
	removed, err := q.DeleteRoleHolder(ctx, processsql.DeleteRoleHolderParams{
		ElementID: elementID, RoleID: roleID, MemberID: memberID, GroupID: groupID})
	if err != nil {
		return err
	}
	if removed == 0 {
		return ErrNotFound
	}
	return addActivity(ctx, tx, elementID, actor.MemberID, "stakeholder_removed", roleKey, withReason(ctx, nil), map[string]any{"member_id": memberID, "group_id": groupID})
}

// Stakeholders elenca i ruoli dell'elemento con il nome del titolare.
func Stakeholders(ctx context.Context, tx pgx.Tx, elementID string) ([]Stakeholder, error) {
	rows, err := processsql.New(tx).ListElementStakeholders(ctx, elementID)
	if err != nil {
		return nil, err
	}
	out := make([]Stakeholder, len(rows))
	for i, r := range rows {
		out[i] = Stakeholder{Role: sqlval.Deref(r.Key), RoleName: r.Name, MemberID: r.MemberID, GroupID: r.GroupID, Name: r.Holder}
	}
	return out, nil
}

// approvalExitMissing: chi chiede un'approvazione deve aver già compilato i campi
// obbligatori della fase in cui porta l'esito positivo (la fase successiva del percorso).
// Senza questo controllo l'approvatore riceve un errore su dati che non può compilare e
// la decisione si perde (bug trovato dagli e2e: sponsor bloccato da "Data go-live").
func (s *Service) approvalExitMissing(ctx context.Context, tx pgx.Tx, el *Element, fl *flow, tr Transition, target State, lf *lazyFacts) (string, error) {
	if tr.Approval == "" {
		return "", nil
	}
	idx := mainPathIndex(fl.states, target.Name)
	if idx < 0 {
		return "", nil
	}
	for _, st := range fl.states {
		if st.OffPath || mainPathIndex(fl.states, st.Name) != idx+1 {
			continue
		}
		missing, err := s.missingForPhase(ctx, tx, el, fl.states, st, lf)
		if err != nil || len(missing) == 0 {
			return "", err
		}
		return fmt.Sprintf("l'approvazione porta a «%s»: prima compila %s", st.Name, strings.Join(missing, ", ")), nil
	}
	return "", nil
}

// approvalPhase: nella fase si entra chiedendo un'approvazione (un passaggio verso di lei ne apre una):
// uscirne in avanti per mano del motore vuol dire che l'approvazione è arrivata.
func approvalPhase(w *Workflow, phase string) bool {
	for _, t := range w.Transitions {
		if t.Approval != "" && strings.EqualFold(t.To, phase) {
			return true
		}
	}
	return false
}

// movesForward: la fase to viene dopo from nell'ordine del percorso e non è fuori percorso.
func movesForward(states []State, from State, to string) bool {
	fi, ti := -1, -1
	for i, st := range states {
		if st.ID == from.ID {
			fi = i
		}
		if strings.EqualFold(st.Name, to) {
			ti = i
			if st.OffPath {
				return false
			}
		}
	}
	return fi >= 0 && ti > fi
}

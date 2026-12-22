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
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	from, ok := FindStateByID(fl.States, sqlval.Deref(el.StateID))
	if !ok {
		return nil, Invalid("state", "l'elemento non ha uno stato valido per il suo processo")
	}
	lf := &LazyFacts{S: s, El: el}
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
	gates, err := s.CheckGates(ctx, tx, el, fl.W, tr, lf)
	if err != nil {
		return nil, err
	}
	failed := failedGateMessages(gates)
	target, ok := FindState(fl.States, tr.To)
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
	if err := WriteState(ctx, tx, el.ID, target, actor.MemberID); err != nil {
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
	for _, fn := range s.Hooks.AfterTransition {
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
	return s.Get(ctx, tx, ReadBack(actor), elementID)
}

// lockForTransition legge e blocca l'elemento: una regola lo legge come sistema, una persona con i suoi permessi di scrittura.
func (s *Service) lockForTransition(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, o TransitionOpts) (*Element, error) {
	if !o.Rule {
		return s.LockForWrite(ctx, tx, actor, elementID)
	}
	// La lettura riusa il frammento condiviso selectElement e il blocco per aggiornare l'elemento: non è esprimibile come query tipizzata.
	el, err := ScanElement(tx.QueryRow(ctx, SelectElement+` where e.id = $1 and e.deleted_at is null for update of e`, elementID))
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return el, err
}

// pickTransition sceglie il passaggio from→to la cui condizione è vera e che chi agisce può eseguire;
// se non ce n'è, distingue il passaggio di sola competenza del motore da quello che non esiste.
func (s *Service) pickTransition(ctx context.Context, tx pgx.Tx, fl *Flow, lf *LazyFacts, list []Transition, from State, to string, o TransitionOpts) (Transition, error) {
	for _, cand := range findIn(list, from, to) {
		if cand.When != "" {
			f, err := lf.Get(ctx, tx)
			if err != nil {
				return Transition{}, err
			}
			if !fl.W.Cond(cand.When).Eval(f) {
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
			return Transition{}, Invalid("to", "il passaggio a %q avviene solo con l'esito dell'approvazione", to)
		}
	}
	return Transition{}, Invalid("to", "passaggio da %q a %q non previsto dal processo", from.Name, to)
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
func (s *Service) personNotices(ctx context.Context, tx pgx.Tx, el *Element, fl *Flow, from, target State, tr Transition, comment string, gates []GateResult, failed []string, o TransitionOpts) ([]TransitionWarning, []GateResult, []string, error) {
	if o.System || o.Rule {
		return nil, gates, failed, nil
	}
	step := TransitionStep{From: from, To: target, Label: tr.Label, Confirm: confirmOf(fl.W, fl.States, tr)}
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
func (s *Service) phaseChecks(ctx context.Context, tx pgx.Tx, el *Element, fl *Flow, tr Transition, target State, lf *LazyFacts, o TransitionOpts, failed []string) ([]string, error) {
	missing, err := s.MissingForPhase(ctx, tx, el, fl.States, target, lf)
	if err != nil {
		return failed, err
	}
	if len(missing) > 0 {
		failed = append(failed, RequiredMessage(target.Name, missing))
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

// WriteState scrive la fase dell'elemento: la data di chiusura si fissa entrando in una fase finale
// (se non c'è già) e si azzera uscendone. È l'unica scrittura dello stato, per i passaggi e per le correzioni.
func WriteState(ctx context.Context, tx pgx.Tx, elementID string, target State, memberID string) error {
	resolved := target.Category == "done" || target.Category == "cancelled"
	return processsql.New(tx).WriteElementState(ctx, processsql.WriteElementStateParams{
		ID: elementID, StateID: target.ID, UpdatedBy: sqlval.OptionalString(memberID), Resolved: resolved})
}

// mayRun dice se l'attore può eseguire la transizione. Con ruoli indicati serve uno
// di quei ruoli stakeholder sull'elemento; l'amministratore ("*") può forzare, e la
// forzatura resta nell'audit. Senza ruoli serve element.write.
func (s *Service) mayRun(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, tr Transition) (allowed, override bool, err error) {
	if len(tr.Roles) == 0 {
		ok, err := s.WriteBySpace(ctx, tx, actor, el)
		return ok, false, err
	}
	ok, err := HasRole(ctx, tx, el.ID, actor.MemberID, tr.Roles)
	if err != nil || ok {
		return ok, false, err
	}
	if actor.Has(PermTenantAdminKey) {
		return true, true, nil
	}
	return false, false, nil
}

// Phases restituisce le fasi del processo dell'elemento e il riferimento alla versione.
func (s *Service) Phases(ctx context.Context, tx pgx.Tx, el *Element) ([]State, *ProcessRef, error) {
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return nil, nil, err
	}
	if el.ProcessVersionID == nil {
		return fl.States, nil, nil
	}
	ref := &ProcessRef{VersionID: *el.ProcessVersionID}
	row, err := processsql.New(tx).ProcessRefOfVersion(ctx, *el.ProcessVersionID)
	ref.ID, ref.Key, ref.Name, ref.Version = row.ID, row.Key, row.Name, int(row.Number)
	return fl.States, ref, err
}

// approvalExitMissing: chi chiede un'approvazione deve aver già compilato i campi
// obbligatori della fase in cui porta l'esito positivo (la fase successiva del percorso).
// Senza questo controllo l'approvatore riceve un errore su dati che non può compilare e
// la decisione si perde (bug trovato dagli e2e: sponsor bloccato da "Data go-live").
func (s *Service) approvalExitMissing(ctx context.Context, tx pgx.Tx, el *Element, fl *Flow, tr Transition, target State, lf *LazyFacts) (string, error) {
	if tr.Approval == "" {
		return "", nil
	}
	idx := MainPathIndex(fl.States, target.Name)
	if idx < 0 {
		return "", nil
	}
	for _, st := range fl.States {
		if st.OffPath || MainPathIndex(fl.States, st.Name) != idx+1 {
			continue
		}
		missing, err := s.MissingForPhase(ctx, tx, el, fl.States, st, lf)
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
		return InvalidCode("validation.role_not_found", roleKey, "ruolo inesistente")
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
			return InvalidCode("validation.member_not_found", roleKey, "membro inesistente")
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
	return AddActivity(ctx, tx, elementID, actor.MemberID, "stakeholder", roleKey, WithReason(ctx, map[string]any{"member_id": memberID, "group_id": groupID}), nil)
}

// RemoveStakeholder toglie un titolare (persona o gruppo) da un ruolo dell'elemento. I permessi
// li controlla chi chiama (l'editor dei ruoli, internal/api/stakeholders.go). Nella storia resta
// una riga «stakeholder_removed» con il ruolo e chi lo aveva.
func RemoveStakeholder(ctx context.Context, tx pgx.Tx, actor Actor, elementID, roleKey, memberID, groupID string) error {
	if (memberID == "") == (groupID == "") {
		return InvalidCode("validation.stakeholder_holder", "member_id", "indica una persona o un gruppo")
	}
	q := processsql.New(tx)
	roleID, err := q.ObjectRoleIDByKey(ctx, roleKey)
	if err != nil {
		return InvalidCode("validation.role_not_found", roleKey, "ruolo inesistente")
	}
	removed, err := q.DeleteRoleHolder(ctx, processsql.DeleteRoleHolderParams{
		ElementID: elementID, RoleID: roleID, MemberID: memberID, GroupID: groupID})
	if err != nil {
		return err
	}
	if removed == 0 {
		return ErrNotFound
	}
	return AddActivity(ctx, tx, elementID, actor.MemberID, "stakeholder_removed", roleKey, WithReason(ctx, nil), map[string]any{"member_id": memberID, "group_id": groupID})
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
func (s *Service) recordTransition(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, fl *Flow, d transitionDone, o TransitionOpts) error {
	added := transitionActivityPayload(ctx, d, o)
	if err := AddActivity(ctx, tx, el.ID, actor.MemberID, "state", "state", added, map[string]any{"name": d.from.Name}); err != nil {
		return err
	}
	payload := transitionAuditPayload(ctx, d, o)
	if err := audit.Append(ctx, tx, audit.Event{Action: "element.transition", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return err
	}
	// Cancelli scavalcati d'ufficio: chi doveva sbloccarli (le voci dei cancelli, gate_approvers.go) lo sa.
	if len(d.overridden) > 0 {
		if err := NotifyGateOverride(ctx, tx, actor, el.ID, d.gates, d.comment); err != nil {
			return err
		}
	}
	// Gli osservatori sanno del cambio di fase (chi lo fa escluso). Categoria della fase di arrivo e
	// ritorno alla prima fase servono al portale per dire «È tornata da te», «Approvata», «Respinta».
	_, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindPhase, ElementID: el.ID, ActorID: actor.MemberID,
		Followers: true, Payload: map[string]any{"from": d.from.Name, "to": d.target.Name, "to_category": d.target.Category,
			"to_first": fl.W != nil && strings.EqualFold(d.target.Name, fl.W.Initial),
			"approved": o.System && fl.W != nil && approvalPhase(fl.W, d.from.Name) && movesForward(fl.States, d.from, d.target.Name)}})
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
		payload = WithRuleAudit(ctx, payload)
	}
	return payload
}

// reactToTransition esegue le regole di uscita e di ingresso, quelle degli elementi collegati e gli avvisi dell'organizzazione.
func (s *Service) reactToTransition(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, fl *Flow, from, target State) error {
	if err := s.RunRules(ctx, tx, actor, el, fl.W, "exit:"+from.Name); err != nil {
		return err
	}
	if err := s.RunRules(ctx, tx, actor, el, fl.W, "enter:"+target.Name); err != nil {
		return err
	}
	// Le regole degli elementi collegati che aspettano questo ingresso (linked.go).
	if err := s.RunLinkedRules(ctx, tx, actor, el, target); err != nil {
		return err
	}
	// Avvisi dell'organizzazione: le regole «quando entra in <fase>, avvisa…» (una query sola).
	return s.NotifyOrgRules(ctx, tx, actor, el, OrgPhaseEnter, target.Name)
}

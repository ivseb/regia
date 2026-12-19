package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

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
	var el *Element
	var err error
	if o.Rule {
		el, err = scanElement(tx.QueryRow(ctx, selectElement+` where e.id = $1 and e.deleted_at is null for update of e`, elementID))
		if errors.Is(err, pgx.ErrNoRows) {
			err = ErrNotFound
		}
	} else {
		el, err = s.lockForWrite(ctx, tx, actor, elementID)
	}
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
	var tr Transition
	found := false
	for _, cand := range findIn(list, from, to) {
		if cand.When != "" {
			f, err := lf.get(ctx, tx)
			if err != nil {
				return nil, err
			}
			if !fl.w.cond(cand.When).Eval(f) {
				continue
			}
		}
		if cand.System && !o.System {
			continue // una persona non esegue i passaggi di sistema; il motore può eseguire anche gli altri
		}
		tr, found = cand, true
		break
	}
	if !found {
		for _, cand := range findIn(list, from, to) {
			if cand.System && !o.System {
				return nil, invalid("to", "il passaggio a %q avviene solo con l'esito dell'approvazione", to)
			}
		}
		return nil, invalid("to", "passaggio da %q a %q non previsto dal processo", from.Name, to)
	}
	override := false
	if !o.System && !o.Rule {
		allowed, ovr, err := s.mayRun(ctx, tx, actor, el, tr)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, ErrForbidden
		}
		override = ovr
	}
	comment = strings.TrimSpace(comment)
	if tr.CommentRequired && comment == "" {
		return nil, Required("comment", "per questo passaggio serve una motivazione")
	}
	gates, err := s.checkGates(ctx, tx, el, fl.w, tr, lf)
	if err != nil {
		return nil, err
	}
	var failed []string
	for _, g := range gates {
		if !g.Passed {
			failed = append(failed, g.Message)
		}
	}
	target, ok := findState(fl.states, tr.To)
	if !ok {
		return nil, NotFound("to", "", "stato %q inesistente", tr.To)
	}
	// Avvisi dei moduli (transition_notices.go): solo per le persone; con la motivazione, se la chiedono.
	var warnings []TransitionWarning
	if !o.System && !o.Rule {
		step := TransitionStep{From: from, To: target, Label: tr.Label, Confirm: confirmOf(fl.w, fl.states, tr)}
		if warnings, err = s.transitionWarnings(ctx, tx, el, step); err != nil {
			return nil, err
		}
		// I blocchi dei moduli fermano il passaggio come un controllo non superato.
		var blocks []TransitionWarning
		warnings, blocks = splitBlocks(warnings)
		for _, b := range blocks {
			failed = append(failed, b.Message)
		}
		if len(blocks) == 0 && comment == "" && warningsNeedReason(warnings) {
			return nil, InvalidParams("validation.transition_warning_reason", "comment", map[string]any{"warnings": warningMessages(warnings)},
				"per procedere scrivi perché: %s", strings.Join(warningMessages(warnings), "; "))
		}
		gates = append(gates, warningGates(warnings)...)
	}
	// Gate implicito dei campi personalizzati obbligatori nella fase di arrivo (anche per i
	// passaggi di sistema, come l'esito di un'approvazione: la regola non si aggira).
	missing, err := s.missingForPhase(ctx, tx, el, fl.states, target, lf)
	if err != nil {
		return nil, err
	}
	if len(missing) > 0 {
		failed = append(failed, requiredMessage(target.Name, missing))
	}
	if !o.System {
		msg, err := s.approvalExitMissing(ctx, tx, el, fl, tr, target, lf)
		if err != nil {
			return nil, err
		}
		if msg != "" {
			failed = append(failed, msg)
		}
	}
	// Scavalcare i controlli d'ufficio (ufficio.go): solo chi amministra, solo una persona, con la motivazione.
	var overridden []string
	if len(failed) > 0 {
		if !o.Override || o.System || o.Rule || !ActsAsAdmin(actor) {
			// Il code lascia al client il testo per chi non è tecnico; il detail in italiano elenca i controlli per chi legge l'API.
			return nil, InvalidParams("validation.transition_gate", "gate", nil, "%s", strings.Join(failed, "; "))
		}
		if comment == "" {
			comment = ByAdminReasonOf(ctx)
		}
		if comment == "" {
			return nil, ErrByAdminReason("")
		}
		overridden = failed
	}
	if err := writeState(ctx, tx, el.ID, target, actor.MemberID); err != nil {
		return nil, err
	}
	actorID := actor.MemberID
	added := map[string]any{"name": target.Name, "comment": comment}
	if len(warnings) > 0 {
		added["warnings"] = warningMessages(warnings) // si è proceduto nonostante gli avvisi, con la motivazione
	}
	if override {
		added["override"] = true // forzato da chi amministra: il passaggio spettava a un ruolo che non ha
	}
	if override || len(overridden) > 0 {
		added["by_admin"] = true // d'ufficio (ufficio.go)
	}
	if len(overridden) > 0 {
		added["gates_overridden"] = overridden
	}
	if run, ok := RunOf(ctx); ok && o.Rule {
		added["rule"] = run.Rule.Name // la storia dice che il passaggio l'ha fatto una regola
	}
	if err := addActivity(ctx, tx, el.ID, actorID, "state", "state", added, map[string]any{"name": from.Name}); err != nil {
		return nil, err
	}
	payload := map[string]any{"from": from.Name, "to": target.Name}
	if override {
		payload["override"] = true
	}
	if override || len(overridden) > 0 {
		payload["by_admin"] = true
	}
	if len(overridden) > 0 {
		payload["gates_overridden"] = overridden
	}
	if o.System {
		payload["system"] = true
	}
	if len(gates) > 0 {
		payload["gates"] = gates
	}
	if (len(warnings) > 0 || override || len(overridden) > 0) && comment != "" {
		payload["reason"] = comment
	}
	if o.Rule {
		payload = withRuleAudit(ctx, payload)
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "element.transition", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return nil, err
	}
	// Cancelli scavalcati d'ufficio: chi doveva sbloccarli (le voci dei cancelli, gate_approvers.go) lo sa.
	if len(overridden) > 0 {
		if err := notifyGateOverride(ctx, tx, actor, el.ID, gates, comment); err != nil {
			return nil, err
		}
	}
	// Gli osservatori sanno del cambio di fase (chi lo fa escluso). Categoria della fase di arrivo e
	// ritorno alla prima fase servono al portale per dire «È tornata da te», «Approvata», «Respinta».
	if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindPhase, ElementID: el.ID, ActorID: actor.MemberID,
		Followers: true, Payload: map[string]any{"from": from.Name, "to": target.Name, "to_category": target.Category,
			"to_first": fl.w != nil && strings.EqualFold(target.Name, fl.w.Initial),
			"approved": o.System && fl.w != nil && approvalPhase(fl.w, from.Name) && movesForward(fl.states, from, target.Name)}}); err != nil {
		return nil, err
	}
	el.State, el.StateID, el.StateCategory = target.Name, &target.ID, target.Category
	el.Version++
	if err := s.runRules(ctx, tx, actor, el, fl.w, "exit:"+from.Name); err != nil {
		return nil, err
	}
	if err := s.runRules(ctx, tx, actor, el, fl.w, "enter:"+target.Name); err != nil {
		return nil, err
	}
	// Le regole degli elementi collegati che aspettano questo ingresso (linked.go).
	if err := s.runLinkedRules(ctx, tx, actor, el, target); err != nil {
		return nil, err
	}
	// Avvisi dell'organizzazione: le regole «quando entra in <fase>, avvisa…» (una query sola).
	if err := s.NotifyOrgRules(ctx, tx, actor, el, OrgPhaseEnter, target.Name); err != nil {
		return nil, err
	}
	ev := TransitionEvent{Element: el, From: from.Name, To: target.Name, Transition: tr, Actor: actor, Comment: comment, System: o.System,
		Overridden: len(overridden) > 0}
	for _, fn := range s.hooks.AfterTransition {
		if err := fn(ctx, tx, ev); err != nil {
			return nil, err
		}
	}
	if o.Rule {
		return s.Get(ctx, tx, SystemReader, el.ID)
	}
	return s.Get(ctx, tx, readBack(actor), el.ID)
}

// writeState scrive la fase dell'elemento: la data di chiusura si fissa entrando in una fase finale
// (se non c'è già) e si azzera uscendone. È l'unica scrittura dello stato, per i passaggi e per le correzioni.
func writeState(ctx context.Context, tx pgx.Tx, elementID string, target State, memberID string) error {
	resolved := target.Category == "done" || target.Category == "cancelled"
	_, err := tx.Exec(ctx, `update elements set state_id = $2, version = version + 1, updated_by = $3,
		resolved_at = case when $4 then coalesce(resolved_at, now()) else null end
		where id = $1`, elementID, target.ID, sqlval.Nullable(memberID), resolved)
	return err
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
	// build prepara il pulsante di un passaggio: gate, avvisi, campi che mancano.
	build := func(tr Transition) (v TransitionView, err error) {
		gates, err := s.checkGates(ctx, tx, el, fl.w, tr, lf)
		if err != nil {
			return v, err
		}
		v = TransitionView{To: tr.To, Label: tr.Label, CommentRequired: tr.CommentRequired, Gates: gates, Blocked: []string{},
			Forward: movesForward(fl.states, from, tr.To), Confirm: confirmOf(fl.w, fl.states, tr), Back: tr.Back}
		if target, ok := findState(fl.states, tr.To); ok {
			ws, err := s.transitionWarnings(ctx, tx, el, TransitionStep{From: from, To: target, Label: tr.Label, Confirm: v.Confirm})
			if err != nil {
				return v, err
			}
			v.Gates = append(v.Gates, warningGates(ws)...)
			warns, blocks := splitBlocks(ws)
			for _, b := range blocks {
				v.Blocked = append(v.Blocked, b.Message)
			}
			v.CommentRequired = v.CommentRequired || warningsNeedReason(warns)
		}
		for _, g := range gates {
			if !g.Passed {
				v.Blocked = append(v.Blocked, g.Message)
			}
		}
		if target, ok := findState(fl.states, tr.To); ok {
			missing, err := s.missingForPhase(ctx, tx, el, fl.states, target, lf)
			if err != nil {
				return v, err
			}
			if len(missing) > 0 {
				msg := requiredMessage(target.Name, missing)
				v.Gates = append(v.Gates, GateResult{Key: "required_fields", Name: "Campi obbligatori", Message: msg})
				v.Blocked = append(v.Blocked, msg)
				v.Missing = missing
			}
			msg, err := s.approvalExitMissing(ctx, tx, el, fl, tr, target, lf)
			if err != nil {
				return v, err
			}
			if msg != "" {
				v.Gates = append(v.Gates, GateResult{Key: "outcome_fields", Name: "Campi della fase dopo l'approvazione", Message: msg})
				v.Blocked = append(v.Blocked, msg)
			}
		}
		v.CanOverride = len(v.Blocked) > 0 && ActsAsAdmin(actor)
		return v, nil
	}
	type heldTr struct {
		tr       Transition
		override bool
	}
	var held []heldTr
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
				held = append(held, heldTr{tr, override})
			}
			continue
		}
		v, err := build(tr)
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
		v := TransitionView{To: h.tr.To, Label: h.tr.Label, Gates: []GateResult{}, Blocked: []string{}}
		if h.override {
			if v, err = build(h.tr); err != nil {
				return nil, nil, err
			}
			v.Override, v.CommentRequired = true, true
		}
		if v.Roles, err = reservedFor(ctx, tx, el.ID, h.tr.Roles); err != nil {
			return nil, nil, err
		}
		reserved = append(reserved, v)
	}
	return out, reserved, nil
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
	err = tx.QueryRow(ctx, `select p.id, p.key, p.name, v.number from process_versions v
		join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id where v.id = $1`,
		*el.ProcessVersionID).Scan(&ref.ID, &ref.Key, &ref.Name, &ref.Version)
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
	var ok bool
	err := tx.QueryRow(ctx, `
		select exists (select 1 from role_assignments sh
			join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
			where sh.element_id = $1 and r.key = any($3)
			  and assignment_active(sh.valid_from, sh.expires_at)
			  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, $2))`,
		elementID, memberID, roles).Scan(&ok)
	return ok, err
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
	var roleID, roleName string
	if err := tx.QueryRow(ctx, "select id, name from roles where 'object' = any(scopes) and key = $1", roleKey).Scan(&roleID, &roleName); err != nil {
		return invalidCode("validation.role_not_found", roleKey, "ruolo inesistente")
	}
	// Chi aveva già il ruolo non riceve di nuovo la notifica (replace cancella e reinserisce).
	var had bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from role_assignments where element_id = $1 and role_id = $2
		and (member_id::text = $3 or group_id::text = $4))`, elementID, roleID, memberID, groupID).Scan(&had); err != nil {
		return err
	}
	if replace {
		if _, err := tx.Exec(ctx, "delete from role_assignments where element_id = $1 and role_id = $2", elementID, roleID); err != nil {
			return err
		}
	}
	if memberID != "" {
		var ok bool
		if err := tx.QueryRow(ctx, "select exists (select 1 from members where id::text = $1 and status = 'active')", memberID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return invalidCode("validation.member_not_found", roleKey, "membro inesistente")
		}
	}
	_, err := tx.Exec(ctx, `insert into role_assignments (tenant_id, element_id, role_id, member_id, group_id, granted_by, origin)
		values (app_tenant(), $1, $2, $3, $4, $5, 'manual') on conflict do nothing`, elementID, roleID, sqlval.Nullable(memberID), sqlval.Nullable(groupID), sqlval.Nullable(actor.MemberID))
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
	var roleID string
	if err := tx.QueryRow(ctx, "select id from roles where 'object' = any(scopes) and key = $1", roleKey).Scan(&roleID); err != nil {
		return invalidCode("validation.role_not_found", roleKey, "ruolo inesistente")
	}
	tag, err := tx.Exec(ctx, `delete from role_assignments where element_id = $1 and role_id = $2
		and (member_id::text = $3 or group_id::text = $4)`, elementID, roleID, memberID, groupID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return addActivity(ctx, tx, elementID, actor.MemberID, "stakeholder_removed", roleKey, withReason(ctx, nil), map[string]any{"member_id": memberID, "group_id": groupID})
}

// Stakeholders elenca i ruoli dell'elemento con il nome del titolare.
func Stakeholders(ctx context.Context, tx pgx.Tx, elementID string) ([]Stakeholder, error) {
	rows, err := tx.Query(ctx, `
		select r.key, r.name, sh.member_id, sh.group_id, coalesce(m.display_name, g.name, u.name, '')
		from role_assignments sh
		join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
		left join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.holder_unit_id
		where sh.element_id = $1 and assignment_active(sh.valid_from, sh.expires_at) order by r.key, 5`, elementID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Stakeholder])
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

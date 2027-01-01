package approval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/engine/notify"
	"regia/internal/engine/visibility"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// DecideInput è la decisione su un passo.
type DecideInput struct {
	Decision   string // approved | approved_with_conditions | rejected | deferred
	Comment    string
	Conditions string
	// ConditionItems: le condizioni una per una, con responsabile e scadenza (conditions.go).
	// Senza, ogni riga di Conditions diventa una voce.
	ConditionItems []ConditionInput
	// MeetingID: decisione presa in seduta dall'organo a cui è assegnato il passo. La
	// registra il presidente o il segretario dell'organo a nome del collegio (anche se
	// non votante); il passo ricorda la seduta.
	MeetingID string
}

// meetingAuthority: il passo è assegnato all'organo della seduta e l'attore ne è
// presidente o segretario.
func meetingAuthority(ctx context.Context, tx pgx.Tx, stepID, meetingID, memberID string) (bool, error) {
	return approvalsql.New(tx).MeetingAuthority(ctx, approvalsql.MeetingAuthorityParams{StepID: stepID, MeetingID: meetingID, MemberID: memberID})
}

// Decide registra la decisione e, se il passo chiude la richiesta, fa avanzare lo stato.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID string, in DecideInput) error {
	conds, err := normalizeDecision(&in)
	if err != nil {
		return err
	}
	q := approvalsql.New(tx)
	lk, active, err := lockPendingStep(ctx, q, stepID, len(conds))
	if err != nil {
		return err
	}
	reqID, elementID, policyID := lk.RequestID, lk.ElementID, lk.PolicyID
	subject, requestedBy, stage, mode, everyone := lk.Subject, lk.RequestedBy, lk.Stage, lk.Mode, lk.Everyone
	ordinal := int(lk.Ordinal)
	byAdmin, onBehalfOf, err := s.authorizeDecision(ctx, tx, actor, stepID, &in, lk)
	if err != nil {
		return err
	}
	if s.Guard != nil && (in.Decision == "approved" || in.Decision == "approved_with_conditions") {
		if err := s.Guard(ctx, tx, elementID, stage); err != nil {
			return err
		}
	}
	// In un passo «devono firmare tutti» con un ruolo, la firma di un titolare non chiude il passo: si
	// registra e si attendono gli altri titolari (un gruppo titolare firma con uno dei suoi membri). La decisione d'ufficio e quella in seduta chiudono il passo da sole.
	if mode == ModeAll && everyone && !byAdmin && in.MeetingID == "" && (in.Decision == "approved" || in.Decision == "approved_with_conditions") {
		if waiting, err := s.signAndWait(ctx, tx, actor, stepID, reqID, elementID, requestedBy, onBehalfOf, &in, conds); waiting {
			return err
		}
	}
	if err := persistDecision(ctx, tx, q, actor, lk, stepID, &in, conds, byAdmin, onBehalfOf); err != nil {
		return err
	}
	outcome, advanced, err := s.requestOutcome(ctx, tx, q, actor, reqID, stepID, ordinal, active, mode, in.Decision)
	if err != nil || advanced {
		return err
	}
	return s.closeDecided(ctx, tx, q, actor, reqID, elementID, policyID, subject, outcome, in.Comment)
}

// persistDecision scrive la decisione, le condizioni, la chiusura degli avvisi, l'attività dell'elemento e il registro.
func persistDecision(ctx context.Context, tx pgx.Tx, q *approvalsql.Queries, actor engine.Actor, lk approvalsql.LockStepForDecisionRow, stepID string,
	in *DecideInput, conds []ConditionInput, byAdmin bool, onBehalfOf *string) error {
	reqID, elementID, requestedBy, mode := lk.RequestID, lk.ElementID, lk.RequestedBy, lk.Mode
	if err := q.RecordDecision(ctx, approvalsql.RecordDecisionParams{StepID: stepID, Decision: in.Decision, Comment: sqlval.OptionalString(in.Comment),
		Conditions: sqlval.OptionalString(in.Conditions), DecidedBy: &actor.MemberID, MeetingID: sqlval.OptionalString(in.MeetingID)}); err != nil {
		return err
	}
	if err := writeConditions(ctx, tx, actor, reqID, stepID, requestedBy, conds); err != nil {
		return err
	}
	// L'avviso di firma si chiude da solo: chi ha deciso (e chi decideva al suo posto) non ha più nulla da fare; se la
	// decisione chiude il passo o la richiesta, vale per tutti i destinatari.
	resolveFor := actor.MemberID
	if in.Decision == "rejected" || in.Decision == "deferred" || mode == ModeAny || byAdmin || in.MeetingID != "" {
		resolveFor = ""
	}
	if err := notify.ResolveApproval(ctx, tx, reqID, resolveFor); err != nil {
		return err
	}
	if onBehalfOf != nil && resolveFor != "" {
		if err := notify.ResolveApproval(ctx, tx, reqID, *onBehalfOf); err != nil {
			return err
		}
	}
	payload := decisionPayload{RequestID: reqID, StepID: stepID, Decision: in.Decision, Conditions: len(conds), OnBehalfOf: onBehalfOf,
		MeetingID: in.MeetingID, ByAdmin: byAdmin}
	if elementID != "" {
		added := decisionActivity{Decision: in.Decision, Comment: in.Comment, Conditions: in.Conditions, ByAdmin: byAdmin}
		if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", "decision", added, nil); err != nil {
			return err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.decision", EntityType: "approval_step", EntityID: stepID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return err
	}
	return nil
}

// normalizeDecision ripulisce i testi della decisione, ne controlla la forma e restituisce le condizioni.
func normalizeDecision(in *DecideInput) ([]ConditionInput, error) {
	in.Comment, in.Conditions = strings.TrimSpace(in.Comment), strings.TrimSpace(in.Conditions)
	var conds []ConditionInput
	switch in.Decision {
	case "approved":
	case "approved_with_conditions":
		var err error
		if conds, err = conditionsFrom(in.ConditionItems, in.Conditions); err != nil {
			return nil, err
		}
		if len(conds) == 0 {
			return nil, engine.Required("conditions", "indica le condizioni dell'approvazione")
		}
		if in.Conditions == "" {
			in.Conditions = conditionsText(conds)
		}
	case "rejected", "deferred":
		if in.Comment == "" {
			return nil, engine.InvalidCode("validation.reason_required", "comment", "serve una motivazione")
		}
	default:
		return nil, engine.InvalidValue("decision", "decisione non valida")
	}
	return conds, nil
}

// lockPendingStep blocca il passo e verifica che sia in attesa e che sia il suo turno; restituisce l'ordinale attivo.
func lockPendingStep(ctx context.Context, q *approvalsql.Queries, stepID string, conditions int) (approvalsql.LockStepForDecisionRow, int, error) {
	lk, err := q.LockStepForDecision(ctx, stepID)
	if errors.Is(err, pgx.ErrNoRows) {
		return lk, 0, engine.ErrNotFound
	}
	if err != nil {
		return lk, 0, err
	}
	if lk.Status != "pending" || lk.Decision != "pending" {
		return lk, 0, ErrNotPending
	}
	if lk.ElementID == "" && conditions > 0 {
		// Senza un elemento le condizioni non si leggerebbero da nessuna parte.
		return lk, 0, engine.InvalidCode("validation.approval.no_conditions", "decision", "questa approvazione non si può condizionare: approva, oppure respingi e scrivi perché")
	}
	activeOrdinal, err := q.ActiveOrdinal(ctx, lk.RequestID)
	if err != nil {
		return lk, 0, err
	}
	if int(lk.Ordinal) != int(activeOrdinal) {
		return lk, 0, ErrNotYourTurn
	}
	return lk, int(activeOrdinal), nil
}

// authorizeDecision decide se l'attore può decidere il passo, per sé, per delega o d'ufficio; restituisce se la
// decisione è d'ufficio e per conto di chi si decide.
func (s *Service) authorizeDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID string, in *DecideInput,
	lk approvalsql.LockStepForDecisionRow) (bool, *string, error) {
	var ok bool
	var onBehalfOf *string
	var why string
	var err error
	if in.MeetingID != "" {
		ok, err = meetingAuthority(ctx, tx, stepID, in.MeetingID, actor.MemberID)
	} else {
		ok, onBehalfOf, why, err = mayDecideWhy(ctx, tx, stepID, actor.MemberID)
	}
	if err != nil {
		return false, nil, err
	}
	var denied error
	switch {
	case why == ExcludedContributor:
		denied = fmt.Errorf("%w: la verifica richiede una persona indipendente dal lavoro della fase", engine.ErrForbidden)
	case why == ExcludedRequested:
		denied = ErrSelfApproval
	case why == ExcludedOpened:
		denied = ErrOwnRequest
	case why == ExcludedDecided:
		denied = ErrOtherStep
	case !ok:
		denied = engine.ErrForbidden
	case s.separate[lk.Subject] && lk.RequestedBy != "" && lk.RequestedBy == actor.MemberID:
		denied = ErrSelfApproval
	}
	if denied == nil {
		return false, onBehalfOf, nil
	}
	// Decisione d'ufficio: chi amministra l'organizzazione decide il passo attivo anche se non è tra
	// chi lo decide e anche su una richiesta sua; anche in seduta, al posto di chi presiede (il modulo delle
	// sedute registra la decisione d'ufficio sull'organo). Storia e audit lo segnano (by_admin).
	if !AdminDecides(actor) {
		return false, nil, denied
	}
	if in.Comment == "" {
		in.Comment = engine.ByAdminReasonOf(ctx)
	}
	// La motivazione è obbligatoria e chi avrebbe deciso il passo riceve l'avviso (ufficio.go). Il codice è
	// quello di ogni azione d'ufficio: il client la chiede nel dialogo unico, da qualunque pagina si decida.
	if in.Comment == "" {
		who := ""
		if why == "" { // se l'attore è tra chi decide, «al posto di …» farebbe il suo nome
			// SQL testuale: approverLabelSQL è una costante condivisa con il file della riassegnazione.
			if err := tx.QueryRow(ctx, approverLabelSQL, stepID).Scan(&who); err != nil {
				return false, nil, err
			}
		}
		return false, nil, engine.ErrByAdminReason(who)
	}
	if err := notifyByAdmin(ctx, tx, actor, stepID, lk.RequestID, lk.ElementID, lk.Stage, in.Decision, in.Comment); err != nil {
		return false, nil, err
	}
	return true, nil, nil
}

// signAndWait registra la firma di un titolare; waiting è vero quando il passo resta aperto e la decisione si ferma qui.
func (s *Service) signAndWait(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID, reqID, elementID, requestedBy string,
	onBehalfOf *string, in *DecideInput, conds []ConditionInput) (waiting bool, err error) {
	done, err := s.sign(ctx, tx, actor, stepID, reqID, elementID, requestedBy, onBehalfOf, in, conds)
	if err != nil || !done {
		if err == nil {
			// Ha firmato: il suo avviso non serve più (gli altri titolari restano in attesa).
			err = notify.ResolveApproval(ctx, tx, reqID, actor.MemberID)
		}
		return true, err
	}
	return false, nil
}

// requestOutcome calcola l'esito della richiesta dopo la decisione; advanced è vero quando restano passi da
// firmare, già attivati, e la richiesta non si chiude.
func (s *Service) requestOutcome(ctx context.Context, tx pgx.Tx, q *approvalsql.Queries, actor engine.Actor, reqID, stepID string,
	ordinal, active int, mode, decision string) (outcome string, advanced bool, err error) {
	switch decision {
	case "rejected", "deferred":
		return decision, false, q.SkipPendingSteps(ctx, reqID)
	}
	if mode == ModeAny {
		// «ne basta uno»: la prima firma chiude il passo, gli altri approvatori dello stesso passo non servono più.
		if err := q.SkipOtherAlternatives(ctx, approvalsql.SkipOtherAlternativesParams{RequestID: reqID, Ordinal: int16(ordinal), StepID: stepID}); err != nil {
			return "", false, err
		}
	}
	tally, err := q.StepTally(ctx, reqID)
	if err != nil {
		return "", false, err
	}
	if tally.Pending > 0 {
		// Se il gruppo di passi corrente è concluso si attiva il successivo, e i suoi
		// assegnatari ricevono la notifica.
		if err := q.RefreshAssignees(ctx, reqID); err != nil {
			return "", false, err
		}
		if err := climbBlockedSteps(ctx, tx, actor, reqID); err != nil {
			return "", false, err
		}
		return "", true, notify.ApprovalActive(ctx, tx, actor.MemberID, reqID, active)
	}
	if tally.WithConditions {
		return "approved_with_conditions", false, nil
	}
	return "approved", false, nil
}

// closeDecided chiude la richiesta con l'esito e ne applica le conseguenze.
func (s *Service) closeDecided(ctx context.Context, tx pgx.Tx, q *approvalsql.Queries, actor engine.Actor, reqID, elementID, policyID, subject, outcome, comment string) error {
	if err := q.CloseRequest(ctx, approvalsql.CloseRequestParams{ID: reqID, Status: outcome}); err != nil {
		return err
	}
	if err := notify.ResolveApproval(ctx, tx, reqID, ""); err != nil {
		return err
	}
	if err := q.RefreshAssignees(ctx, reqID); err != nil {
		return err
	}
	return s.finish(ctx, tx, actor, reqID, elementID, policyID, subject, outcome, comment)
}

// finish applica l'esito di una richiesta già chiusa. L'esito tocca tutto ciò che la richiesta riguarda, non solo ciò che
// vede chi ha messo l'ultima firma.
func (s *Service) finish(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, elementID, policyID, subject, outcome, comment string) error {
	return visibility.WithFullView(ctx, tx, func() error {
		return s.apply(ctx, tx, actor, reqID, elementID, policyID, subject, outcome, comment)
	})
}

// apply è la reazione del modulo (budget, trasferimenti…) oppure il passaggio di fase previsto dalla politica.
func (s *Service) apply(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, elementID, policyID, subject, outcome, comment string) error {
	// Budget e trasferimenti: l'esito lo applica il modulo, lo stato dell'elemento non cambia.
	if fn, ok := s.closers[subject]; ok {
		return fn(ctx, tx, actor, reqID, outcome, comment)
	}
	var p Policy
	if policyID != "" {
		// Gli esiti della versione con cui la richiesta si è aperta (policies.go).
		raw, err := requestRules(ctx, tx, reqID, policyID)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
	}
	to := map[string]string{"approved": p.Outcomes.Approve, "approved_with_conditions": p.Outcomes.Approve,
		"rejected": p.Outcomes.Reject, "deferred": p.Outcomes.Defer}[outcome]
	if to == "" {
		return nil
	}
	_, err := s.eng.Transition(ctx, tx, actor, elementID, to, comment, engine.TransitionOpts{System: true})
	return err
}

// mayDecideWhy: l'attore può decidere il passo (direttamente o da sostituto) e non ne è escluso;
// restituisce anche il motivo dell'esclusione, quando l'attore sarebbe tra chi decide.
func mayDecideWhy(ctx context.Context, tx pgx.Tx, stepID, memberID string) (bool, *string, string, error) {
	ok, from, err := mayDecideRaw(ctx, tx, stepID, memberID)
	if err != nil || !ok {
		return false, nil, "", err
	}
	why, err := excludedWhy(ctx, tx, stepID, memberID)
	if err != nil || why != "" {
		return false, nil, why, err
	}
	if from != nil {
		// Da sostituto: vale l'esclusione di chi ha delegato. Fra più deleganti si sceglie uno non escluso.
		froms, err := delegatorsFor(ctx, tx, stepID, memberID)
		if err != nil {
			return false, nil, "", err
		}
		first := ""
		for _, f := range froms {
			w, err := excludedWhy(ctx, tx, stepID, f)
			if err != nil {
				return false, nil, "", err
			}
			if w == "" {
				return true, &f, "", nil
			}
			if first == "" {
				first = w
			}
		}
		return false, nil, first, nil
	}
	return true, nil, "", nil
}

// delegatorsFor: chi, tra quelli che possono decidere il passo, ha delegato oggi le approvazioni al membro.
func delegatorsFor(ctx context.Context, tx pgx.Tx, stepID, memberID string) ([]string, error) {
	// SQL testuale: compone candidatesSQL, condiviso con altri file e non esprimibile come query sqlc.
	rows, err := tx.Query(ctx, `select distinct d.from_member_id::text from delegations d
		where d.to_member_id = $2 and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to
		  and d.from_member_id in (`+candidatesSQL+`) order by 1`, stepID, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// mayDecideRaw: l'attore è tra i candidati, oppure ha una delega valida da uno di loro. Non guarda la
// separazione dei passi (mayDecideWhy): serve anche a dire chi vede la richiesta.
func mayDecideRaw(ctx context.Context, tx pgx.Tx, stepID, memberID string) (bool, *string, error) {
	var direct bool
	// SQL testuale: compone candidatesSQL, condiviso con altri file e non esprimibile come query sqlc.
	if err := tx.QueryRow(ctx, `select exists (select 1 from (`+candidatesSQL+`) c(member_id) where c.member_id = $2)`, stepID, memberID).Scan(&direct); err != nil {
		return false, nil, err
	}
	if direct {
		return true, nil, nil
	}
	var from string
	err := tx.QueryRow(ctx, `select d.from_member_id from delegations d
		where d.to_member_id = $2 and d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to
		  and d.from_member_id in (`+candidatesSQL+`) limit 1`, stepID, memberID).Scan(&from)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	return true, &from, nil
}

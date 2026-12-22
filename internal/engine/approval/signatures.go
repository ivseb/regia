package approval

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/approvalsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// «devono firmare tutti» / «ne basta uno».
//
// Un passo di «Chi approva» ha una modalità. Con «ne basta uno» la prima firma chiude il passo (gli altri
// approvatori dello stesso passo non servono più). Con «devono firmare tutti» il passo si chiude quando ha
// firmato ogni persona che lo può decidere: ogni titolare del ruolo (le persone, i gruppi e gli organi sono già
// una decisione sola; un gruppo titolare firma con uno dei suoi membri). Le firme intermedie stanno in
// approval_step_signatures; il passo resta in attesa finché ne manca una. Chi ha chiesto l'approvazione o ha
// deciso un altro passo non è tra quelle
// attese (separazione dei compiti), così il passo non si blocca per chi non può firmare.

// signersLeft conta i titolari del ruolo che devono ancora firmare il passo. Un titolare è una persona o un
// gruppo (in questo caso firma uno dei suoi membri); è già a posto se una firma viene da lui, e non è atteso
// se nessuno dei suoi membri può firmare (ha chiesto l'approvazione o ha deciso un altro passo).
func signersLeft(ctx context.Context, tx pgx.Tx, stepID string) (int, error) {
	q := approvalsql.New(tx)
	hs, err := q.SignerHolders(ctx, stepID)
	if err != nil {
		return 0, err
	}
	left := 0
	for _, h := range hs {
		members := []string{h.MemberID}
		if h.GroupID != "" {
			if members, err = q.GroupMemberIDs(ctx, h.GroupID); err != nil {
				return 0, err
			}
		}
		if len(members) == 0 {
			continue
		}
		signed, err := q.HasSignedAny(ctx, approvalsql.HasSignedAnyParams{StepID: stepID, Members: members})
		if err != nil {
			return 0, err
		}
		if signed {
			continue
		}
		expected := false
		for _, m := range members {
			if why, err := excludedWhy(ctx, tx, stepID, m); err != nil {
				return 0, err
			} else if why == "" {
				expected = true
				break
			}
		}
		if expected {
			left++
		}
	}
	return left, nil
}

// sign registra la firma in un passo «tutti». Restituisce true se con questa firma il passo è completo (la
// decisione prosegue come sempre, con l'esito unito: «con condizioni» se qualcuno le ha poste); false se
// mancano ancora firme: allora registra la firma, la storia e il registro e non chiude il passo.
func (s *Service) sign(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID, reqID, elementID, requestedBy string,
	onBehalfOf *string, in *DecideInput, conds []ConditionInput) (bool, error) {
	signer := actor.MemberID
	if onBehalfOf != nil {
		signer = *onBehalfOf
	}
	// Una persona dà una sola firma per passo: chi ha firmato per sé non firma anche per chi gli ha delegato,
	// e viceversa. Altrimenti con una delega due firme «di tutti» verrebbero dalla stessa mano.
	q := approvalsql.New(tx)
	already, err := q.HasSignedBy(ctx, approvalsql.HasSignedByParams{StepID: stepID, MemberID: actor.MemberID})
	if err != nil {
		return false, err
	}
	if already {
		return false, engine.InvalidCode("validation.approval.already_signed", "decision", "hai già firmato questo passo: mancano le firme delle altre persone")
	}
	inserted, err := q.InsertSignature(ctx, approvalsql.InsertSignatureParams{StepID: stepID, MemberID: signer, Decision: in.Decision,
		Comment: sqlval.OptionalString(in.Comment), Conditions: sqlval.OptionalString(in.Conditions), SignedBy: actor.MemberID})
	if err != nil {
		return false, err
	}
	if inserted == 0 {
		return false, engine.InvalidCode("validation.approval.already_signed", "decision", "hai già firmato questo passo: mancano le firme delle altre persone")
	}
	left, err := signersLeft(ctx, tx, stepID)
	if err != nil {
		return false, err
	}
	if left == 0 {
		// Passo completo: l'esito unisce le firme (una con condizioni basta a dire «con condizioni»).
		sigs, err := q.StepSignatures(ctx, stepID)
		if err != nil {
			return false, err
		}
		var texts []string
		with := false
		for _, sg := range sigs {
			if sg.Decision == "approved_with_conditions" {
				with = true
			}
			if sg.Conditions != "" {
				texts = append(texts, sg.Conditions)
			}
		}
		if with {
			in.Decision = "approved_with_conditions"
			in.Conditions = strings.Join(texts, "\n")
		}
		return true, nil
	}
	if err := writeConditions(ctx, tx, actor, reqID, stepID, requestedBy, conds); err != nil {
		return false, err
	}
	payload := signaturePayload{RequestID: reqID, StepID: stepID, Decision: in.Decision, Signature: true, Left: left, OnBehalfOf: onBehalfOf}
	if elementID != "" {
		if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", "signature",
			signatureActivity{Decision: in.Decision, Comment: in.Comment, Conditions: in.Conditions, Left: left}, nil); err != nil {
			return false, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.signature", EntityType: "approval_step", EntityID: stepID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return false, err
	}
	// Chi ha firmato esce da chi deve ancora decidere il passo.
	return false, q.RefreshAssignees(ctx, reqID)
}

// fillSignatures aggiunge ai passi la modalità, chi ha firmato e quante firme mancano.
func fillSignatures(ctx context.Context, tx pgx.Tx, actor engine.Actor, steps []StepView) error {
	if len(steps) == 0 {
		return nil
	}
	ids := make([]string, len(steps))
	for i, st := range steps {
		ids[i] = st.ID
	}
	q := approvalsql.New(tx)
	modes, err := q.StepModes(ctx, ids)
	if err != nil {
		return err
	}
	type info struct {
		mode     string
		everyone bool
	}
	infos := map[string]info{}
	for _, m := range modes {
		infos[m.ID] = info{m.Mode, m.Everyone}
	}
	sigs, err := q.SignaturesOfSteps(ctx, ids)
	if err != nil {
		return err
	}
	signed := map[string][]string{}
	mine := map[string]bool{}
	for _, sg := range sigs {
		signed[sg.StepID] = append(signed[sg.StepID], sg.Name)
		if sg.MemberID == actor.MemberID {
			mine[sg.StepID] = true
		}
	}
	for i := range steps {
		st := &steps[i]
		inf := infos[st.ID]
		st.Mode = inf.mode
		st.Signed = signed[st.ID]
		st.YouSigned = mine[st.ID]
		if inf.mode == ModeAll && inf.everyone && st.Decision == "pending" {
			n, err := signersLeft(ctx, tx, st.ID)
			if err != nil {
				return err
			}
			st.Missing = n
			st.Everyone = true
		}
	}
	return nil
}

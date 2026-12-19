package approval

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	rows, err := tx.Query(ctx, `select coalesce(coalesce(sh.member_id, um.member_id)::text, ''), coalesce(sh.group_id::text, '')
		from approval_steps st
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		join roles r on r.tenant_id = st.tenant_id and r.key = st.approver_role_key
		join role_assignments sh on sh.tenant_id = st.tenant_id and sh.element_id = rq.element_id and sh.role_id = r.id
			and assignment_active(sh.valid_from, sh.expires_at)
		left join unit_members um on um.tenant_id = sh.tenant_id and um.unit_id = sh.holder_unit_id
			and (um.valid_to is null or um.valid_to >= current_date)
		where st.id = $1 and (sh.member_id is not null or sh.group_id is not null or um.member_id is not null)`, stepID)
	if err != nil {
		return 0, err
	}
	type holder struct{ member, group string }
	var hs []holder
	var h holder
	if _, err := pgx.ForEachRow(rows, []any{&h.member, &h.group}, func() error { hs = append(hs, h); return nil }); err != nil {
		return 0, err
	}
	left := 0
	for _, h := range hs {
		members := []string{h.member}
		if h.group != "" {
			rows, err := tx.Query(ctx, `select m::text from group_effective_members($1::uuid) m`, h.group)
			if err != nil {
				return 0, err
			}
			if members, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
				return 0, err
			}
		}
		if len(members) == 0 {
			continue
		}
		var signed bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from approval_step_signatures where step_id = $1 and member_id::text = any($2))`, stepID, members).Scan(&signed); err != nil {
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
	var already bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from approval_step_signatures
		where step_id = $1 and coalesce(signed_by, member_id) = $2)`, stepID, actor.MemberID).Scan(&already); err != nil {
		return false, err
	}
	if already {
		return false, engine.InvalidCode("validation.approval.already_signed", "decision", "hai già firmato questo passo: mancano le firme delle altre persone")
	}
	tag, err := tx.Exec(ctx, `insert into approval_step_signatures (tenant_id, step_id, member_id, decision, comment, conditions, signed_by)
		values (app_tenant(), $1, $2, $3, $4, $5, $6) on conflict do nothing`, stepID, signer, in.Decision, sqlval.Nullable(in.Comment), sqlval.Nullable(in.Conditions), actor.MemberID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, engine.InvalidCode("validation.approval.already_signed", "decision", "hai già firmato questo passo: mancano le firme delle altre persone")
	}
	left, err := signersLeft(ctx, tx, stepID)
	if err != nil {
		return false, err
	}
	if left == 0 {
		// Passo completo: l'esito unisce le firme (una con condizioni basta a dire «con condizioni»).
		rows, err := tx.Query(ctx, `select decision, coalesce(conditions, '') from approval_step_signatures where step_id = $1 order by signed_at, member_id`, stepID)
		if err != nil {
			return false, err
		}
		var texts []string
		with := false
		for rows.Next() {
			var d, c string
			if err := rows.Scan(&d, &c); err != nil {
				rows.Close()
				return false, err
			}
			if d == "approved_with_conditions" {
				with = true
			}
			if c != "" {
				texts = append(texts, c)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return false, err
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
	payload := map[string]any{"request_id": reqID, "step_id": stepID, "decision": in.Decision, "signature": true, "left": left}
	if onBehalfOf != nil {
		payload["on_behalf_of"] = *onBehalfOf
	}
	if elementID != "" {
		if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", "signature",
			map[string]any{"decision": in.Decision, "comment": in.Comment, "conditions": in.Conditions, "left": left}, nil); err != nil {
			return false, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "approval.signature", EntityType: "approval_step", EntityID: stepID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return false, err
	}
	// Chi ha firmato esce da chi deve ancora decidere il passo.
	_, err = tx.Exec(ctx, "select approval_refresh_assignees($1)", reqID)
	return false, err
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
	rows, err := tx.Query(ctx, `select st.id::text, coalesce(st.mode, ''), (st.approver_role_key is not null)
		from approval_steps st where st.id::text = any($1)`, ids)
	if err != nil {
		return err
	}
	type info struct {
		mode     string
		everyone bool
	}
	infos := map[string]info{}
	var id string
	var in info
	if _, err := pgx.ForEachRow(rows, []any{&id, &in.mode, &in.everyone}, func() error { infos[id] = in; return nil }); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `select sg.step_id::text, coalesce(a.display_name,m.display_name), coalesce(sg.signed_by,sg.member_id)::text
		from approval_step_signatures sg
		join members m on m.tenant_id = sg.tenant_id and m.id = sg.member_id
		left join members a on a.tenant_id = sg.tenant_id and a.id = sg.signed_by
		where sg.step_id::text = any($1) order by sg.signed_at, m.display_name`, ids)
	if err != nil {
		return err
	}
	signed := map[string][]string{}
	mine := map[string]bool{}
	var name, member string
	if _, err := pgx.ForEachRow(rows, []any{&id, &name, &member}, func() error {
		signed[id] = append(signed[id], name)
		if member == actor.MemberID {
			mine[id] = true
		}
		return nil
	}); err != nil {
		return err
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

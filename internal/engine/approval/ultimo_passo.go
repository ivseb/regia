package approval

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/sqlval"
)

// DecidingLastStep dice a chi vuole decidere il passo stepID se può farlo (direttamente, da sostituto, d'ufficio
// o, per un passo di un organo, come presidente o segretario) e se è l'ultimo passo da decidere della richiesta,
// cioè quello che la chiude. Serve a chi prepara l'esito prima della decisione (budget: «Importo approvato»,
// finance.SetApprovedAmount). Restituisce ErrNotPending se il passo o la richiesta sono già decisi.
func (s *Service) DecidingLastStep(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID string) (requestID, subject string, last bool, err error) {
	if !engine.IsUUID(stepID) {
		return "", "", false, engine.ErrNotFound
	}
	var reqStatus, decision string
	err = tx.QueryRow(ctx, `select st.request_id::text, rq.subject, rq.status, st.decision
		from approval_steps st join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		where st.id = $1`, stepID).Scan(&requestID, &subject, &reqStatus, &decision)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, engine.ErrNotFound
	}
	if err != nil {
		return "", "", false, err
	}
	if reqStatus != "pending" || decision != "pending" {
		return requestID, subject, false, ErrNotPending
	}
	ok, _, _, err := mayDecideWhy(ctx, tx, stepID, actor.MemberID)
	if err != nil {
		return "", "", false, err
	}
	if !ok && !AdminDecides(actor) {
		// Presidente o segretario dell'organo a cui è assegnato il passo: registrano la decisione in seduta.
		if err := tx.QueryRow(ctx, `select exists (select 1 from approval_steps st
			join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
			where st.id = $1 and $2::uuid in (b.chair_id, b.secretary_id))`, stepID, sqlval.Nullable(actor.MemberID)).Scan(&ok); err != nil {
			return "", "", false, err
		}
		if !ok {
			return "", "", false, engine.ErrForbidden
		}
	}
	var pending int
	if err := tx.QueryRow(ctx, `select count(*) from approval_steps where request_id = $1 and decision = 'pending'`, requestID).Scan(&pending); err != nil {
		return "", "", false, err
	}
	return requestID, subject, pending == 1, nil
}

// AwaitedBy dice se l'attore è tra chi attende di decidere la richiesta: può decidere uno dei suoi passi in
// attesa (direttamente o da sostituto), oppure fa parte dell'organo a cui un passo in attesa è assegnato (anche
// senza voto, come presidente o segretario). Serve a mostrare a chi decide in seduta i numeri dello stanziamento
// del budget senza dargli la lettura della finanza (finance.AllocationForDecision).
func (s *Service) AwaitedBy(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (bool, error) {
	if actor.MemberID == "" || !engine.IsUUID(requestID) {
		return false, nil
	}
	rows, err := tx.Query(ctx, `select id::text from approval_steps where request_id = $1 and decision = 'pending'`, requestID)
	if err != nil {
		return false, err
	}
	steps, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	for _, id := range steps {
		if ok, _, err := mayDecideRaw(ctx, tx, id, actor.MemberID); err != nil || ok {
			return ok, err
		}
		var inBody bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from approval_steps st
			join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
			where st.id = $1 and ($2::uuid in (b.chair_id, b.secretary_id)
			   or exists (select 1 from body_effective_members(b.id) bm where bm.member_id = $2::uuid)))`, id, actor.MemberID).Scan(&inBody); err != nil {
			return false, err
		}
		if inBody {
			return true, nil
		}
	}
	return false, nil
}

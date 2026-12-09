package finance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
)

// Una catena sola per budget e richiesta (G13).
//
// Con «Insieme» (ApprovalTogether) chi approva il budget approva anche la richiesta, una volta sola:
//   - se la richiesta entra nella fase che chiede un'approvazione e il suo budget è già stato approvato dalla
//     catena, l'approvazione si chiude subito (togetherNote, registrata nel motore con Together);
//   - se la richiesta è già in attesa quando il budget viene approvato, si chiude allo stesso modo
//     (closeTogether, da closeBudget).
//
// Nessuno viene saltato in silenzio: si salta solo il passo il cui approvatore (stesso ruolo, stesso organo o
// stessa persona) ha già approvato il budget; gli altri passi restano da decidere e la richiesta li aspetta,
// con una nota nella cronologia e nel registro («approval.together_partial») che dice chi è coperto e chi resta.
//
// Per prudenza vale solo se la catena del budget ha avuto almeno una decisione di approvazione di una persona:
// un budget approvato senza passi (nessuna politica, regola senza passi) non copre la richiesta. Una revisione
// successiva del budget resta un'approvazione a sé; un budget respinto non cambia nulla alla richiesta.
// Con «Separatamente» (ApprovalSeparate) tutto resta com'era.
const (
	ApprovalTogether = "together"
	ApprovalSeparate = "separate"
)

// togetherNote: la nota «Approvata insieme al budget…» se la richiesta dell'elemento si approva già con il
// budget; vuota altrimenti.
func (s *Service) togetherNote(ctx context.Context, tx pgx.Tx, el *engine.Element) (approval.Together, error) {
	if el.TypeKey != requestType {
		return approval.Together{}, nil
	}
	st, err := GetBudgetSettings(ctx, tx)
	if err != nil || st.ApprovalMode != ApprovalTogether {
		return approval.Together{}, err
	}
	var fy, reqID string
	var version int
	var at *time.Time
	err = tx.QueryRow(ctx, `select fy.name, b.version, b.approved_at, b.approval_request_id::text
		from budgets b join fiscal_years fy on fy.tenant_id = b.tenant_id and fy.id = b.fiscal_year_id
		where b.element_id = $1 and b.status = 'approved' and b.kind <> 'forecast'
		  and exists (select 1 from approval_steps st where st.request_id = b.approval_request_id
		              and st.decision in ('approved', 'approved_with_conditions'))
		order by b.approved_at desc nulls last limit 1`, el.ID).Scan(&fy, &version, &at, &reqID)
	if errors.Is(err, pgx.ErrNoRows) {
		return approval.Together{}, nil
	}
	if err != nil {
		return approval.Together{}, err
	}
	return approval.Together{Note: togetherText(fy, version, at), RequestID: reqID}, nil
}

func togetherText(fy string, version int, at *time.Time) string {
	if at == nil {
		return fmt.Sprintf("Approvata insieme al budget %s · v%d", fy, version)
	}
	return fmt.Sprintf("Approvata insieme al budget %s · v%d il %s", fy, version, at.Format("02/01/2006"))
}

// closeTogether: il budget è appena stato approvato dalla sua catena; se la richiesta è in attesa di
// approvazione e l'organizzazione approva insieme, la chiude con la nota.
func (s *Service) closeTogether(ctx context.Context, tx pgx.Tx, actor engine.Actor, budgetID string) error {
	st, err := GetBudgetSettings(ctx, tx)
	if err != nil || st.ApprovalMode != ApprovalTogether {
		return err
	}
	var elementID, fy, srcID string
	var version int
	var at *time.Time
	var human bool
	if err := tx.QueryRow(ctx, `select b.element_id::text, b.approval_request_id::text, fy.name, b.version, b.approved_at,
			b.kind <> 'forecast' and (select et.key from elements e join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id where e.id = b.element_id) = $2 and exists (
			select 1 from approval_steps st where st.request_id = b.approval_request_id and st.decision in ('approved', 'approved_with_conditions'))
		from budgets b join fiscal_years fy on fy.tenant_id = b.tenant_id and fy.id = b.fiscal_year_id where b.id = $1`, budgetID, requestType).
		Scan(&elementID, &srcID, &fy, &version, &at, &human); err != nil {
		return err
	}
	if !human {
		return nil
	}
	_, err = s.ap.CloseTogether(ctx, tx, actor, elementID, srcID, togetherText(fy, version, at))
	return err
}

package todo

import (
	"context"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand"
	"regia/internal/modules/todo"
	"regia/internal/platform/auth"
)

type budgetAskOut struct {
	// Sent: quante persone sono state avvisate; Already: la richiesta era già partita da poco.
	Sent    int  `json:"sent"`
	Already bool `json:"already"`
}

// askBudget chiede alla finanza di preparare il budget di una richiesta ferma in attesa del budget, avvisando chi lo prepara.
// Risponde con quante persone sono state avvisate e se la richiesta era già partita da poco; se il budget è già approvato la richiesta è respinta.
func (s *Server) askBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (budgetAskOut, error) {
		return s.budgetAsk(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) budgetAsk(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (budgetAskOut, error) {
	var out budgetAskOut
	if actor.MemberID == "" {
		return out, engine.ErrForbidden
	}
	el, err := s.Engine.Get(ctx, tx, actor, ref)
	if err != nil {
		return out, err
	}
	st, err := demand.BudgetStateOf(ctx, tx, el.ID)
	if err != nil {
		return out, err
	}
	if st.Approved {
		return out, engine.InvalidCode("validation.budget.ask_approved", "budget", "il budget è già approvato")
	}
	if out.Already, err = todo.BudgetAskedRecently(ctx, tx, el.ID); err != nil {
		return out, err
	}
	if out.Already {
		return out, nil
	}
	who, err := todo.BudgetPreparers(ctx, tx)
	if err != nil {
		return out, err
	}
	sent, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: el.ID, ActorID: actor.MemberID, Members: who},
		budgetAskNotice{Event: todo.BudgetAskEvent, Title: el.Title})
	out.Sent = len(sent)
	return out, err
}

// budgetAskNotice è il contenuto della notifica ai preparatori del budget.
type budgetAskNotice struct {
	Event string `json:"event"`
	Title string `json:"title"`
}

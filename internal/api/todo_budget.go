package api

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand"
	"regia/internal/modules/todo"
	"regia/internal/platform/auth"
)

// «Chiedi il budget alla finanza». La richiesta ferma per il budget diceva
// «preparalo in Finanza», ma chi non ha finance.read (per esempio il demand manager) non apre la
// finanza: la finanza non riceveva niente e la richiesta non compariva nel «Da fare» di nessuno.
//
// Ora chi non apre la finanza ha il pulsante «Chiedi il budget alla finanza»: il clic avvisa chi ha
// finance.write (o, se nessuno ce l'ha, chi amministra l'organizzazione) e mette nel loro «Da fare»
// la voce «Budget da preparare», finché il budget non è inviato in approvazione o approvato. Una
// seconda richiesta nello stesso giorno non avvisa di nuovo.
//
//	POST /api/v1/elements/{ref}/budget-ask   → {sent, already}

type budgetAskOut struct {
	// Sent: quante persone sono state avvisate; Already: la richiesta era già partita da poco.
	Sent    int  `json:"sent"`
	Already bool `json:"already"`
}

func (s *Server) askBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (budgetAskOut, error) {
		return s.budgetAsk(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) budgetAsk(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (budgetAskOut, error) {
	var out budgetAskOut
	if actor.MemberID == "" {
		return out, engine.ErrForbidden
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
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
	sent, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: el.ID, ActorID: actor.MemberID, Members: who,
		Payload: map[string]any{"event": todo.BudgetAskEvent, "title": el.Title}})
	out.Sent = len(sent)
	return out, err
}

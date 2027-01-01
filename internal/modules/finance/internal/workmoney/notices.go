// Package workmoney dice che cosa succede ai soldi di una richiesta o di un progetto che si annulla, finisce o riparte: nella
// conferma del passaggio, e dopo a chi lo segue.
package workmoney

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/i18n"
)

func init() {
	i18n.Register(map[string]i18n.Msg{
		"finance.work.name": {It: "Soldi del lavoro", En: "Money of this work"},
		"finance.work.cancelled": {
			It: "{amount} del suo budget approvato tornano liberi per altri lavori. Se riparte li riprende, ma solo se ci sono ancora.",
			En: "{amount} of its approved budget becomes free for other work. If it restarts it takes them back, but only if they are still there.",
		},
		"finance.work.finished": {It: "{amount} del suo budget non sono stati spesi: tornano liberi per altri lavori.",
			En: "{amount} of its budget was not spent: it becomes free for other work."},
		"finance.work.finished_later": {It: "{amount} del suo budget non sono stati spesi: tornano liberi per altri lavori appena è finito anche {rest}.",
			En: "{amount} of its budget was not spent: it becomes free for other work as soon as {rest} is finished too."},
		"finance.work.rest": {It: "il resto del lavoro", En: "the rest of the work"},
		"finance.work.held": {
			It: "{amount} restano fermi sulla richiesta {rest}, che non si chiude con il progetto. Per renderli liberi chiudi anche lei, oppure usa «Libera i soldi della richiesta» nel progetto annullato.",
			En: "{amount} stays locked on request {rest}, which does not close with the project. To free it close the request too, or use “Free the request's money” in the cancelled project.",
		},
		"finance.work.held_confidential": {It: "riservata", En: "(confidential)"},
		"finance.work.pending_budget": {It: "Si ritira il suo budget di {amount} in attesa di approvazione: nessuno dovrà più deciderlo.",
			En: "Its budget of {amount} waiting for approval is withdrawn: nobody has to decide on it any more."},
		"finance.work.pending_transfer": {It: "Si ritirano gli spostamenti di soldi in attesa di approvazione, per {amount}.",
			En: "The money transfers waiting for approval are withdrawn, for {amount}."},
		"finance.work.lost": {It: "{amount} del suo budget non sono più disponibili: riparte senza, e vanno chiesti di nuovo.",
			En: "{amount} of its budget is no longer available: it restarts without it, and it has to be asked for again."},
	})
}

// Source è ciò che gli avvisi chiedono alla finanza.
type Source struct {
	// Read esegue una lettura con la visibilità della finanza. Gli importi qui sono somme del lavoro, che chi lo vede può
	// leggere anche senza quel permesso.
	Read func(ctx context.Context, tx pgx.Tx, fn func() error) error
	// WouldLose: quanti soldi il lavoro non ritroverebbe ripartendo adesso.
	WouldLose func(ctx context.Context, tx pgx.Tx, elementID string) (int64, error)
}

// Notices avvisa dei soldi che tornano liberi, delle approvazioni che si ritirano e dei soldi che non tornano.
func (s Source) Notices(ctx context.Context, tx pgx.Tx, el *engine.Element, step engine.TransitionStep) ([]engine.TransitionWarning, error) {
	var out []engine.TransitionWarning
	lang := i18n.Lang(ctx)
	note := func(key, text string, cents int64, rest string) {
		if cents > 0 {
			out = append(out, engine.TransitionWarning{Key: key, Name: i18n.T(lang, "finance.work.name"),
				Message: i18n.T(lang, text, i18n.P{"amount": notify.Amount(lang, cents), "rest": rest})})
		}
	}
	err := s.Read(ctx, tx, func() error {
		cancelled := step.To.Category == "cancelled"
		switch {
		case cancelled || step.To.Category == "done":
			q := budgetsql.New(tx)
			left, err := q.MoneyLeftByClosing(ctx, budgetsql.MoneyLeftByClosingParams{ElementID: el.ID, Cancelled: cancelled})
			if err != nil {
				return err
			}
			switch {
			case cancelled:
				note("budget_freed", "finance.work.cancelled", left.Cents, "")
			case left.StillOpen > 0:
				rest := i18n.T(lang, "finance.work.rest")
				if int64(len(left.OpenKeys)) == left.StillOpen {
					rest = strings.Join(left.OpenKeys, ", ")
				}
				note("budget_freed", "finance.work.finished_later", left.Cents, rest)
			default:
				note("budget_freed", "finance.work.finished", left.Cents, "")
			}
			if !cancelled {
				return nil
			}
			held, err := q.MoneyHeldByRequests(ctx, el.ID)
			if err != nil {
				return err
			}
			names := strings.Join(held.Refs, ", ")
			if names == "" {
				names = i18n.T(lang, "finance.work.held_confidential")
			}
			note("budget_held", "finance.work.held", held.Cents, names)
			pending, err := q.PendingMoneyDecisions(ctx, el.ID)
			note("budget_withdrawn", "finance.work.pending_budget", pending.BudgetCents, "")
			note("transfers_withdrawn", "finance.work.pending_transfer", pending.TransferCents, "")
			return err
		case step.From.Category == "cancelled" || step.From.Category == "done":
			lost, err := s.WouldLose(ctx, tx, el.ID)
			note("budget_lost", "finance.work.lost", lost, "")
			return err
		}
		return nil
	})
	return out, err
}

// TellLost avvisa chi ha fatto ripartire il lavoro e chi lo segue che una parte dei suoi soldi non è tornata.
func TellLost(ctx context.Context, tx pgx.Tx, a engine.Actor, elementID string, cents int64) error {
	if cents <= 0 {
		return nil
	}
	n := notify.Notice{Kind: notify.KindBudget, ElementID: elementID, Followers: true}
	if a.MemberID != "" {
		n.Members = []string{a.MemberID}
	}
	_, err := notify.EmitPayload(ctx, tx, n, struct {
		Event       string `json:"event"`
		AmountCents int64  `json:"amount_cents"`
	}{notify.BudgetLostEvent, cents})
	return err
}

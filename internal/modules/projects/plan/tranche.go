package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
)

// Budget a tranche, a mano.
//
// Di partenza il budget approvato di un progetto è tutto disponibile dall'attivazione: chi coordina lo divide in
// quote tra le parti. Con la scelta dell'organizzazione «budget a tranche» (project_settings.budget_tranches,
// spenta di partenza; il modello «Dal demand al progetto» la accende) chi governa il budget sblocca gli importi
// quando lo decide, senza legame con le fasi:
//   - il budget disponibile del progetto è la somma delle tranche sbloccate, mai oltre il budget approvato;
//   - le quote delle parti stanno dentro il disponibile: una quota che porta il totale oltre lo sbloccato è
//     rifiutata. Le quote assegnate prima restano come sono: il controllo vale su ciò che si alza;
//   - sblocca chi governa il budget (finance.CanGovern: chi gestisce budget e plafond, e chi amministra).
// Una tranche non si modifica né si toglie: resta scritto chi l'ha sbloccata, quando e perché.

// Codici degli errori delle tranche.
const (
	CodePartOverUnlocked    = "validation.projects.part_over_unlocked"
	CodeTrancheAmount       = "validation.projects.tranche_amount"
	CodeTrancheNote         = "validation.projects.tranche_note"
	CodeTrancheOff          = "validation.projects.tranche_off"
	CodeTrancheNoBudget     = "validation.projects.tranche_no_budget"
	CodeTrancheOverApproved = "validation.projects.tranche_over_approved"
	CodeTrancheClosed       = "validation.projects.tranche_closed"
	CodeTrancheCalendar     = "validation.projects.tranche_calendar"
)

// UnlockedOfProject: la somma delle tranche sbloccate del progetto, mai oltre il budget approvato. on = la scelta
// è accesa; con la scelta spenta, o senza un budget approvato, non c'è niente di sbloccato da contare.
func UnlockedOfProject(ctx context.Context, tx pgx.Tx, projectID string, approved *int64) (on bool, unlocked int64, err error) {
	if on, _, err = core.TrancheSetting(ctx, tx); err != nil || !on || approved == nil {
		return on, 0, err
	}
	rows, err := suppliersql.New(tx).Unlocked(ctx, []string{projectID})
	if err != nil {
		return on, 0, err
	}
	for _, r := range rows {
		unlocked += r.AmountCents
	}
	return on, min(unlocked, *approved), nil
}

// UnlockedForEach è lo sbloccato da mostrare accanto al budget approvato di ogni progetto: mancano i progetti senza
// budget approvato e, con la scelta spenta, tutti.
func UnlockedForEach(ctx context.Context, tx pgx.Tx, approved map[string]*int64) (map[string]*int64, error) {
	out := map[string]*int64{}
	var ids []string
	for id, cents := range approved {
		if cents != nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	if on, _, err := core.TrancheSetting(ctx, tx); err != nil || !on {
		return out, err
	}
	rows, err := suppliersql.New(tx).Unlocked(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = new(int64)
	}
	for _, r := range rows {
		*out[r.ProjectID] = min(r.AmountCents, *approved[r.ProjectID])
	}
	return out, nil
}

// checkPartInUnlocked rifiuta la quota che porta il totale delle parti oltre il budget sbloccato. others è la somma
// delle quote delle altre parti. Abbassare una quota (o lasciarla com'è) passa sempre: ciò che era assegnato prima
// che la scelta fosse accesa non si tocca.
func checkPartInUnlocked(ctx context.Context, tx pgx.Tx, projectID, wpID string, approved *int64, others, quota int64) error {
	on, unlocked, err := UnlockedOfProject(ctx, tx, projectID, approved)
	if err != nil || !on || approved == nil || others+quota <= unlocked {
		return err
	}
	current, err := suppliersql.New(tx).CurrentBudget(ctx, wpID)
	if err != nil {
		return err
	}
	if current != nil && quota <= *current {
		return nil
	}
	// Le chiavi dei parametri di traduzione dipendono dal messaggio del catalogo.
	m := finance.MoneyText
	return engine.InvalidParams(CodePartOverUnlocked, "budget_cents", map[string]any{
		"total": m(others + quota), "unlocked": m(unlocked), "approved": m(*approved), "room": m(max(unlocked-others, 0))},
		"con questa quota le parti arrivano a %s, ma del budget approvato (%s) sono sbloccati %s: questa parte può avere al massimo %s. Per andare oltre chiedi a chi governa il budget di sbloccare un'altra tranche",
		m(others+quota), m(*approved), m(unlocked), m(max(unlocked-others, 0)))
}

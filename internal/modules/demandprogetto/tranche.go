package demandprogetto

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects"
)

// settingTranche è la chiave, nell'anteprima del modello, della scelta «budget a tranche».
const settingTranche = "budget_a_tranche"

// applyTranches accende la scelta «budget a tranche» (projects/tranche.go: il budget approvato di un progetto lo
// sblocca a mano, un importo alla volta, chi governa il budget) se l'organizzazione non l'ha mai impostata: chi
// l'ha spenta dopo non se la ritrova accesa riapplicando il modello.
func applyTranches(ctx context.Context, tx pgx.Tx, adminMemberID, lang string, res *Result) error {
	isNew, err := projects.EnsureTranches(ctx, tx, adminMemberID)
	if err != nil {
		return err
	}
	res.add("setting", settingTranche, pick(lang, "Il budget dei progetti si sblocca a tranche", "Project budgets are released in tranches"), isNew)
	return nil
}

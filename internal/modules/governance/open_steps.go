package governance

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/governance/internal/govsql"
)

// Passo d'approvazione aperto di un punto all'ordine del giorno.
//
// Un punto senza un passo attivo dell'organo si decide in seduta, ma la decisione resta agli atti:
// non sposta la richiesta. Il segretario lo deve sapere prima del clic, con chi deve decidere
// davvero perché la richiesta avanzi: il passo aperto (la fase per cui si chiede l'approvazione) e
// i suoi approvatori (persone, gruppi o altri organi).

// OpenApproval è l'approvazione in corso sulla richiesta, con chi la decide ora.
type OpenApproval struct {
	Stage     string   `json:"stage"`
	Approvers []string `json:"approvers"`
}

// fillOpenApprovals completa i punti senza un passo attivo dell'organo e ancora da decidere.
func fillOpenApprovals(ctx context.Context, tx pgx.Tx, m *Meeting) error {
	var ids []string
	for _, it := range m.Items {
		if !it.StepActive {
			ids = append(ids, it.ElementID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := govsql.New(tx).OpenApprovers(ctx, ids)
	if err != nil {
		return err
	}
	open := map[string]*OpenApproval{}
	for _, r := range rows {
		o := open[r.ElementID]
		if o == nil {
			o = &OpenApproval{Stage: r.Stage, Approvers: []string{}}
			open[r.ElementID] = o
		}
		// Una richiesta sola per elemento: la prima aperta (le altre aspettano quella).
		if o.Stage == r.Stage && r.Approver != "" && !slices.Contains(o.Approvers, r.Approver) {
			o.Approvers = append(o.Approvers, r.Approver)
		}
	}
	for i := range m.Items {
		if !m.Items[i].StepActive {
			m.Items[i].OpenApproval = open[m.Items[i].ElementID]
		}
	}
	return nil
}

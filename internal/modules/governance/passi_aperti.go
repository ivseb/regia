package governance

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Passo d'approvazione aperto di un punto all'ordine del giorno (verifica per compiti, ondata 2).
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
	rows, err := tx.Query(ctx, `select rq.element_id::text, rq.stage, coalesce(mb.display_name, g.name, b.name, '')
		from approval_requests rq
		join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id and st.decision = 'pending'
		join approval_step_assignees a on a.tenant_id = st.tenant_id and a.step_id = st.id
		left join members mb on mb.tenant_id = a.tenant_id and mb.id = a.member_id
		left join groups g on g.tenant_id = a.tenant_id and g.id = a.group_id
		left join governance_bodies b on b.tenant_id = a.tenant_id and b.id = a.body_id
		where rq.status = 'pending' and rq.element_id = any($1::uuid[])
		order by rq.element_id, rq.requested_at, st.ordinal, 3`, ids)
	if err != nil {
		return err
	}
	open := map[string]*OpenApproval{}
	var el, stage, who string
	if _, err := pgx.ForEachRow(rows, []any{&el, &stage, &who}, func() error {
		o := open[el]
		if o == nil {
			o = &OpenApproval{Stage: stage, Approvers: []string{}}
			open[el] = o
		}
		// Una richiesta sola per elemento: la prima aperta (le altre aspettano quella).
		if o.Stage == stage && who != "" && !slices.Contains(o.Approvers, who) {
			o.Approvers = append(o.Approvers, who)
		}
		return nil
	}); err != nil {
		return err
	}
	for i := range m.Items {
		if !m.Items[i].StepActive {
			m.Items[i].OpenApproval = open[m.Items[i].ElementID]
		}
	}
	return nil
}

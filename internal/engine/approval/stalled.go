package approval

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/modules"
)

// Approvazioni ferme: l'elenco per chi amministra.
//
// Chi amministra un iter (CanAdministerIn: tenant.admin, il permesso d'area, i responsabili dell'iter)
// può riassegnare un passo o sollecitare, e l'amministratore può decidere d'ufficio; ma il suo «Da
// fare» mostra solo i passi assegnati a lui, quindi una richiesta ferma la scopriva per caso. Qui
// trova tutte le richieste aperte degli iter che amministra, con da quanto aspettano, chi deve
// decidere adesso e perché sono ferme:
//
//   - nobody: nessuno può decidere il passo attivo. Chi lo decideva non è più attivo (è uscito, è
//     sospeso, l'accesso è scaduto), il ruolo non ha nessuno, oppure l'unica persona è chi ha chiesto
//     l'approvazione (separazione dei passi). Senza un intervento resta ferma per sempre.
//   - overdue: la scadenza dell'iter è passata.
//   - waiting: aspetta una decisione, nei tempi.
//
// Le azioni restano sulla scheda dell'elemento (riassegna, sollecita, decidi d'ufficio).

const (
	// StuckNobody: la richiesta non ha nessuno che possa decidere (persona sospesa o assente, ruolo vuoto, unico candidato chi l'ha chiesta); resta ferma finché non interviene chi amministra.
	StuckNobody = "nobody"
	// StuckOverdue: la scadenza dell'iter è passata.
	StuckOverdue = "overdue"
	// StuckWaiting: aspetta una decisione e i tempi sono rispettati.
	StuckWaiting = "waiting"
)

// OpenItem è una richiesta di approvazione aperta, vista da chi la amministra.
type OpenItem struct {
	RequestID   string     `json:"request_id"`
	ElementID   string     `json:"element_id"`
	ElementKey  string     `json:"element_key"`
	Title       string     `json:"title"`
	Stage       string     `json:"stage"`
	Subject     string     `json:"subject"`
	AmountCents *int64     `json:"amount_cents"`
	RequestedAt time.Time  `json:"requested_at"`
	RequestedBy *string    `json:"requested_by"`
	DueAt       *time.Time `json:"due_at"`
	RemindedAt  *time.Time `json:"reminded_at"`
	// Waiting: chi decide il passo attivo, come lo si legge sulla scheda.
	Waiting string `json:"waiting"`
	// Deciders: quante persone attive possono decidere adesso (sostituti in servizio compresi).
	Deciders int    `json:"deciders"`
	Why      string `json:"why"`
	// Una settimana di timesheet non ha un elemento: la apre il timesheet della persona.
	TimesheetMember *string `json:"timesheet_member"`
	TimesheetWeek   *string `json:"timesheet_week"`
}

// inner riscrive una query scritta per il passo $1 perché valga per il passo act della query esterna.
func inner(sql string) string { return strings.ReplaceAll(sql, "$1", "act.id") }

// Open elenca le richieste aperte degli iter che l'attore amministra: prima quelle che nessuno può
// decidere, poi le scadute, poi le altre dalla più vecchia. Chi non amministra nessun iter riceve un
// elenco vuoto.
func (s *Service) Open(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]OpenItem, error) {
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	off, err := modules.Off(ctx, tx)
	if err != nil {
		return nil, err
	}
	// SQL testuale: la query incolla i frammenti condivisi approverLabelSQL e candidatesSQL, riscrivendo il
	// parametro del passo (inner), e sqlc non compone frammenti a runtime.
	rows, err := tx.Query(ctx, `
		select q.id::text, coalesce(e.id::text, ''), coalesce(e.ref, ''), coalesce(e.title, tm.display_name, q.title), q.stage, q.subject,
		       q.amount_cents, q.requested_at, rb.display_name, q.due_at, q.reminded_at,
		       coalesce(w.waiting, ''), coalesce(w.deciders, 0),
		       q.timesheet_member_id::text, to_char(q.timesheet_week, 'YYYY-MM-DD'),
		       coalesce(q.policy_id::text, ''), coalesce(p.stage, ''), coalesce(et.key, '')
		from approval_requests q
		left join approval_policies p on p.tenant_id = q.tenant_id and p.id = q.policy_id
		left join elements e on e.tenant_id = q.tenant_id and e.id = q.element_id and e.deleted_at is null
		left join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
		left join members tm on tm.tenant_id = q.tenant_id and tm.id = q.timesheet_member_id
		left join members rb on rb.tenant_id = q.tenant_id and rb.id = q.requested_by
		left join lateral (
			select string_agg(lbl.label, ' · ' order by act.id) as waiting, sum(dc.n)::int as deciders
			from approval_steps act
			left join lateral (`+inner(approverLabelSQL)+`) lbl(label) on true
			left join lateral (
				select count(*) as n from members mm
				where mm.tenant_id = act.tenant_id and mm.status = 'active' and (mm.access_until is null or mm.access_until > now())
				  and (mm.id is distinct from q.requested_by or (select count(*) from members where status = 'active') <= 1)
				  and (mm.id in (`+inner(candidatesSQL)+`)
				    or mm.id in (select d.to_member_id from delegations d
				      where d.scope in ('approvals', 'all') and now() between d.valid_from and d.valid_to
				        and d.from_member_id in (`+inner(candidatesSQL)+`)))
			) dc on true
			where act.tenant_id = q.tenant_id and act.request_id = q.id and act.decision = 'pending'
			  and act.ordinal = (select min(o.ordinal) from approval_steps o where o.request_id = q.id and o.decision = 'pending')
		) w on true
		where q.status = 'pending'
		  and ((e.id is not null and conf_can_see(e.confidential_root_id, $1::uuid)) or q.element_id is null)
		order by q.requested_at
		limit 1000`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OpenItem{}
	now := time.Now()
	for rows.Next() {
		var it OpenItem
		var policyID, policyStage, typeKey string
		if err := rows.Scan(&it.RequestID, &it.ElementID, &it.ElementKey, &it.Title, &it.Stage, &it.Subject, &it.AmountCents, &it.RequestedAt,
			&it.RequestedBy, &it.DueAt, &it.RemindedAt, &it.Waiting, &it.Deciders, &it.TimesheetMember, &it.TimesheetWeek,
			&policyID, &policyStage, &typeKey); err != nil {
			return nil, err
		}
		// A timesheet spento la settimana non si apre: aspetta che si riaccenda.
		if it.TimesheetMember != nil && off[modules.Timesheet] {
			continue
		}
		if !CanAdministerIn(scope, actor, policyID, policyStage, it.Subject, typeKey) {
			continue
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := withoutOpeners(ctx, tx, out); err != nil {
		return nil, err
	}
	for i := range out {
		switch it := &out[i]; {
		case it.Deciders == 0:
			it.Why = StuckNobody
		case it.DueAt != nil && it.DueAt.Before(now):
			it.Why = StuckOverdue
		default:
			it.Why = StuckWaiting
		}
	}
	return urgentFirst(out), nil
}

// urgentFirst porta avanti le richieste che nessuno può decidere, poi le scadute, senza perdere l'ordine per data.
func urgentFirst(out []OpenItem) []OpenItem {
	rank := map[string]int{StuckNobody: 0, StuckOverdue: 1, StuckWaiting: 2}
	sorted := make([]OpenItem, 0, len(out))
	for r := 0; r <= 2; r++ {
		for _, it := range out {
			if rank[it.Why] == r {
				sorted = append(sorted, it)
			}
		}
	}
	return sorted
}

package approval

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// «In attesa di altri»: le firme e le approvazioni che ho chiesto io e che
// aspettano qualcuno. Prima chi mandava un documento in revisione non aveva un posto dove vedere cosa
// stava aspettando, da quando e da chi; il sollecito stava solo sui cancelli di fase.

// WaitingItem è una richiesta di approvazione aperta che l'attore ha chiesto.
type WaitingItem struct {
	RequestID  string     `json:"request_id"`
	ElementID  string     `json:"element_id"`
	ElementKey string     `json:"element_key"`
	Title      string     `json:"title"`
	Stage      string     `json:"stage"`
	Subject    string     `json:"subject"`
	Since      time.Time  `json:"since"`
	DueAt      *time.Time `json:"due_at"`
	Overdue    bool       `json:"overdue"`
	RemindedAt *time.Time `json:"reminded_at"`
	// Who: i nomi di chi deve decidere adesso (persone, gruppi, organi).
	Who []string `json:"who"`
	// OnMe: tra chi deve decidere adesso c'è l'attore stesso (anche per un gruppo, un organo con voto o una
	// delega) e può decidere. Una richiesta che aspetta me non è «in attesa di altri»; ma chi l'ha
	// chiesta di solito non la decide, e allora resta qui: altrimenti non si leggerebbe da nessuna parte.
	OnMe bool `json:"on_me"`
}

// WaitingOn elenca le richieste di approvazione aperte chieste dall'attore (con un elemento, o un trasferimento tra
// due aree: allora senza chiave), dalla più vecchia. Chi le ha chieste può sempre sollecitarle (mayRemind).
func (s *Service) WaitingOn(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]WaitingItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select q.id::text, coalesce(e.id::text, ''), coalesce(e.ref, ''), coalesce(e.title, q.title), q.stage, q.subject, q.requested_at, q.due_at, q.reminded_at
		from approval_requests q
		left join elements e on e.tenant_id = q.tenant_id and e.id = q.element_id and e.deleted_at is null
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		where q.status = 'pending' and q.requested_by = $1 and (e.id is not null or (q.element_id is null and q.title <> ''))
		order by q.requested_at limit 100`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (WaitingItem, error) {
		var w WaitingItem
		err := r.Scan(&w.RequestID, &w.ElementID, &w.ElementKey, &w.Title, &w.Stage, &w.Subject, &w.Since, &w.DueAt, &w.RemindedAt)
		w.Overdue = w.DueAt != nil && w.DueAt.Before(time.Now())
		return w, err
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		members, groups, bodies, err := activeAssignees(ctx, tx, out[i].RequestID)
		if err != nil {
			return nil, err
		}
		if out[i].Who, err = deciderNames(ctx, tx, members, groups, bodies); err != nil {
			return nil, err
		}
		if out[i].OnMe, err = actorAmong(ctx, tx, actor.MemberID, members, groups, bodies); err != nil {
			return nil, err
		}
		if out[i].OnMe && !AdminDecides(actor) {
			if out[i].OnMe, err = aloneInOrg(ctx, tx); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// aloneInOrg: nell'organizzazione c'è una sola persona attiva, e la separazione dei passi non si applica (excludedWhy).
func aloneInOrg(ctx context.Context, tx pgx.Tx) (bool, error) {
	var alone bool
	err := tx.QueryRow(ctx, `select count(*) <= 1 from members where status = 'active'`).Scan(&alone)
	return alone, err
}

// actorAmong dice se la persona è tra chi deve decidere: per nome, per un suo gruppo o per un organo in cui vota.
func actorAmong(ctx context.Context, tx pgx.Tx, memberID string, members, groups, bodies []string) (bool, error) {
	for _, m := range members {
		if m == memberID {
			return true, nil
		}
	}
	var ok bool
	err := tx.QueryRow(ctx, `select
		exists (select 1 from member_groups($1::uuid) g where g::text = any($2::text[]))
		or exists (select 1 from governance_body_members bm where bm.voting and bm.member_id = $1::uuid and bm.body_id::text = any($3::text[]))
		or exists (select 1 from governance_body_groups bg where bg.voting and bg.group_id in (select member_groups($1::uuid)) and bg.body_id::text = any($3::text[]))`,
		memberID, groups, bodies).Scan(&ok)
	return ok, err
}

// deciderNames dà i nomi leggibili di persone, gruppi e organi (le persone prima, in ordine alfabetico).
func deciderNames(ctx context.Context, tx pgx.Tx, members, groups, bodies []string) ([]string, error) {
	rows, err := tx.Query(ctx, `select n from (
			select display_name n, 0 k from members where id::text = any($1)
			union all select name, 1 from groups where id::text = any($2)
			union all select name, 2 from governance_bodies where id::text = any($3)
		) x order by k, n`, members, groups, bodies)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if names == nil {
		names = []string{}
	}
	return names, err
}

// mayRemindAsProjectManager: per un documento controllato (soggetto kb_document) può sollecitare anche chi
// è project manager o PMO di un elemento che il documento documenta (di solito il progetto del piano
// documentale): è lui che aspetta i documenti, anche se non li ha mandati lui in revisione.
func mayRemindAsProjectManager(ctx context.Context, tx pgx.Tx, memberID, elementID string) (bool, error) {
	if memberID == "" || elementID == "" {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (
		select 1 from relations r
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'documents'
		join role_assignments sh on sh.tenant_id = r.tenant_id and sh.element_id = r.target_id
			and assignment_active(sh.valid_from, sh.expires_at)
		join roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id and ro.key in ('project_manager', 'pmo')
		where r.source_id = $1
		  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, $2))`, elementID, memberID).Scan(&ok)
	return ok, err
}

// Powers dice se l'attore può sollecitare e ritirare la richiesta (per chi non legge l'elemento, come
// l'autore di un documento dal portale: la richiesta è sua).
func (s *Service) Powers(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (remind, withdraw bool, err error) {
	w, err := loadWithdraw(ctx, tx, requestID, false)
	if err != nil {
		return false, false, err
	}
	if remind, err = s.mayRemind(ctx, tx, actor, w); err != nil {
		return false, false, err
	}
	withdraw, err = mayWithdraw(ctx, tx, actor, w)
	return remind, withdraw, err
}

// fillWho dà un nome ai passi in attesa che non lo hanno ancora: un passo non ancora attivo non ha gli
// assegnatari calcolati, e la scheda diceva solo «Approvatore del documento». Si legge chi ha oggi il ruolo
// sulla richiesta, come fa la riassegnazione (approverLabelSQL). Una persona o un organo restano com'erano.
func (s *Service) fillWho(ctx context.Context, tx pgx.Tx, reqs []RequestView) error {
	for i := range reqs {
		if reqs[i].Status != "pending" {
			continue
		}
		for j := range reqs[i].Steps {
			st := &reqs[i].Steps[j]
			if st.Decision != "pending" || strings.Contains(st.Approver, " · ") {
				continue
			}
			var label string
			if err := tx.QueryRow(ctx, approverLabelSQL, st.ID).Scan(&label); err != nil {
				return err
			}
			if strings.Contains(label, " · ") {
				st.Approver = label
			}
		}
	}
	return nil
}

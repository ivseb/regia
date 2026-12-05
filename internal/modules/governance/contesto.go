package governance

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Contesto di un punto all'ordine del giorno per chi decide (verifica Voltaria, F40/F38/F50, F24):
//
//   - le decisioni già prese nei passi precedenti della stessa approvazione, con chi, esito e nota;
//   - per un'approvazione di budget, il totale del budget in decisione e quanto resta nell'area da cui attinge;
//   - gli avvisi di conflitto d'interesse: un membro del comitato è sponsor, richiedente o project manager
//     dell'elemento in decisione. Non blocca nulla: avvisa e chiede conferma a chi registra la decisione.

// PriorDecision è la decisione già presa su un passo precedente della stessa richiesta.
type PriorDecision struct {
	Stage      string     `json:"stage"`
	Approver   string     `json:"approver"` // chi era chiamato a decidere (persona, organo o ruolo)
	DecidedBy  *string    `json:"decided_by"`
	Outcome    string     `json:"outcome"`
	Note       *string    `json:"note"`
	Conditions *string    `json:"conditions"`
	DecidedAt  *time.Time `json:"decided_at"`
}

// ItemBudget è il budget portato in decisione e l'area da cui attinge.
type ItemBudget struct {
	Kind         string `json:"kind"` // requested | revised | forecast
	Version      int    `json:"version"`
	FiscalYear   string `json:"fiscal_year"`
	TotalCents   int64  `json:"total_cents"`
	HasNode      bool   `json:"has_node"`      // il budget attinge da un'area
	Known        bool   `json:"numbers_known"` // e chi guarda ne vede i numeri (altrimenti restano nascosti)
	Area         string `json:"area,omitempty"`
	AllocCents   int64  `json:"allocated_cents"`
	AvailCents   int64  `json:"available_cents"`
	OthersCents  int64  `json:"others_cents"`
	PendingCents int64  `json:"pending_cents"`
	// StepID: il passo ancora da decidere (per indicare in seduta un importo approvato più basso).
	StepID string `json:"step_id,omitempty"`
}

// BudgetReader legge il budget di una richiesta di approvazione (lo implementa l'API con le funzioni di sola
// lettura della finanza: così il pacchetto non dipende dalla finanza). Senza lettore o senza budget: nil.
type BudgetReader interface {
	ForApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) (*ItemBudget, error)
}

// SetBudgets collega il lettore dei budget.
func (s *Service) SetBudgets(r BudgetReader) { s.budgets = r }

// Conflict: un membro del comitato ha un ruolo sull'elemento in decisione.
type Conflict struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
	Role     string `json:"role"` // sponsor | requester | project_manager
	RoleName string `json:"role_name"`
	IsChair  bool   `json:"is_chair"`
}

var conflictRoles = []string{"sponsor", "requester", "project_manager"}

func (s *Service) fillContext(ctx context.Context, tx pgx.Tx, m *Meeting) error {
	if len(m.Items) == 0 {
		return nil
	}
	ids := make([]string, len(m.Items))
	for i, it := range m.Items {
		ids[i] = it.ElementID
		m.Items[i].PriorDecisions = []PriorDecision{}
		m.Items[i].Conflicts = []Conflict{}
	}
	// La richiesta di riferimento di ogni punto: per un punto già deciso quella del suo passo, altrimenti la prima aperta.
	reqOf := map[string]string{}
	subject := map[string]string{}
	rows, err := tx.Query(ctx, `select rq.element_id::text, rq.id::text, rq.subject from approval_requests rq
		where rq.status = 'pending' and rq.element_id = any($1::uuid[]) order by rq.requested_at desc`, ids)
	if err != nil {
		return err
	}
	var el, rid, sub string
	if _, err := pgx.ForEachRow(rows, []any{&el, &rid, &sub}, func() error {
		reqOf[el], subject[el] = rid, sub // l'ultima assegnata è la più vecchia: la prima aperta
		return nil
	}); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `select i.element_id::text, rq.id::text, rq.subject from meeting_items i
		join approval_steps st on st.tenant_id = i.tenant_id and st.id = i.step_id
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		where i.meeting_id = $1`, m.ID)
	if err != nil {
		return err
	}
	if _, err := pgx.ForEachRow(rows, []any{&el, &rid, &sub}, func() error {
		reqOf[el], subject[el] = rid, sub
		return nil
	}); err != nil {
		return err
	}
	reqs := make([]string, 0, len(reqOf))
	for _, r := range reqOf {
		reqs = append(reqs, r)
	}
	prior := map[string][]PriorDecision{}
	if len(reqs) > 0 {
		rows, err = tx.Query(ctx, `select st.request_id::text, rq.stage,
			       coalesce(am.display_name, ab.name, sr.name, st.approver_role_key, ''), db.display_name, st.decision, st.comment, st.conditions, st.decided_at
			from approval_steps st
			join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
			left join members am on am.tenant_id = st.tenant_id and am.id = st.approver_member_id
			left join governance_bodies ab on ab.tenant_id = st.tenant_id and ab.id = st.approver_body_id
			left join stakeholder_roles sr on sr.tenant_id = st.tenant_id and sr.key = st.approver_role_key
			left join members db on db.tenant_id = st.tenant_id and db.id = st.decided_by
			where st.request_id = any($1::uuid[]) and st.decision in ('approved', 'approved_with_conditions', 'rejected', 'deferred')
			  and st.meeting_id is distinct from $2::uuid
			order by st.decided_at, st.ordinal`, reqs, m.ID)
		if err != nil {
			return err
		}
		var reqID string
		for rows.Next() {
			var d PriorDecision
			if err := rows.Scan(&reqID, &d.Stage, &d.Approver, &d.DecidedBy, &d.Outcome, &d.Note, &d.Conditions, &d.DecidedAt); err != nil {
				return err
			}
			prior[reqID] = append(prior[reqID], d)
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for i := range m.Items {
		it := &m.Items[i]
		rid := reqOf[it.ElementID]
		if rid == "" {
			continue
		}
		if p := prior[rid]; p != nil {
			it.PriorDecisions = p
		}
		if subject[it.ElementID] == "budget" && s.budgets != nil {
			b, err := s.budgets.ForApproval(ctx, tx, m.actor, rid)
			if err != nil && !errors.Is(err, engine.ErrNotFound) && !errors.Is(err, engine.ErrForbidden) {
				return err
			}
			if b != nil {
				if err := tx.QueryRow(ctx, `select coalesce((select st.id::text from approval_steps st
					where st.request_id = $1 and st.decision = 'pending' order by st.ordinal limit 1), '')`, rid).Scan(&b.StepID); err != nil {
					return err
				}
				it.Budget = b
				total := b.TotalCents
				it.AmountCents = &total // l'importo in decisione è il budget, non la stima della richiesta
			}
		}
	}
	return s.fillConflicts(ctx, tx, m, ids)
}

// fillConflicts cerca tra i membri del comitato (presidente e segretario compresi) chi è sponsor, richiedente o
// project manager di ciascun punto.
func (s *Service) fillConflicts(ctx context.Context, tx pgx.Tx, m *Meeting, ids []string) error {
	members := []string{}
	for _, a := range m.Attendance {
		members = append(members, a.MemberID)
	}
	for _, p := range []*string{m.ChairID, m.SecretaryID} {
		if p != nil && !slices.Contains(members, *p) {
			members = append(members, *p)
		}
	}
	if len(members) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `select sh.element_id::text, sh.member_id::text, mb.display_name, r.key, r.name
		from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = any($3::text[])
		join members mb on mb.tenant_id = sh.tenant_id and mb.id = sh.member_id
		where sh.element_id = any($1::uuid[]) and sh.member_id = any($2::uuid[])
		order by mb.display_name, r.key`, ids, members, conflictRoles)
	if err != nil {
		return err
	}
	found := map[string][]Conflict{}
	var el string
	var c Conflict
	if _, err := pgx.ForEachRow(rows, []any{&el, &c.MemberID, &c.Name, &c.Role, &c.RoleName}, func() error {
		c.IsChair = m.ChairID != nil && *m.ChairID == c.MemberID
		found[el] = append(found[el], c)
		return nil
	}); err != nil {
		return err
	}
	for i := range m.Items {
		if f := found[m.Items[i].ElementID]; f != nil {
			m.Items[i].Conflicts = f
		}
	}
	return nil
}

// conflictLine è la riga del verbale: «Mario Rossi è sponsor di questa richiesta».
func conflictLine(cs []Conflict) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = c.Name + " è " + strings.ToLower(c.RoleName) + " di questa richiesta"
	}
	return strings.Join(parts, "; ")
}

// conflictsOf: gli avvisi del punto, per l'audit della decisione.
func conflictsOf(m *Meeting, elementID string) []string {
	out := []string{}
	for _, it := range m.Items {
		if it.ElementID == elementID {
			for _, c := range it.Conflicts {
				out = append(out, c.Name+": "+c.Role)
			}
		}
	}
	return out
}

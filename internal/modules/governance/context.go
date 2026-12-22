package governance

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance/internal/govsql"
)

// Contesto di un punto all'ordine del giorno per chi decide:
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
	reqOf, subject, err := s.requestsOf(ctx, tx, m.ID, ids)
	if err != nil {
		return err
	}
	prior, err := priorDecisionsOf(ctx, tx, m.ID, reqOf)
	if err != nil {
		return err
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
				if b.StepID, err = govsql.New(tx).PendingStepOf(ctx, rid); err != nil {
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

// requestsOf trova la richiesta di riferimento di ogni punto (per un punto già deciso quella del suo passo,
// altrimenti la prima aperta) e il suo oggetto.
func (s *Service) requestsOf(ctx context.Context, tx pgx.Tx, meetingID string, ids []string) (reqOf, subject map[string]string, err error) {
	q := govsql.New(tx)
	reqOf, subject = map[string]string{}, map[string]string{}
	pending, err := q.PendingRequestsOf(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range pending {
		reqOf[r.ElementID], subject[r.ElementID] = r.RequestID, r.Subject // l'ultima assegnata è la più vecchia: la prima aperta
	}
	decided, err := q.MeetingItemRequests(ctx, meetingID)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range decided {
		reqOf[r.ElementID], subject[r.ElementID] = r.RequestID, r.Subject
	}
	return reqOf, subject, nil
}

// priorDecisionsOf raccoglie, per richiesta, le decisioni già prese nei passi precedenti (fuori da questa seduta).
func priorDecisionsOf(ctx context.Context, tx pgx.Tx, meetingID string, reqOf map[string]string) (map[string][]PriorDecision, error) {
	prior := map[string][]PriorDecision{}
	if len(reqOf) == 0 {
		return prior, nil
	}
	reqs := make([]string, 0, len(reqOf))
	for _, r := range reqOf {
		reqs = append(reqs, r)
	}
	rows, err := govsql.New(tx).PriorDecisions(ctx, govsql.PriorDecisionsParams{RequestIds: reqs, MeetingID: meetingID})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		prior[r.RequestID] = append(prior[r.RequestID], PriorDecision{Stage: r.Stage, Approver: r.Approver, DecidedBy: r.DecidedBy,
			Outcome: r.Decision, Note: r.Comment, Conditions: r.Conditions, DecidedAt: r.DecidedAt})
	}
	return prior, nil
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
	rows, err := govsql.New(tx).ConflictRoles(ctx, govsql.ConflictRolesParams{ElementIds: ids, MemberIds: members, RoleKeys: conflictRoles})
	if err != nil {
		return err
	}
	found := map[string][]Conflict{}
	for _, r := range rows {
		c := Conflict{MemberID: r.MemberID, Name: r.DisplayName, Role: r.Key, RoleName: r.Name,
			IsChair: m.ChairID != nil && *m.ChairID == r.MemberID}
		found[r.ElementID] = append(found[r.ElementID], c)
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

package approval

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Le condizioni di un'approvazione (verifica di usabilità, G12). «Approvata con condizioni» non è più
// solo un testo: ogni condizione è una voce con un responsabile e una scadenza, da segnare come
// soddisfatta. Le voci compaiono tra le approvazioni della richiesta e in «Da fare» di chi le deve
// soddisfare. Il testo resta anche sul passo (approval_steps.conditions), per la storia e il verbale.
//
// Chi decide può indicare le voci una per una (ConditionInput); con il solo testo, ogni riga diventa una
// voce. Il responsabile, se non è indicato, è chi ha chiesto l'approvazione.
//
// Chi può: segnare come soddisfatta (o riaprire) il responsabile; cambiare responsabile e scadenza chi
// ha deciso il passo. Il PMO (portfolio.admin) e l'amministratore possono tutto.

const (
	maxConditions    = 20
	maxConditionText = 1000
)

// ConditionInput è una condizione indicata da chi decide.
type ConditionInput struct {
	Text    string `json:"text"`
	OwnerID string `json:"owner_id"`
	Due     string `json:"due"` // AAAA-MM-GG, facoltativa
}

// Condition è una condizione da mostrare.
type Condition struct {
	ID        string     `json:"id"`
	RequestID string     `json:"request_id"`
	StepID    string     `json:"step_id"`
	Ordinal   int        `json:"ordinal"`
	Text      string     `json:"text"`
	OwnerID   *string    `json:"owner_id"`
	Owner     *string    `json:"owner"`
	Due       *string    `json:"due"`
	Late      bool       `json:"late"`
	Status    string     `json:"status"` // open | met
	MetAt     *time.Time `json:"met_at"`
	MetBy     *string    `json:"met_by"`
	MetNote   *string    `json:"met_note"`
	DecidedBy *string    `json:"decided_by"`
	CanMeet   bool       `json:"can_meet"`
	CanEdit   bool       `json:"can_edit"`

	ownerID, decidedBy string
}

// conditionsFrom: le voci da scrivere, dalle voci indicate o dalle righe del testo.
func conditionsFrom(items []ConditionInput, text string) ([]ConditionInput, error) {
	out := []ConditionInput{}
	if len(items) == 0 {
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-•*·"))
			if line != "" {
				items = append(items, ConditionInput{Text: line})
			}
		}
	}
	for _, c := range items {
		c.Text, c.OwnerID, c.Due = strings.TrimSpace(c.Text), strings.TrimSpace(c.OwnerID), strings.TrimSpace(c.Due)
		if c.Text == "" {
			continue
		}
		if len([]rune(c.Text)) > maxConditionText {
			return nil, engine.TooLong("conditions", maxConditionText, "una condizione è troppo lunga (al massimo %d caratteri)", maxConditionText)
		}
		if c.Due != "" {
			if _, err := time.Parse(time.DateOnly, c.Due); err != nil {
				return nil, engine.DateInvalid("conditions", "la scadenza di una condizione non è una data (AAAA-MM-GG)")
			}
		}
		if c.OwnerID != "" && !engine.IsUUID(c.OwnerID) {
			return nil, engine.NotFound("conditions", "member", "il responsabile di una condizione non c'è")
		}
		out = append(out, c)
	}
	if len(out) > maxConditions {
		return nil, engine.OutOfRange("conditions", 1, maxConditions, "da 1 a %d condizioni", maxConditions)
	}
	return out, nil
}

// conditionsText: le voci come testo, una per riga (per il passo e il verbale).
func conditionsText(items []ConditionInput) string {
	lines := make([]string, 0, len(items))
	for _, c := range items {
		lines = append(lines, c.Text)
	}
	return strings.Join(lines, "\n")
}

// writeConditions scrive le voci del passo deciso; il responsabile predefinito è chi ha chiesto.
func writeConditions(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqID, stepID, requestedBy string, items []ConditionInput) error {
	for i, c := range items {
		owner := c.OwnerID
		if owner == "" {
			owner = requestedBy
		}
		if owner != "" {
			var ok bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from members where id::text = $1 and status = 'active')`, owner).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				if c.OwnerID != "" {
					return engine.NotFound("conditions", "member", "il responsabile di una condizione non c'è o non è attivo")
				}
				owner = ""
			}
		}
		if _, err := tx.Exec(ctx, `insert into approval_conditions (tenant_id, request_id, step_id, ordinal, text, owner_id, due_date, created_by)
			values (app_tenant(), $1, $2, $3, $4, $5, $6::date, $7)`,
			reqID, stepID, i+1, c.Text, sqlval.Nullable(owner), sqlval.Nullable(c.Due), sqlval.Nullable(actor.MemberID)); err != nil {
			return err
		}
	}
	return nil
}

const conditionSelect = `select c.id, c.request_id, c.step_id, c.ordinal, c.text, c.owner_id::text, o.display_name, to_char(c.due_date, 'YYYY-MM-DD'),
	coalesce(c.status = 'open' and c.due_date < current_date, false), c.status, c.met_at, mb.display_name, c.met_note, d.display_name,
	coalesce(c.owner_id::text, ''), coalesce(st.decided_by::text, '')
	from approval_conditions c
	join approval_steps st on st.tenant_id = c.tenant_id and st.id = c.step_id
	left join members o on o.tenant_id = c.tenant_id and o.id = c.owner_id
	left join members mb on mb.tenant_id = c.tenant_id and mb.id = c.met_by
	left join members d on d.tenant_id = c.tenant_id and d.id = st.decided_by`

func scanConditions(rows pgx.Rows, actor engine.Actor) ([]Condition, error) {
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Condition, error) {
		var c Condition
		err := r.Scan(&c.ID, &c.RequestID, &c.StepID, &c.Ordinal, &c.Text, &c.OwnerID, &c.Owner, &c.Due, &c.Late, &c.Status,
			&c.MetAt, &c.MetBy, &c.MetNote, &c.DecidedBy, &c.ownerID, &c.decidedBy)
		c.CanEdit = canEditCondition(actor, c)
		c.CanMeet = c.CanEdit || (c.ownerID != "" && c.ownerID == actor.MemberID)
		return c, err
	})
	if out == nil {
		out = []Condition{}
	}
	return out, err
}

func canEditCondition(actor engine.Actor, c Condition) bool {
	return actor.Has(rbac.PortfolioAdmin) || actor.Has(permTenantAdmin) || (c.decidedBy != "" && c.decidedBy == actor.MemberID)
}

// ConditionsForElement: le condizioni delle approvazioni dell'elemento, in ordine di richiesta.
func (s *Service) ConditionsForElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) ([]Condition, error) {
	if ok, err := s.eng.CanRead(ctx, tx, actor, elementID); err != nil || !ok {
		if err != nil {
			return nil, err
		}
		return nil, engine.ErrNotFound
	}
	rows, err := tx.Query(ctx, conditionSelect+`
		join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.request_id
		where rq.element_id = $1 order by rq.requested_at desc, c.ordinal`, elementID)
	if err != nil {
		return nil, err
	}
	return scanConditions(rows, actor)
}

// condition legge una voce per un'azione, bloccandola, e controlla che chi agisce veda l'elemento.
func (s *Service) condition(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Condition, string, error) {
	if !engine.IsUUID(id) {
		return nil, "", engine.ErrNotFound
	}
	var elementID string
	if err := tx.QueryRow(ctx, `select rq.element_id::text from approval_conditions c
		join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.request_id
		where c.id = $1 for update of c`, id).Scan(&elementID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", engine.ErrNotFound
		}
		return nil, "", err
	}
	if ok, err := s.eng.CanRead(ctx, tx, actor, elementID); err != nil || !ok {
		if err != nil {
			return nil, "", err
		}
		return nil, "", engine.ErrNotFound
	}
	rows, err := tx.Query(ctx, conditionSelect+` where c.id = $1`, id)
	if err != nil {
		return nil, "", err
	}
	list, err := scanConditions(rows, actor)
	if err != nil {
		return nil, "", err
	}
	if len(list) == 0 {
		return nil, "", engine.ErrNotFound
	}
	return &list[0], elementID, nil
}

// ConditionPatch cambia responsabile e scadenza (nil = invariato; "" toglie la scadenza).
type ConditionPatch struct {
	OwnerID *string `json:"owner_id"`
	Due     *string `json:"due"`
}

// UpdateCondition cambia responsabile e scadenza di una voce.
func (s *Service) UpdateCondition(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ConditionPatch) (*Condition, error) {
	c, _, err := s.condition(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if !c.CanEdit {
		return nil, engine.ErrForbidden
	}
	payload := map[string]any{"request_id": c.RequestID}
	if in.OwnerID != nil {
		owner := strings.TrimSpace(*in.OwnerID)
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from members where id::text = $1 and status = 'active')`, owner).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.NotFound("owner_id", "member", "la persona non c'è o non è attiva")
		}
		if _, err := tx.Exec(ctx, `update approval_conditions set owner_id = $2 where id = $1`, id, owner); err != nil {
			return nil, err
		}
		payload["owner_from"], payload["owner_to"] = c.OwnerID, owner
	}
	if in.Due != nil {
		due := strings.TrimSpace(*in.Due)
		if due != "" {
			if _, err := time.Parse(time.DateOnly, due); err != nil {
				return nil, engine.DateInvalid("due", "la scadenza non è una data (AAAA-MM-GG)")
			}
		}
		if _, err := tx.Exec(ctx, `update approval_conditions set due_date = $2::date where id = $1`, id, sqlval.Nullable(due)); err != nil {
			return nil, err
		}
		payload["due_from"], payload["due_to"] = c.Due, due
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "approval.condition.update", EntityType: "approval_condition", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
		return nil, err
	}
	c, _, err = s.condition(ctx, tx, actor, id)
	return c, err
}

// SetConditionMet segna la voce come soddisfatta (met = true, con una nota facoltativa) o la riapre.
func (s *Service) SetConditionMet(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, met bool, note string) (*Condition, error) {
	c, elementID, err := s.condition(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if !c.CanMeet {
		return nil, engine.ErrForbidden
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga")
	}
	action, event := "approval.condition.met", "condition_met"
	if met {
		if c.Status == "met" {
			return c, nil
		}
		_, err = tx.Exec(ctx, `update approval_conditions set status = 'met', met_at = now(), met_by = $2, met_note = $3 where id = $1`,
			id, sqlval.Nullable(actor.MemberID), sqlval.Nullable(note))
	} else {
		if c.Status == "open" {
			return c, nil
		}
		action, event = "approval.condition.reopen", "condition_reopened"
		_, err = tx.Exec(ctx, `update approval_conditions set status = 'open', met_at = null, met_by = null, met_note = null where id = $1`, id)
	}
	if err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", event,
		map[string]any{"request_id": c.RequestID, "condition": c.Text, "note": note}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "approval_condition", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"request_id": c.RequestID, "element_id": elementID, "note": note}}); err != nil {
		return nil, err
	}
	c, _, err = s.condition(ctx, tx, actor, id)
	return c, err
}

// ConditionTodo è una condizione aperta da soddisfare, per «Da fare».
type ConditionTodo struct {
	ID         string  `json:"id"`
	Text       string  `json:"text"`
	Due        *string `json:"due"`
	Late       bool    `json:"late"`
	ElementKey string  `json:"element_key"`
	Title      string  `json:"title"`
	Stage      string  `json:"stage"`
	DecidedBy  *string `json:"decided_by"`
}

// MyConditions: le condizioni aperte di cui l'attore è responsabile, la più urgente prima.
func (s *Service) MyConditions(ctx context.Context, tx pgx.Tx, actor engine.Actor, limit int) ([]ConditionTodo, error) {
	if actor.MemberID == "" {
		return []ConditionTodo{}, nil
	}
	rows, err := tx.Query(ctx, `select c.id, c.text, to_char(c.due_date, 'YYYY-MM-DD'), coalesce(c.due_date < current_date, false),
		e.ref, e.title, rq.stage, d.display_name
		from approval_conditions c
		join approval_requests rq on rq.tenant_id = c.tenant_id and rq.id = c.request_id
		join approval_steps st on st.tenant_id = c.tenant_id and st.id = c.step_id
		join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id and e.deleted_at is null
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join members d on d.tenant_id = st.tenant_id and d.id = st.decided_by
		where c.owner_id = $1 and c.status = 'open'
		order by c.due_date nulls last, c.created_at limit $2`, actor.MemberID, limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ConditionTodo, error) {
		var c ConditionTodo
		err := r.Scan(&c.ID, &c.Text, &c.Due, &c.Late, &c.ElementKey, &c.Title, &c.Stage, &c.DecidedBy)
		return c, err
	})
	if out == nil {
		out = []ConditionTodo{}
	}
	return out, err
}

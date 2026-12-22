package approval

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Le condizioni di un'approvazione. «Approvata con condizioni» non è più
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
	q := policysql.New(tx)
	for i, c := range items {
		owner := c.OwnerID
		if owner == "" {
			owner = requestedBy
		}
		if owner != "" {
			ok, err := q.ActiveMemberExists(ctx, owner)
			if err != nil {
				return err
			}
			if !ok {
				if c.OwnerID != "" {
					return engine.NotFound("conditions", "member", "il responsabile di una condizione non c'è o non è attivo")
				}
				owner = ""
			}
		}
		if err := q.InsertCondition(ctx, policysql.InsertConditionParams{RequestID: reqID, StepID: stepID, Ordinal: int16(i + 1), Text: c.Text,
			OwnerID: sqlval.OptionalString(owner), DueDate: sqlval.OptionalString(c.Due), CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
	}
	return nil
}

// conditionFromRow converte una riga delle query delle condizioni (le due hanno le stesse colonne).
func conditionFromRow(r policysql.ConditionByIDRow, actor engine.Actor) Condition {
	c := Condition{ID: r.ID, RequestID: r.RequestID, StepID: r.StepID, Ordinal: int(r.Ordinal), Text: r.Text, OwnerID: r.OwnerID, Owner: r.Owner,
		Due: r.Due, Late: r.Late, Status: r.Status, MetAt: r.MetAt, MetBy: r.MetBy, MetNote: r.MetNote, DecidedBy: r.DecidedBy,
		ownerID: r.OwnerKey, decidedBy: r.DeciderKey}
	c.CanEdit = canEditCondition(actor, c)
	c.CanMeet = c.CanEdit || (c.ownerID != "" && c.ownerID == actor.MemberID)
	return c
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
	rows, err := policysql.New(tx).ConditionsOfElement(ctx, &elementID)
	if err != nil {
		return nil, err
	}
	out := make([]Condition, 0, len(rows))
	for _, r := range rows {
		out = append(out, conditionFromRow(policysql.ConditionByIDRow(r), actor))
	}
	return out, nil
}

// condition legge una voce per un'azione, bloccandola, e controlla che chi agisce veda l'elemento.
func (s *Service) condition(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Condition, string, error) {
	if !engine.IsUUID(id) {
		return nil, "", engine.ErrNotFound
	}
	q := policysql.New(tx)
	elementID, err := q.ConditionElementForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", engine.ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	if ok, err := s.eng.CanRead(ctx, tx, actor, elementID); err != nil || !ok {
		if err != nil {
			return nil, "", err
		}
		return nil, "", engine.ErrNotFound
	}
	row, err := q.ConditionByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", engine.ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	c := conditionFromRow(row, actor)
	return &c, elementID, nil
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
	// Le chiavi del registro dipendono da cosa cambia (responsabile, scadenza o tutti e due): la mappa resta.
	payload := map[string]any{"request_id": c.RequestID}
	q := policysql.New(tx)
	if in.OwnerID != nil {
		owner := strings.TrimSpace(*in.OwnerID)
		ok, err := q.ActiveMemberExists(ctx, owner)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.NotFound("owner_id", "member", "la persona non c'è o non è attiva")
		}
		if err := q.SetConditionOwner(ctx, policysql.SetConditionOwnerParams{ID: id, OwnerID: &owner}); err != nil {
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
		if err := q.SetConditionDue(ctx, policysql.SetConditionDueParams{ID: id, DueDate: sqlval.OptionalString(due)}); err != nil {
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
	q := policysql.New(tx)
	action, event := "approval.condition.met", "condition_met"
	if met {
		if c.Status == "met" {
			return c, nil
		}
		err = q.MarkConditionMet(ctx, policysql.MarkConditionMetParams{ID: id, MetBy: sqlval.OptionalString(actor.MemberID), Note: sqlval.OptionalString(note)})
	} else {
		if c.Status == "open" {
			return c, nil
		}
		action, event = "approval.condition.reopen", "condition_reopened"
		err = q.ReopenCondition(ctx, id)
	}
	if err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "approval", event,
		conditionActivity{RequestID: c.RequestID, Condition: c.Text, Note: note}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "approval_condition", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		conditionAudit{RequestID: c.RequestID, ElementID: elementID, Note: note}); err != nil {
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
	rows, err := policysql.New(tx).OpenConditionsOf(ctx, policysql.OpenConditionsOfParams{MemberID: actor.MemberID, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]ConditionTodo, 0, len(rows))
	for _, r := range rows {
		out = append(out, ConditionTodo{ID: r.ID, Text: r.Text, Due: r.Due, Late: r.Late, ElementKey: sqlval.Deref(r.ElementKey),
			Title: r.Title, Stage: r.Stage, DecidedBy: r.DecidedBy})
	}
	return out, nil
}

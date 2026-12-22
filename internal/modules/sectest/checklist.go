package sectest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/sectest/internal/sectestsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// ChecklistItem è una voce della lista di controllo della preparazione.
type ChecklistItem struct {
	Ordinal       int     `json:"ordinal"`
	Item          string  `json:"item"`
	ResponsibleID *string `json:"responsible_id"`
	Responsible   *string `json:"responsible"`
	DueOn         *string `json:"due_on"`
	Done          bool    `json:"done"`
	DoneBy        *string `json:"done_by"`
	DoneAt        *string `json:"done_at"`
	Note          string  `json:"note"`
	Late          bool    `json:"late"`
}

// settings legge le impostazioni del modulo (valori predefiniti se mancano).
func (s *Service) settings(ctx context.Context, tx pgx.Tx) (tpl map[string][]string, dueDays, noticeDays int, err error) {
	row, err := sectestsql.New(tx).Settings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string][]string{}, 5, 30, nil
	}
	if err != nil {
		return nil, 0, 0, err
	}
	tpl = map[string][]string{}
	if err := json.Unmarshal(row.ChecklistTemplate, &tpl); err != nil {
		return nil, 0, 0, err
	}
	return tpl, int(row.DueDaysBefore), int(row.NoticeDays), nil
}

// buildChecklist crea le voci dall'elenco di partenza del tipo, una volta sola (all'ingresso in «In preparazione»).
func (s *Service) buildChecklist(ctx context.Context, tx pgx.Tx, testID string) error {
	q := sectestsql.New(tx)
	has, err := q.ChecklistExists(ctx, testID)
	if err != nil || has {
		return err
	}
	test, err := q.TestKindAndWindow(ctx, testID)
	if err != nil {
		return err
	}
	kind, from := test.Kind, test.WindowFrom
	tpl, dueDays, _, err := s.settings(ctx, tx)
	if err != nil {
		return err
	}
	items, ok := tpl[kind]
	if !ok {
		lang, err := i18n.TenantLang(ctx, tx)
		if err != nil {
			return err
		}
		for _, it := range defaultChecklist[kind] {
			items = append(items, i18n.Name(lang, it))
		}
	}
	var due *time.Time
	if from != nil {
		d := from.AddDate(0, 0, -dueDays)
		due = &d
	}
	// Senza un responsabile la voce resta senza assegnatario: l'errore di lettura non ferma la preparazione.
	owner, _ := q.ChecklistOwner(ctx, sectestsql.ChecklistOwnerParams{TestID: testID, Role: RoleOwner})
	for i, it := range items {
		it = strings.TrimSpace(it)
		if it == "" {
			continue
		}
		if err := q.InsertChecklistItem(ctx, sectestsql.InsertChecklistItemParams{TestID: testID, Ordinal: int32(i + 1), Item: clip.Runes(it, 500),
			ResponsibleID: owner, DueOn: due}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) checklist(ctx context.Context, tx pgx.Tx, testID string) ([]ChecklistItem, error) {
	today := s.today()
	rows, err := sectestsql.New(tx).ChecklistRows(ctx, testID)
	if err != nil {
		return nil, err
	}
	out := make([]ChecklistItem, 0, len(rows))
	for _, r := range rows {
		x := ChecklistItem{Ordinal: int(r.Ordinal), Item: r.Item, ResponsibleID: r.ResponsibleID, Responsible: r.Responsible, Done: r.Done,
			DoneBy: r.DoneBy, Note: r.Note, DueOn: day(r.DueOn)}
		if r.DoneAt != nil {
			d := r.DoneAt.In(rome()).Format(time.DateOnly)
			x.DoneAt = &d
		}
		x.Late = !x.Done && r.DueOn != nil && r.DueOn.Before(today)
		out = append(out, x)
	}
	return out, nil
}

// Checklist elenca le voci del test.
func (s *Service) Checklist(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]ChecklistItem, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.testElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	return s.checklist(ctx, tx, el.ID)
}

// ChecklistInput cambia una voce: done, nota, responsabile (membro; vuoto = nessuno), scadenza (vuota = nessuna), testo.
type ChecklistInput struct {
	Done        *bool   `json:"done"`
	Note        *string `json:"note"`
	Responsible *string `json:"responsible"`
	DueOn       *string `json:"due_on"`
	Item        *string `json:"item"`
}

// AddChecklistItem aggiunge una voce alla fine della lista.
func (s *Service) AddChecklistItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ChecklistInput) ([]ChecklistItem, error) {
	if !canManage(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.testElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if err := s.openForChecklist(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if in.Item == nil || strings.TrimSpace(*in.Item) == "" {
		return nil, engine.Required("item", "scrivi la voce da aggiungere")
	}
	due, err := optDay("due_on", in.DueOn)
	if err != nil {
		return nil, err
	}
	var resp *string
	if in.Responsible != nil && strings.TrimSpace(*in.Responsible) != "" {
		r := strings.TrimSpace(*in.Responsible)
		resp = &r
	}
	if err := sectestsql.New(tx).AppendChecklistItem(ctx, sectestsql.AppendChecklistItemParams{TestID: el.ID,
		Item: clip.Runes(strings.TrimSpace(*in.Item), 500), ResponsibleID: resp, DueOn: due}); err != nil {
		return nil, err
	}
	return s.checklist(ctx, tx, el.ID)
}

func optDay(field string, p *string) (*time.Time, error) {
	if p == nil {
		return nil, nil
	}
	return parseDay(field, *p)
}

func (s *Service) openForChecklist(ctx context.Context, tx pgx.Tx, id string) error {
	stage, err := sectestsql.New(tx).TestStage(ctx, id)
	if err != nil {
		return err
	}
	if stage == StageCancelled {
		return engine.InvalidCode("validation.sectest.locked", "stage", "il test è annullato: riaprilo per modificarlo")
	}
	return nil
}

// checklistOrdinal verifica che il numero della voce, che arriva dalla richiesta, stia nelle colonne intere del database.
func checklistOrdinal(n int) (int32, error) {
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0, fmt.Errorf("numero della voce fuori intervallo: %d", n)
	}
	return int32(n), nil
}

// UpdateChecklistItem spunta o cambia una voce. Chi spunta (o toglie la spunta) è registrato con la data.
func (s *Service) UpdateChecklistItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, ordinal int, in ChecklistInput) ([]ChecklistItem, error) {
	if !canManage(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.testElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if err := s.openForChecklist(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	n, err := checklistOrdinal(ordinal)
	if err != nil {
		return nil, err
	}
	q := sectestsql.New(tx)
	done, err := q.ChecklistItemForUpdate(ctx, sectestsql.ChecklistItemForUpdateParams{TestID: el.ID, Ordinal: n})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("ordinal", "", "voce %d inesistente", ordinal)
	}
	if err != nil {
		return nil, err
	}
	if err := updateChecklistFields(ctx, q, el.ID, n, in); err != nil {
		return nil, err
	}
	if in.Done != nil && *in.Done != done {
		if err := s.toggleChecklistItem(ctx, tx, actor, el.ID, ordinal, n, *in.Done); err != nil {
			return nil, err
		}
	}
	return s.checklist(ctx, tx, el.ID)
}

// updateChecklistFields applica i campi della voce che la richiesta ha indicato, nell'ordine: nota, testo, responsabile, scadenza.
func updateChecklistFields(ctx context.Context, q *sectestsql.Queries, testID string, n int32, in ChecklistInput) error {
	if in.Note != nil {
		note := strings.TrimSpace(*in.Note)
		if len(note) > 2000 {
			return engine.TooLong("note", 2000, "nota troppo lunga")
		}
		if err := q.SetChecklistNote(ctx, sectestsql.SetChecklistNoteParams{TestID: testID, Ordinal: n, Note: note}); err != nil {
			return err
		}
	}
	if in.Item != nil && strings.TrimSpace(*in.Item) != "" {
		if err := q.SetChecklistText(ctx, sectestsql.SetChecklistTextParams{TestID: testID, Ordinal: n, Item: clip.Runes(strings.TrimSpace(*in.Item), 500)}); err != nil {
			return err
		}
	}
	if in.Responsible != nil {
		if err := q.SetChecklistResponsible(ctx, sectestsql.SetChecklistResponsibleParams{TestID: testID, Ordinal: n, ResponsibleID: sqlval.OptionalString(strings.TrimSpace(*in.Responsible))}); err != nil {
			return err
		}
	}
	if in.DueOn != nil {
		d, err := parseDay("due_on", *in.DueOn)
		if err != nil {
			return err
		}
		return q.SetChecklistDue(ctx, sectestsql.SetChecklistDueParams{TestID: testID, Ordinal: n, DueOn: d})
	}
	return nil
}

// checklistAudit è il dato registrato quando una voce cambia stato o viene tolta; «removed» porta il testo della voce tolta.
type checklistAudit struct {
	Ordinal int     `json:"ordinal"`
	Done    *bool   `json:"done,omitempty"`
	Removed *string `json:"removed,omitempty"`
}

// checklistActivity è l'attività mostrata sul test quando una voce cambia stato o viene tolta.
type checklistActivity struct {
	Ordinal int   `json:"ordinal"`
	Done    *bool `json:"done,omitempty"`
	Removed *bool `json:"removed,omitempty"`
}

func (s *Service) toggleChecklistItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, testID string, ordinal int, n int32, done bool) error {
	q := sectestsql.New(tx)
	var err error
	if done {
		err = q.CheckChecklistItem(ctx, sectestsql.CheckChecklistItemParams{TestID: testID, Ordinal: n, MemberID: sqlval.OptionalString(actor.MemberID)})
	} else {
		err = q.UncheckChecklistItem(ctx, sectestsql.UncheckChecklistItemParams{TestID: testID, Ordinal: n})
	}
	if err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, testID, actor.MemberID, "security_test", "checklist", checklistActivity{Ordinal: ordinal, Done: &done}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "sectest.checklist", EntityType: TypeKey, EntityID: testID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, checklistAudit{Ordinal: ordinal, Done: &done})
}

// RemoveChecklistItem toglie una voce dalla lista. Le altre tengono il loro numero:
// un numero tolto non si riusa, così chi ha la lista aperta non spunta per errore un'altra voce.
func (s *Service) RemoveChecklistItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, ordinal int) ([]ChecklistItem, error) {
	if !canManage(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.testElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if err := s.openForChecklist(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	n, err := checklistOrdinal(ordinal)
	if err != nil {
		return nil, err
	}
	item, err := sectestsql.New(tx).RemoveChecklistItem(ctx, sectestsql.RemoveChecklistItemParams{TestID: el.ID, Ordinal: n})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("ordinal", "", "voce %d inesistente", ordinal)
	}
	if err != nil {
		return nil, err
	}
	removed := true
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "security_test", "checklist", checklistActivity{Ordinal: ordinal, Removed: &removed}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "sectest.checklist", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, checklistAudit{Ordinal: ordinal, Removed: &item}); err != nil {
		return nil, err
	}
	return s.checklist(ctx, tx, el.ID)
}

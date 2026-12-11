package sectest

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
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
	var raw []byte
	err = tx.QueryRow(ctx, `select checklist_template, due_days_before, notice_days from sectest_settings`).Scan(&raw, &dueDays, &noticeDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string][]string{}, 5, 30, nil
	}
	if err != nil {
		return nil, 0, 0, err
	}
	tpl = map[string][]string{}
	if err := json.Unmarshal(raw, &tpl); err != nil {
		return nil, 0, 0, err
	}
	return tpl, dueDays, noticeDays, nil
}

// buildChecklist crea le voci dall'elenco di partenza del tipo, una volta sola (all'ingresso in «In preparazione»).
func (s *Service) buildChecklist(ctx context.Context, tx pgx.Tx, testID string) error {
	var has bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from security_test_checklist where test_element_id = $1)`, testID).Scan(&has); err != nil || has {
		return err
	}
	var kind string
	var from *time.Time
	if err := tx.QueryRow(ctx, `select kind, window_from from ext_security_test where element_id = $1`, testID).Scan(&kind, &from); err != nil {
		return err
	}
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
	var owner *string
	_ = tx.QueryRow(ctx, `select sh.member_id::text from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		where sh.element_id = $1 and r.key = $2 and sh.member_id is not null order by sh.member_id limit 1`, testID, RoleOwner).Scan(&owner)
	for i, it := range items {
		it = strings.TrimSpace(it)
		if it == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `insert into security_test_checklist (tenant_id, test_element_id, ordinal, item, responsible_id, due_on)
			values (app_tenant(), $1, $2, $3, $4, $5)`, testID, i+1, clip(it, 500), owner, due); err != nil {
			return err
		}
	}
	return nil
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func (s *Service) checklist(ctx context.Context, tx pgx.Tx, testID string) ([]ChecklistItem, error) {
	today := s.today()
	rows, err := tx.Query(ctx, `select c.ordinal, c.item, c.responsible_id::text, rm.display_name, c.due_on, c.done, dm.display_name, c.done_at, c.note
		from security_test_checklist c
		left join members rm on rm.tenant_id = c.tenant_id and rm.id = c.responsible_id
		left join members dm on dm.tenant_id = c.tenant_id and dm.id = c.done_by
		where c.test_element_id = $1 order by c.ordinal`, testID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ChecklistItem, error) {
		var x ChecklistItem
		var due *time.Time
		var at *time.Time
		if err := r.Scan(&x.Ordinal, &x.Item, &x.ResponsibleID, &x.Responsible, &due, &x.Done, &x.DoneBy, &at, &x.Note); err != nil {
			return x, err
		}
		x.DueOn = day(due)
		if at != nil {
			d := at.In(rome()).Format(time.DateOnly)
			x.DoneAt = &d
		}
		x.Late = !x.Done && due != nil && due.Before(today)
		return x, nil
	})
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
	if _, err := tx.Exec(ctx, `insert into security_test_checklist (tenant_id, test_element_id, ordinal, item, responsible_id, due_on)
		select app_tenant(), $1, coalesce(max(ordinal), 0) + 1, $2, $3::uuid, $4 from security_test_checklist where test_element_id = $1`,
		el.ID, clip(strings.TrimSpace(*in.Item), 500), resp, due); err != nil {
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
	var stage string
	if err := tx.QueryRow(ctx, `select stage from ext_security_test where element_id = $1`, id).Scan(&stage); err != nil {
		return err
	}
	if stage == StageCancelled {
		return engine.InvalidCode("validation.sectest.locked", "stage", "il test è annullato: riaprilo per modificarlo")
	}
	return nil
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
	var done bool
	err = tx.QueryRow(ctx, `select done from security_test_checklist where test_element_id = $1 and ordinal = $2 for update`, el.ID, ordinal).Scan(&done)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("ordinal", "", "voce %d inesistente", ordinal)
	}
	if err != nil {
		return nil, err
	}
	if in.Note != nil {
		n := strings.TrimSpace(*in.Note)
		if len(n) > 2000 {
			return nil, engine.TooLong("note", 2000, "nota troppo lunga")
		}
		if _, err := tx.Exec(ctx, `update security_test_checklist set note = $3 where test_element_id = $1 and ordinal = $2`, el.ID, ordinal, n); err != nil {
			return nil, err
		}
	}
	if in.Item != nil && strings.TrimSpace(*in.Item) != "" {
		if _, err := tx.Exec(ctx, `update security_test_checklist set item = $3 where test_element_id = $1 and ordinal = $2`, el.ID, ordinal, clip(strings.TrimSpace(*in.Item), 500)); err != nil {
			return nil, err
		}
	}
	if in.Responsible != nil {
		var r *string
		if v := strings.TrimSpace(*in.Responsible); v != "" {
			r = &v
		}
		if _, err := tx.Exec(ctx, `update security_test_checklist set responsible_id = $3::uuid where test_element_id = $1 and ordinal = $2`, el.ID, ordinal, r); err != nil {
			return nil, err
		}
	}
	if in.DueOn != nil {
		d, err := parseDay("due_on", *in.DueOn)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `update security_test_checklist set due_on = $3 where test_element_id = $1 and ordinal = $2`, el.ID, ordinal, d); err != nil {
			return nil, err
		}
	}
	if in.Done != nil && *in.Done != done {
		if *in.Done {
			_, err = tx.Exec(ctx, `update security_test_checklist set done = true, done_by = $3::uuid, done_at = now() where test_element_id = $1 and ordinal = $2`,
				el.ID, ordinal, nullable(actor.MemberID))
		} else {
			_, err = tx.Exec(ctx, `update security_test_checklist set done = false, done_by = null, done_at = null where test_element_id = $1 and ordinal = $2`, el.ID, ordinal)
		}
		if err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "security_test", "checklist", map[string]any{"ordinal": ordinal, "done": *in.Done}, nil); err != nil {
			return nil, err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "sectest.checklist", EntityType: TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"ordinal": ordinal, "done": *in.Done}}); err != nil {
			return nil, err
		}
	}
	return s.checklist(ctx, tx, el.ID)
}

// RemoveChecklistItem toglie una voce dalla lista (verifica di usabilità, C11). Le altre tengono il loro numero:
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
	var item string
	err = tx.QueryRow(ctx, `delete from security_test_checklist where test_element_id = $1 and ordinal = $2 returning item`, el.ID, ordinal).Scan(&item)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("ordinal", "", "voce %d inesistente", ordinal)
	}
	if err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "security_test", "checklist", map[string]any{"ordinal": ordinal, "removed": true}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "sectest.checklist", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"ordinal": ordinal, "removed": item}}); err != nil {
		return nil, err
	}
	return s.checklist(ctx, tx, el.ID)
}

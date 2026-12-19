// Package reorg prepara le riorganizzazioni dell'albero (unità spostate sotto un altro padre o chiuse) come
// bozze con data di efficacia: prima di programmarle mostra chi guadagna e chi perde accesso, poi il giro
// periodico le applica tutte insieme nel giorno indicato. Risponde anche a «chi poteva vedere questo oggetto
// in quella data» dalla storia di incarichi, appartenenze e albero.
//
// Le firme già aperte non cambiano: il passo ricorda il livello che doveva firmare quando si è aperto.
package reorg

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Move è uno spostamento o una chiusura di un'unità.
type Move struct {
	UnitID        string  `json:"unit_id"`
	UnitName      string  `json:"unit_name"`
	NewParentID   *string `json:"new_parent_id"`
	NewParentName string  `json:"new_parent_name"`
	Close         bool    `json:"close"`
}

// Reorg è una riorganizzazione con i suoi spostamenti.
type Reorg struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Note        string     `json:"note"`
	EffectiveOn string     `json:"effective_on"`
	Status      string     `json:"status"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	AppliedAt   *time.Time `json:"applied_at"`
	Moves       []Move     `json:"moves"`
}

// Input è la bozza da salvare.
type Input struct {
	Title       string `json:"title"`
	Note        string `json:"note"`
	EffectiveOn string `json:"effective_on"`
	Moves       []Move `json:"moves"`
}

// Le riorganizzazioni cambiano il perimetro di molte persone: le prepara e le applica solo chi amministra.
func requireAdmin(a engine.Actor) error {
	if a.Has(rbac.TenantAdmin) {
		return nil
	}
	return engine.ErrForbidden
}

// List dà le riorganizzazioni, le più recenti prima, con i loro spostamenti.
func List(ctx context.Context, tx pgx.Tx, a engine.Actor) ([]Reorg, error) {
	if err := requireAdmin(a); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select r.id::text, r.title, coalesce(r.note, ''), to_char(r.effective_on, 'YYYY-MM-DD'), r.status,
		coalesce(m.display_name, ''), r.created_at, r.applied_at
		from org_reorgs r left join members m on m.tenant_id = r.tenant_id and m.id = r.created_by
		order by r.created_at desc limit 100`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Reorg, error) {
		var r Reorg
		err := row.Scan(&r.ID, &r.Title, &r.Note, &r.EffectiveOn, &r.Status, &r.CreatedBy, &r.CreatedAt, &r.AppliedAt)
		return r, err
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Moves, err = moves(ctx, tx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Get dà una riorganizzazione.
func Get(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*Reorg, error) {
	list, err := List(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

func moves(ctx context.Context, tx pgx.Tx, id string) ([]Move, error) {
	rows, err := tx.Query(ctx, `select m.unit_id::text, u.name, m.new_parent_id::text, coalesce(p.name, ''), m.close
		from org_reorg_moves m join org_units u on u.tenant_id = m.tenant_id and u.id = m.unit_id
		left join org_units p on p.tenant_id = m.tenant_id and p.id = m.new_parent_id
		where m.reorg_id = $1 order by lower(u.name)`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Move, error) {
		var m Move
		err := row.Scan(&m.UnitID, &m.UnitName, &m.NewParentID, &m.NewParentName, &m.Close)
		return m, err
	})
}

func (in *Input) clean() error {
	in.Title, in.Note = strings.TrimSpace(in.Title), strings.TrimSpace(in.Note)
	if in.Title == "" || len(in.Title) > 200 {
		return engine.InvalidCode("validation.reorg.title", "title", "scrivi un titolo")
	}
	if _, err := time.Parse(time.DateOnly, in.EffectiveOn); err != nil {
		return engine.InvalidCode("validation.reorg.date", "effective_on", "indica la data di efficacia")
	}
	if len(in.Moves) == 0 {
		return engine.InvalidCode("validation.reorg.moves", "moves", "aggiungi almeno uno spostamento")
	}
	seen := map[string]bool{}
	for _, m := range in.Moves {
		if !engine.IsUUID(m.UnitID) || seen[m.UnitID] || (m.NewParentID != nil && (!engine.IsUUID(*m.NewParentID) || *m.NewParentID == m.UnitID)) {
			return engine.InvalidCode("validation.reorg.moves", "moves", "spostamenti non validi")
		}
		if m.Close && m.NewParentID != nil {
			return engine.InvalidCode("validation.reorg.moves", "moves", "un'unità chiusa non si sposta")
		}
		seen[m.UnitID] = true
	}
	return nil
}

// Save crea (id vuoto) o riscrive una bozza. Le unità devono esistere e non essere chiuse.
func Save(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in Input) (string, error) {
	if err := requireAdmin(a); err != nil {
		return "", err
	}
	if err := in.clean(); err != nil {
		return "", err
	}
	if err := checkUnits(ctx, tx, in.Moves); err != nil {
		return "", err
	}
	action := "org.reorg.update"
	if id == "" {
		action = "org.reorg.create"
		if err := tx.QueryRow(ctx, `insert into org_reorgs (title, note, effective_on, created_by) values ($1, nullif($2, ''), $3::date, $4)
			returning id::text`, in.Title, in.Note, in.EffectiveOn, sqlval.Nullable(a.MemberID)).Scan(&id); err != nil {
			return "", err
		}
	} else {
		tag, err := tx.Exec(ctx, `update org_reorgs set title = $2, note = nullif($3, ''), effective_on = $4::date
			where id::text = $1 and status = 'draft'`, id, in.Title, in.Note, in.EffectiveOn)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 {
			return "", engine.InvalidCode("validation.reorg.status", "status", "si modifica solo una bozza")
		}
		if _, err := tx.Exec(ctx, `delete from org_reorg_moves where reorg_id = $1`, id); err != nil {
			return "", err
		}
	}
	for _, m := range in.Moves {
		if _, err := tx.Exec(ctx, `insert into org_reorg_moves (reorg_id, unit_id, new_parent_id, close) values ($1, $2, $3, $4)`,
			id, m.UnitID, m.NewParentID, m.Close); err != nil {
			return "", err
		}
	}
	return id, record(ctx, tx, &a, action, id, map[string]any{"title": in.Title, "effective_on": in.EffectiveOn, "moves": len(in.Moves)})
}

func checkUnits(ctx context.Context, tx pgx.Tx, ms []Move) error {
	ids := []string{}
	for _, m := range ms {
		ids = append(ids, m.UnitID)
		if m.NewParentID != nil {
			ids = append(ids, *m.NewParentID)
		}
	}
	var missing int
	if err := tx.QueryRow(ctx, `select count(*) from unnest($1::uuid[]) x(id)
		where not exists (select from org_units u where u.id = x.id and not u.archived)`, ids).Scan(&missing); err != nil {
		return err
	}
	if missing > 0 {
		return engine.InvalidCode("validation.reorg.unit", "moves", "un'unità indicata non esiste o è chiusa")
	}
	return nil
}

// Schedule programma la bozza dopo averla provata: alla data di efficacia la applica il giro periodico, e se
// la data è già arrivata la applica subito.
func Schedule(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (string, error) {
	r, err := Get(ctx, tx, a, id)
	if err != nil {
		return "", err
	}
	if r.Status != "draft" {
		return "", engine.InvalidCode("validation.reorg.status", "status", "si programma solo una bozza")
	}
	if _, err := Preview(ctx, tx, a, id); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `update org_reorgs set status = 'scheduled', scheduled_by = $2 where id = $1`, id, sqlval.Nullable(a.MemberID)); err != nil {
		return "", err
	}
	if err := record(ctx, tx, &a, "org.reorg.schedule", id, map[string]any{"effective_on": r.EffectiveOn}); err != nil {
		return "", err
	}
	if r.EffectiveOn > time.Now().Format(time.DateOnly) {
		return "scheduled", nil
	}
	return "applied", apply(ctx, tx, &a, r)
}

// Cancel annulla una bozza o una riorganizzazione programmata e non ancora applicata.
func Cancel(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	if err := requireAdmin(a); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `update org_reorgs set status = 'cancelled' where id::text = $1 and status in ('draft', 'scheduled')`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return engine.InvalidCode("validation.reorg.status", "status", "è già applicata o annullata")
	}
	return record(ctx, tx, &a, "org.reorg.cancel", id, map[string]any{})
}

// apply sposta e chiude le unità della riorganizzazione. Prima tutti gli spostamenti, poi le chiusure:
// un'unità si chiude solo se nessuna sua unità attiva resta sotto di lei.
func apply(ctx context.Context, tx pgx.Tx, a *engine.Actor, r *Reorg) error {
	if err := applyMoves(ctx, tx, r.Moves); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update org_reorgs set status = 'applied', applied_at = now() where id = $1`, r.ID); err != nil {
		return err
	}
	for _, m := range r.Moves {
		action, payload := "org.unit.move", map[string]any{"parent_id": m.NewParentID, "reorg_id": r.ID}
		if m.Close {
			action, payload = "org.unit.archive", map[string]any{"reorg_id": r.ID}
		}
		if err := record(ctx, tx, a, action, m.UnitID, payload); err != nil {
			return err
		}
	}
	return record(ctx, tx, a, "org.reorg.apply", r.ID, map[string]any{"moves": len(r.Moves)})
}

// applyMoves cambia l'albero senza registro: lo usa anche l'anteprima, dentro un punto di ripristino.
func applyMoves(ctx context.Context, tx pgx.Tx, ms []Move) error {
	for _, m := range ms {
		if m.Close {
			continue
		}
		if m.NewParentID != nil {
			var cycle bool
			if err := tx.QueryRow(ctx, `select $2::uuid in (select org_subtree($1::uuid))`, m.UnitID, *m.NewParentID).Scan(&cycle); err != nil {
				return err
			}
			if cycle {
				return engine.InvalidCode("validation.reorg.cycle", "moves", "uno spostamento metterebbe un'unità sotto sé stessa")
			}
		}
		if _, err := tx.Exec(ctx, `update org_units set parent_id = $2 where id = $1 and not archived`, m.UnitID, m.NewParentID); err != nil {
			return err
		}
	}
	for _, m := range ms {
		if !m.Close {
			continue
		}
		var children bool
		if err := tx.QueryRow(ctx, `select exists (select from org_units where parent_id = $1 and not archived)`, m.UnitID).Scan(&children); err != nil {
			return err
		}
		if children {
			return engine.InvalidCode("validation.reorg.close_children", "moves", "sposta prima le unità che stanno sotto quella da chiudere")
		}
		if _, err := tx.Exec(ctx, `update org_units set archived = true where id = $1`, m.UnitID); err != nil {
			return err
		}
	}
	return nil
}

func record(ctx context.Context, tx pgx.Tx, a *engine.Actor, action, id string, payload map[string]any) error {
	ev := audit.Event{Action: action, EntityType: "org_reorg", EntityID: id, Payload: payload}
	if strings.HasPrefix(action, "org.unit.") {
		ev.EntityType = "org_unit"
	}
	if a != nil {
		ev.ActorAccountID, ev.ActorMemberID, ev.IP = a.AccountID, a.MemberID, a.IP
	}
	return audit.Append(ctx, tx, ev)
}

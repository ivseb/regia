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
	"regia/internal/modules/reorg/internal/reorgsql"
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
	// Failure: perché alla sua data non si è potuta applicare; nil se non ci ha provato o se si è applicata.
	Failure *Failure `json:"failure"`
	Moves   []Move   `json:"moves"`
}

// Failure è il motivo per cui il giro periodico non ha applicato la riorganizzazione: il codice d'errore, che il client
// traduce, e il testo.
type Failure struct {
	At     time.Time `json:"at"`
	Code   string    `json:"code"`
	Detail string    `json:"detail"`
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
	rows, err := reorgsql.New(tx).ListReorgs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Reorg, len(rows))
	for i, r := range rows {
		out[i] = Reorg{ID: r.ID, Title: r.Title, Note: r.Note, EffectiveOn: r.EffectiveOn, Status: r.Status,
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, AppliedAt: r.AppliedAt}
		if r.FailedAt != nil {
			out[i].Failure = &Failure{At: *r.FailedAt, Code: r.FailureCode, Detail: r.FailureDetail}
		}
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
	rows, err := reorgsql.New(tx).ReorgMoves(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Move, len(rows))
	for i, m := range rows {
		out[i] = Move(m)
	}
	return out, nil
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
	q := reorgsql.New(tx)
	action := "org.reorg.update"
	if id == "" {
		action = "org.reorg.create"
		created, err := q.InsertReorg(ctx, reorgsql.InsertReorgParams{Title: in.Title, Note: in.Note, EffectiveOn: in.EffectiveOn,
			CreatedBy: sqlval.OptionalString(a.MemberID)})
		if err != nil {
			return "", err
		}
		id = created
	} else {
		n, err := q.UpdateDraftReorg(ctx, reorgsql.UpdateDraftReorgParams{ID: id, Title: in.Title, Note: in.Note, EffectiveOn: in.EffectiveOn})
		if err != nil {
			return "", err
		}
		if n == 0 {
			return "", engine.InvalidCode("validation.reorg.status", "status", "si modifica solo una bozza")
		}
		if err := q.DeleteReorgMoves(ctx, id); err != nil {
			return "", err
		}
	}
	for _, m := range in.Moves {
		if err := q.InsertReorgMove(ctx, reorgsql.InsertReorgMoveParams{ReorgID: id, UnitID: m.UnitID, NewParentID: m.NewParentID, Close: m.Close}); err != nil {
			return "", err
		}
	}
	return id, record(ctx, tx, &a, action, id, savedPayload{Title: in.Title, EffectiveOn: in.EffectiveOn, Moves: len(in.Moves)})
}

func checkUnits(ctx context.Context, tx pgx.Tx, ms []Move) error {
	ids := []string{}
	for _, m := range ms {
		ids = append(ids, m.UnitID)
		if m.NewParentID != nil {
			ids = append(ids, *m.NewParentID)
		}
	}
	missing, err := reorgsql.New(tx).MissingUnits(ctx, ids)
	if err != nil {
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
	if err := reorgsql.New(tx).ScheduleReorg(ctx, reorgsql.ScheduleReorgParams{ID: id, ScheduledBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return "", err
	}
	if err := record(ctx, tx, &a, "org.reorg.schedule", id, scheduledPayload{EffectiveOn: r.EffectiveOn}); err != nil {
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
	n, err := reorgsql.New(tx).CancelReorg(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.InvalidCode("validation.reorg.status", "status", "è già applicata o annullata")
	}
	return record(ctx, tx, &a, "org.reorg.cancel", id, struct{}{})
}

// apply sposta e chiude le unità della riorganizzazione. Prima tutti gli spostamenti, poi le chiusure:
// un'unità si chiude solo se nessuna sua unità attiva resta sotto di lei.
func apply(ctx context.Context, tx pgx.Tx, a *engine.Actor, r *Reorg) error {
	if err := applyMoves(ctx, tx, r.Moves); err != nil {
		return err
	}
	if err := reorgsql.New(tx).MarkReorgApplied(ctx, r.ID); err != nil {
		return err
	}
	for _, m := range r.Moves {
		action, payload := "org.unit.move", any(movedPayload{ParentID: m.NewParentID, ReorgID: r.ID})
		if m.Close {
			action, payload = "org.unit.archive", reorgRefPayload{ReorgID: r.ID}
		}
		if err := record(ctx, tx, a, action, m.UnitID, payload); err != nil {
			return err
		}
	}
	return record(ctx, tx, a, "org.reorg.apply", r.ID, appliedPayload{Moves: len(r.Moves)})
}

// applyMoves cambia l'albero senza registro: lo usa anche l'anteprima, dentro un punto di ripristino.
func applyMoves(ctx context.Context, tx pgx.Tx, ms []Move) error {
	q := reorgsql.New(tx)
	for _, m := range ms {
		if m.Close {
			continue
		}
		if m.NewParentID != nil {
			cycle, err := q.MoveWouldCycle(ctx, reorgsql.MoveWouldCycleParams{UnitID: m.UnitID, NewParentID: *m.NewParentID})
			if err != nil {
				return err
			}
			if cycle {
				return engine.InvalidCode("validation.reorg.cycle", "moves", "uno spostamento metterebbe un'unità sotto sé stessa")
			}
		}
		if err := q.SetUnitParent(ctx, reorgsql.SetUnitParentParams{ID: m.UnitID, ParentID: m.NewParentID}); err != nil {
			return err
		}
	}
	for _, m := range ms {
		if !m.Close {
			continue
		}
		children, err := q.UnitHasActiveChildren(ctx, m.UnitID)
		if err != nil {
			return err
		}
		if children {
			return engine.InvalidCode("validation.reorg.close_children", "moves", "sposta prima le unità che stanno sotto quella da chiudere")
		}
		if err := q.ArchiveUnit(ctx, m.UnitID); err != nil {
			return err
		}
	}
	return nil
}

func record(ctx context.Context, tx pgx.Tx, a *engine.Actor, action, id string, payload any) error {
	ev := audit.Event{Action: action, EntityType: "org_reorg", EntityID: id}
	if strings.HasPrefix(action, "org.unit.") {
		ev.EntityType = "org_unit"
	}
	if a != nil {
		ev.ActorAccountID, ev.ActorMemberID, ev.IP = a.AccountID, a.MemberID, a.IP
	}
	return audit.AppendPayload(ctx, tx, ev, payload)
}

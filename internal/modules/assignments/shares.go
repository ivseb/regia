package assignments

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/assignments/internal/assignmentssql"
)

// Share è la condivisione di un elemento con un'unità: «read» la fa leggere, «collaborate» anche
// modificare, a chi ha il permesso su quell'unità o su una sua sotto-unità.
type Share struct {
	UnitID   string    `json:"unit_id"`
	UnitName string    `json:"unit_name"`
	Level    string    `json:"level"`
	Reason   string    `json:"reason"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
}

// Sharing è l'unità responsabile di un elemento con le sue condivisioni.
type Sharing struct {
	UnitID   *string `json:"unit_id"`
	UnitName string  `json:"unit_name"`
	Shares   []Share `json:"shares"`
	// Inherited: le unità che vedono l'elemento perché è condiviso un suo contenitore.
	Inherited []string `json:"inherited"`
	// Requesting: l'unità che ha chiesto la richiesta, quando la legge senza risponderne ("" altrimenti).
	Requesting string `json:"requesting"`
	CanManage  bool   `json:"can_manage"`
}

// target legge l'elemento indicato per identificativo o chiave, se chi chiede lo vede: la riservatezza
// prevale anche qui.
func target(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (id string, unit *string, err error) {
	t, err := assignmentssql.New(tx).ShareTarget(ctx, assignmentssql.ShareTargetParams{Ref: ref, MemberID: a.MemberID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !t.Visible) {
		return "", nil, engine.ErrNotFound
	}
	return t.ID, t.UnitID, err
}

// manages: chi scrive sull'elemento per l'organizzazione o per la sua unità responsabile ne decide unità e
// condivisioni; chi collabora per condivisione no.
func manages(a engine.Actor, unit *string) bool {
	return a.Has("element.write") || (unit != nil && a.HasOn("element.write", *unit))
}

// SharingOf dà unità responsabile e condivisioni dell'elemento.
func SharingOf(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*Sharing, error) {
	id, unit, err := target(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	out := &Sharing{UnitID: unit, Shares: []Share{}, CanManage: manages(a, unit)}
	q := assignmentssql.New(tx)
	head, err := q.SharingHeader(ctx, id)
	if err != nil {
		return nil, err
	}
	out.UnitName, out.Inherited, out.Requesting = head.UnitName, head.Inherited, head.Requesting
	rows, err := q.ListShares(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.Shares = append(out.Shares, Share{UnitID: r.UnitID, UnitName: r.UnitName, Level: r.Level, Reason: r.Reason, By: r.By, At: r.CreatedAt})
	}
	return out, nil
}

// ShareInput è una condivisione da dare o cambiare.
type ShareInput struct {
	Level  string `json:"level"`
	Reason string `json:"reason"`
}

// SetShare condivide l'elemento con un'unità, o ne cambia il livello. Il motivo è obbligatorio.
func SetShare(ctx context.Context, tx pgx.Tx, a engine.Actor, ref, unitID string, in ShareInput) error {
	id, unit, err := target(ctx, tx, a, ref)
	if err != nil {
		return err
	}
	if !manages(a, unit) {
		return engine.ErrForbidden
	}
	reason := strings.TrimSpace(in.Reason)
	switch {
	case in.Level != "read" && in.Level != "collaborate":
		return engine.InvalidCode("validation.share.level", "level", "scegli se l'unità vede o collabora")
	case reason == "":
		return engine.InvalidCode("validation.share.reason", "reason", "scrivi perché condividi")
	case len([]rune(reason)) > 500:
		return engine.Invalid("reason", "al massimo 500 caratteri")
	}
	if err := shareableUnit(ctx, tx, unitID, unit); err != nil {
		return err
	}
	if err := assignmentssql.New(tx).UpsertShare(ctx, assignmentssql.UpsertShareParams{ElementID: id, UnitID: unitID, Level: in.Level, Reason: reason, MemberID: a.MemberID}); err != nil {
		return err
	}
	return record(ctx, tx, a, "element.share", "element", id, &shareAudit{UnitID: unitID, Level: in.Level, Reason: reason})
}

// shareableUnit: un'unità dell'organizzazione attiva, non un fornitore e non l'unità responsabile.
func shareableUnit(ctx context.Context, tx pgx.Tx, unitID string, owner *string) error {
	var ok bool
	if engine.IsUUID(unitID) {
		var err error
		if ok, err = assignmentssql.New(tx).ShareableUnit(ctx, unitID); err != nil {
			return err
		}
	}
	if !ok || (owner != nil && *owner == unitID) {
		return engine.InvalidCode("validation.share.unit", "unit_id", "scegli un'unità diversa da quella responsabile")
	}
	return nil
}

// RemoveShare toglie la condivisione con un'unità.
func RemoveShare(ctx context.Context, tx pgx.Tx, a engine.Actor, ref, unitID string) error {
	id, unit, err := target(ctx, tx, a, ref)
	if err != nil {
		return err
	}
	if !manages(a, unit) {
		return engine.ErrForbidden
	}
	n, err := assignmentssql.New(tx).DeleteShare(ctx, assignmentssql.DeleteShareParams{ElementID: id, UnitID: unitID})
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return record(ctx, tx, a, "element.unshare", "element", id, &unshareAudit{UnitID: unitID})
}

// SetUnit cambia l'unità responsabile dell'elemento e di ciò che contiene e la ereditava. Serve il
// permesso di scrittura sia sull'unità di prima sia su quella nuova: nessuno sposta lavoro fuori dal
// suo perimetro né dentro quello altrui.
func SetUnit(ctx context.Context, tx pgx.Tx, a engine.Actor, ref, unitID, reason string) error {
	id, unit, err := target(ctx, tx, a, ref)
	if err != nil {
		return err
	}
	if !manages(a, unit) || !a.HasOn("element.write", unitID) {
		return engine.ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return engine.InvalidCode("validation.share.reason", "reason", "scrivi perché cambi l'unità responsabile")
	}
	q := assignmentssql.New(tx)
	ok, err := q.ShareableUnit(ctx, unitID)
	if err != nil || !ok {
		if err == nil {
			err = engine.InvalidCode("validation.share.unit", "unit_id", "scegli un'unità attiva dell'organizzazione")
		}
		return err
	}
	if err := q.MoveElementUnit(ctx, assignmentssql.MoveElementUnitParams{ElementID: id, UnitID: unitID, PreviousUnitID: unit}); err != nil {
		return err
	}
	return record(ctx, tx, a, "element.unit", "element", id, &moveUnitAudit{From: unit, To: unitID, Reason: reason})
}

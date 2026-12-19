package assignments

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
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
	CanManage bool     `json:"can_manage"`
}

// target legge l'elemento indicato per identificativo o chiave, se chi chiede lo vede: la riservatezza
// prevale anche qui.
func target(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (id string, unit *string, err error) {
	var visible bool
	err = tx.QueryRow(ctx, `select e.id::text, e.unit_id::text, e.confidential_root_id is null or conf_can_see(e.confidential_root_id, $2::uuid)
		from elements e where (e.id::text = $1 or e.id = element_ref_id($1)) and e.deleted_at is null`, ref, a.MemberID).Scan(&id, &unit, &visible)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !visible) {
		return "", nil, engine.ErrNotFound
	}
	return id, unit, err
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
	if err := tx.QueryRow(ctx, `select coalesce((select name from org_units where id = e.unit_id), ''),
		array(select u.name from org_units u where u.id = any(e.shared_read)
		  and u.id not in (select unit_id from element_shares where element_id = e.id) order by u.name)
		from elements e where e.id = $1`, id).Scan(&out.UnitName, &out.Inherited); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select s.unit_id::text, u.name, s.level, coalesce(s.reason, ''), coalesce(m.display_name, ''), s.created_at
		from element_shares s join org_units u on u.id = s.unit_id left join members m on m.id = s.created_by
		where s.element_id = $1 order by u.name`, id)
	if err != nil {
		return nil, err
	}
	out.Shares, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Share, error) {
		var s Share
		return s, r.Scan(&s.UnitID, &s.UnitName, &s.Level, &s.Reason, &s.By, &s.At)
	})
	return out, err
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
	if _, err := tx.Exec(ctx, `insert into element_shares (element_id, unit_id, level, reason, created_by)
		values ($1, $2, $3, $4, nullif($5, '')::uuid)
		on conflict (tenant_id, element_id, unit_id) do update set level = excluded.level, reason = excluded.reason,
		  created_by = excluded.created_by, created_at = now()`, id, unitID, in.Level, reason, a.MemberID); err != nil {
		return err
	}
	return recordElement(ctx, tx, a, "element.share", id, map[string]any{"unit_id": unitID, "level": in.Level, "reason": reason})
}

// shareableUnit: un'unità dell'organizzazione attiva, non un fornitore e non l'unità responsabile.
func shareableUnit(ctx context.Context, tx pgx.Tx, unitID string, owner *string) error {
	var ok bool
	if engine.IsUUID(unitID) {
		if err := tx.QueryRow(ctx, `select exists (select from org_units where id = $1 and not archived and kind <> 'supplier')`, unitID).Scan(&ok); err != nil {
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
	tag, err := tx.Exec(ctx, `delete from element_shares where element_id = $1 and unit_id::text = $2`, id, unitID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return engine.ErrNotFound
	}
	return recordElement(ctx, tx, a, "element.unshare", id, map[string]any{"unit_id": unitID})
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
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select from org_units where id = $1 and not archived and kind <> 'supplier')`, unitID).Scan(&ok); err != nil || !ok {
		if err == nil {
			err = engine.InvalidCode("validation.share.unit", "unit_id", "scegli un'unità attiva dell'organizzazione")
		}
		return err
	}
	if _, err := tx.Exec(ctx, `with recursive sub(id) as (
		  select $1::uuid union select e.id from elements e join sub on e.parent_id = sub.id
		) update elements e set unit_id = $2 from sub
		where e.id = sub.id and (e.id = $1 or e.unit_id is not distinct from $3::uuid)`, id, unitID, unit); err != nil {
		return err
	}
	return recordElement(ctx, tx, a, "element.unit", id, map[string]any{"from": unit, "to": unitID, "reason": reason})
}

func recordElement(ctx context.Context, tx pgx.Tx, a engine.Actor, action, id string, payload map[string]any) error {
	if engine.ActsAsAdmin(a) {
		if r := engine.ByAdminReasonOf(ctx); r != "" {
			payload["by_admin_reason"] = r
		}
	}
	return audit.Append(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP,
		Action: action, EntityType: "element", EntityID: id, Payload: payload})
}

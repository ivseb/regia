package admin

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
	"regia/internal/platform/admin/internal/rolesql"
	"regia/internal/platform/rbac"
)

// Da dove arrivano le persone di un gruppo: a mano, da un gruppo aziendale (idp.go) o da un'unità dell'organigramma.
// Con l'unità l'appartenenza la segue il database (sync_unit_groups), perché le persone di un'unità cambiano da più parti.

// GroupUnit è l'unità da cui un gruppo prende le persone.
type GroupUnit struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// IncludeSub: valgono anche le persone delle unità sotto.
	IncludeSub bool `json:"include_sub"`
}

// GroupUnitChange dice chi entra e chi esce se il gruppo prende le persone da un'unità.
type GroupUnitChange struct {
	Joining []string `json:"joining"`
	Leaving []string `json:"leaving"`
}

var (
	// ErrUnitManaged: l'appartenenza a un gruppo che prende le persone da un'unità si cambia nell'unità.
	ErrUnitManaged = &Error{Status: 409, Code: "group.unit_managed",
		Msg: "Le persone di questo gruppo arrivano da un reparto: si aggiungono e si tolgono lì."}
	// ErrUnitAdmin: chi gestisce un'unità sceglie le sue persone, e non può così dare l'amministrazione.
	ErrUnitAdmin = &Error{Status: 409, Code: "group.unit_admin",
		Msg: "Un gruppo che amministra l'organizzazione non può prendere le persone da un reparto: chi gestisce il reparto deciderebbe chi amministra."}
)

func givesAdmin(perms []string) bool {
	return slices.Contains(perms, rbac.All) || slices.Contains(perms, rbac.TenantAdmin)
}

// checkNotUnitManaged rifiuta i gruppi che prendono le persone da un'unità.
func checkNotUnitManaged(ctx context.Context, tx pgx.Tx, groupIDs []string) error {
	managed, err := membersql.New(tx).AnyGroupUnitManaged(ctx, groupIDs)
	if err != nil {
		return err
	}
	if managed {
		return ErrUnitManaged
	}
	return nil
}

// checkUnitGroupRole rifiuta l'amministrazione a un gruppo che prende le persone da un'unità.
func checkUnitGroupRole(ctx context.Context, tx pgx.Tx, groupID string, perms []string) error {
	if groupID == "" || !givesAdmin(perms) {
		return nil
	}
	managed, err := membersql.New(tx).AnyGroupUnitManaged(ctx, []string{groupID})
	if err != nil {
		return err
	}
	if managed {
		return ErrUnitAdmin
	}
	return nil
}

// PreviewGroupUnit dice chi entrerebbe e chi uscirebbe, senza cambiare nulla.
func (s *Service) PreviewGroupUnit(ctx context.Context, tenantID, groupID, unitID string, includeSub bool) (*GroupUnitChange, error) {
	if !ValidID(groupID) || !ValidID(unitID) {
		return nil, ErrNotFound
	}
	out := &GroupUnitChange{Joining: []string{}, Leaving: []string{}}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := rolesql.New(tx).GroupUnitDiff(ctx, rolesql.GroupUnitDiffParams{UnitID: unitID, UnitSub: includeSub, GroupID: groupID})
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.Joins != nil && *r.Joins {
				out.Joining = append(out.Joining, r.Name)
			} else {
				out.Leaving = append(out.Leaving, r.Name)
			}
		}
		return nil
	})
	return out, err
}

// SetGroupUnit fa arrivare le persone del gruppo dall'unità indicata; senza unità il gruppo torna a mano e chi c'è resta.
func (s *Service) SetGroupUnit(ctx context.Context, a Actor, groupID, unitID string, includeSub bool) error {
	if !ValidID(groupID) || (unitID != "" && !ValidID(unitID)) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error { return setGroupUnit(ctx, tx, a, groupID, unitID, includeSub) })
}

// groupUnitPayload è il registro del cambio di provenienza delle persone di un gruppo.
type groupUnitPayload struct {
	Unit       string `json:"unit"`
	From       string `json:"from"`
	IncludeSub bool   `json:"include_sub"`
}

func setGroupUnit(ctx context.Context, tx pgx.Tx, a Actor, groupID, unitID string, includeSub bool) error {
	q := rolesql.New(tx)
	cur, err := q.GroupSource(ctx, groupID)
	if err != nil {
		return notFound(err)
	}
	if cur.System {
		return conflict("group.system", "«Tutti i membri» comprende già ogni membro: scegli un altro gruppo")
	}
	if unitID == "" {
		includeSub = false
	}
	if cur.UnitID == unitID && cur.UnitSub == includeSub {
		return nil
	}
	perms, err := groupPerms(ctx, tx, []string{groupID})
	if err != nil {
		return err
	}
	if err := a.canGrant(ctx, tx, perms); err != nil {
		return err
	}
	if unitID != "" {
		if givesAdmin(perms) {
			return ErrUnitAdmin
		}
		if _, err := q.UnitForGroup(ctx, unitID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return invalid("unit_id", "reparto inesistente")
			}
			return err
		}
		// Una provenienza sola: il gruppo aziendale lascia il posto all'unità.
		if err := q.DeleteGroupMappings(ctx, groupID); err != nil {
			return err
		}
	}
	if err := q.SetGroupUnit(ctx, rolesql.SetGroupUnitParams{ID: groupID, UnitID: optionalTrim(unitID), UnitSub: includeSub}); err != nil {
		return err
	}
	if err := q.SyncUnitGroup(ctx, groupID); err != nil {
		return err
	}
	return a.audit(ctx, tx, "group.source", "group", groupID, groupUnitPayload{Unit: unitID, From: cur.UnitID, IncludeSub: includeSub})
}

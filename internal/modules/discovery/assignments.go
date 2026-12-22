package discovery

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/discovery/internal/discoverysql"
	"regia/internal/platform/sqlval"
)

// roleKeys associa il livello di accesso alla chiave del ruolo di sistema che lo dà.
var roleKeys = map[string]string{"read": "discovery_reader", "edit": "discovery_editor", "publish": "discovery_publisher"}

// Holder è il titolare di un incarico sulla Discovery: esattamente uno fra persona, gruppo e unità.
type Holder struct{ Member, Group, Unit string }

// Grant è un incarico da dare su una Discovery.
type Grant struct {
	Holder Holder
	Access string
	Reason string
	// Until è l'ultimo giorno (AAAA-MM-GG) in cui l'incarico vale; vuoto se non scade.
	Until string
}

// Granted è l'incarico creato.
type Granted struct {
	ID, RoleID string
}

func (h Holder) validate() error {
	n := 0
	for _, id := range []string{h.Member, h.Group, h.Unit} {
		if id != "" {
			if !engine.IsUUID(id) {
				return engine.ErrNotFound
			}
			n++
		}
	}
	if n != 1 {
		return engine.InvalidCode("validation.assignment.holder", "member", "indica una persona, un gruppo o un'unità")
	}
	return nil
}

// Assign dà l'incarico sulla Discovery. Se il titolare ne ha già uno valido lo chiude con lo stesso motivo:
// cambiare livello è revocare e riassegnare, e resta nella storia.
func Assign(ctx context.Context, tx pgx.Tx, actor engine.Actor, discoveryID string, g Grant) (Granted, error) {
	key, ok := roleKeys[g.Access]
	reason := strings.TrimSpace(g.Reason)
	if !ok || !engine.IsUUID(discoveryID) {
		return Granted{}, engine.ErrForbidden
	}
	if err := g.Holder.validate(); err != nil {
		return Granted{}, err
	}
	if reason == "" || !Valid(reason, 500) {
		return Granted{}, engine.InvalidCode("validation.assignment.reason", "reason", "scrivi il motivo dell'incarico")
	}
	if g.Until != "" {
		if d, err := time.Parse(time.DateOnly, g.Until); err != nil || d.Before(time.Now().AddDate(0, 0, -1)) {
			return Granted{}, engine.InvalidCode("validation.assignment.dates", "until", "data non valida")
		}
	}
	if err := checkHolder(ctx, tx, discoveryID, g.Holder); err != nil {
		return Granted{}, err
	}
	if _, err := closeHeld(ctx, tx, actor, discoveryID, g.Holder, reason); err != nil {
		return Granted{}, err
	}
	row, err := discoverysql.New(tx).AssignRole(ctx, discoverysql.AssignRoleParams{RoleKey: &key, DiscoveryID: discoveryID,
		Member: sqlval.OptionalString(g.Holder.Member), Grp: sqlval.OptionalString(g.Holder.Group), Unit: sqlval.OptionalString(g.Holder.Unit),
		Until: sqlval.OptionalString(g.Until), Reason: &reason, GrantedBy: sqlval.OptionalString(actor.MemberID)})
	return Granted{ID: row.ID, RoleID: row.RoleID}, err
}

// checkHolder verifica che il titolare esista e non sia il proprietario, che ha già tutto.
func checkHolder(ctx context.Context, tx pgx.Tx, discoveryID string, h Holder) error {
	var ok bool
	var err error
	q := discoverysql.New(tx)
	switch {
	case h.Member != "":
		ok, err = q.ActiveStandardMember(ctx, h.Member)
		if err == nil && ok {
			var owner bool
			owner, err = q.IsOwner(ctx, discoverysql.IsOwnerParams{DiscoveryID: discoveryID, Member: h.Member})
			if owner {
				return engine.ErrConflict
			}
		}
	case h.Group != "":
		ok, err = q.GroupExists(ctx, h.Group)
	default:
		ok, err = q.UnitExists(ctx, h.Unit)
	}
	if err != nil {
		return err
	}
	if !ok {
		return engine.ErrNotFound
	}
	return nil
}

// closeHeld chiude gli incarichi validi del titolare sulla Discovery e restituisce quanti erano.
func closeHeld(ctx context.Context, tx pgx.Tx, actor engine.Actor, discoveryID string, h Holder, reason string) (int64, error) {
	return discoverysql.New(tx).CloseHeld(ctx, discoverysql.CloseHeldParams{DiscoveryID: discoveryID,
		Member: sqlval.OptionalString(h.Member), Grp: sqlval.OptionalString(h.Group), Unit: sqlval.OptionalString(h.Unit), RevokedBy: actor.MemberID, Reason: &reason})
}

// Revoked è l'incarico chiuso: di chi era, per scartare le sintesi di chi ha perso l'accesso.
type Revoked struct {
	Holder Holder
	RoleID string
}

// Revoke chiude adesso un incarico sulla Discovery: resta nella storia con chi l'ha chiuso e il motivo.
func Revoke(ctx context.Context, tx pgx.Tx, actor engine.Actor, discoveryID, assignmentID, reason string) (Revoked, error) {
	reason = strings.TrimSpace(reason)
	if !engine.IsUUID(assignmentID) {
		return Revoked{}, engine.ErrNotFound
	}
	if reason == "" || !Valid(reason, 500) {
		return Revoked{}, engine.InvalidCode("validation.assignment.reason", "reason", "scrivi il motivo dell'incarico")
	}
	var out Revoked
	r, err := discoverysql.New(tx).RevokeAssignment(ctx, discoverysql.RevokeAssignmentParams{ID: assignmentID, DiscoveryID: discoveryID, RevokedBy: actor.MemberID, Reason: &reason})
	if errors.Is(err, pgx.ErrNoRows) {
		return out, engine.ErrNotFound
	}
	out.RoleID = r.RoleID
	out.Holder = Holder{Member: sqlval.Deref(r.MemberID), Group: sqlval.Deref(r.GroupID), Unit: sqlval.Deref(r.HolderUnitID)}
	return out, err
}

// RevokeHolder chiude tutti gli incarichi validi di un titolare sulla Discovery, quando chi chiede non
// ne indica uno solo.
func RevokeHolder(ctx context.Context, tx pgx.Tx, actor engine.Actor, discoveryID string, h Holder, reason string) error {
	reason = strings.TrimSpace(reason)
	if err := h.validate(); err != nil {
		return err
	}
	if reason == "" || !Valid(reason, 500) {
		return engine.InvalidCode("validation.assignment.reason", "reason", "scrivi il motivo dell'incarico")
	}
	n, err := closeHeld(ctx, tx, actor, discoveryID, h, reason)
	if err == nil && n == 0 {
		err = engine.ErrNotFound
	}
	return err
}

// ForgetSummaries scarta le sintesi personali di chi cambia accesso: di una persona, o di tutti se il
// titolare è un gruppo o un'unità.
func ForgetSummaries(ctx context.Context, tx pgx.Tx, discoveryID string, h Holder) error {
	if h.Member != "" {
		return DeleteMemberSummaries(ctx, tx, discoveryID, h.Member)
	}
	return discoverysql.New(tx).DeleteSummaries(ctx, discoveryID)
}

package assignments

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/assignments/internal/assignmentssql"
	"regia/internal/platform/sqlval"
)

// assignmentOf converte una riga di lettura nell'incarico che la scheda mostra.
func assignmentOf(r assignmentssql.ListForUnitRow) Assignment {
	return Assignment{ID: r.ID, RoleID: r.RoleID, RoleName: r.RoleName, HolderKind: r.HolderKind, HolderID: r.HolderID, HolderName: r.HolderName,
		UnitID: r.UnitID, UnitName: r.UnitName, OnlyThisUnit: r.OnlyThisUnit, From: r.ValidFrom, Until: r.ExpiresAt, LastDay: r.LastDay, Origin: r.Origin,
		Reason: r.Reason, Active: r.Active, CanRevoke: r.CanRevoke, ConfirmBy: r.ConfirmBy, CanConfirm: r.CanConfirm}
}

// canSee: la mappa degli incarichi è per chi lavora nell'organizzazione e per il responsabile
// dell'unità (gli esterni e i richiedenti non la leggono).
func canSee(a engine.Actor) bool { return engine.ActsAsAdmin(a) || a.HasSomewhere("element.read") }

// ForUnit elenca gli incarichi dati sull'unità, anche chiusi.
func ForUnit(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID string) ([]Assignment, error) {
	if !engine.IsUUID(unitID) {
		return nil, engine.ErrNotFound
	}
	if !canSee(a) {
		managed, err := assignmentssql.New(tx).UnitIsManaged(ctx, assignmentssql.UnitIsManagedParams{UnitID: unitID, MemberID: sqlval.OptionalString(a.MemberID)})
		if err != nil {
			return nil, err
		}
		if !managed {
			return nil, engine.ErrForbidden
		}
	}
	rows, err := assignmentssql.New(tx).ListForUnit(ctx, assignmentssql.ListForUnitParams{UnitID: unitID, ActsAsAdmin: engine.ActsAsAdmin(a), MemberID: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, len(rows))
	for i, r := range rows {
		out[i] = assignmentOf(r)
	}
	return out, nil
}

// ForMember elenca gli incarichi della persona sull'organizzazione e sulle unità, diretti o tramite
// i suoi gruppi e le sue unità.
func ForMember(ctx context.Context, tx pgx.Tx, a engine.Actor, memberID string) ([]Assignment, error) {
	if !engine.IsUUID(memberID) {
		return nil, engine.ErrNotFound
	}
	if !canSee(a) && memberID != a.MemberID {
		return nil, engine.ErrForbidden
	}
	rows, err := assignmentssql.New(tx).ListForMember(ctx, assignmentssql.ListForMemberParams{SubjectID: memberID, ActsAsAdmin: engine.ActsAsAdmin(a), MemberID: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, len(rows))
	for i, r := range rows {
		out[i] = assignmentOf(assignmentssql.ListForUnitRow(r))
	}
	return out, nil
}

// RoleOption è un ruolo che l'attore può assegnare sull'unità.
type RoleOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Delegable   bool   `json:"delegable"`
}

// AssignableRoles: chi amministra vede ogni ruolo assegnabile su un'unità; il responsabile i soli
// delegabili, e solo nel suo sottoalbero.
func AssignableRoles(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID string) ([]RoleOption, error) {
	rows, err := assignmentssql.New(tx).AssignableRoles(ctx, assignmentssql.AssignableRolesParams{UnitID: unitID, ActsAsAdmin: engine.ActsAsAdmin(a), MemberID: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		return nil, err
	}
	out := make([]RoleOption, len(rows))
	for i, r := range rows {
		out[i] = RoleOption(r)
	}
	return out, nil
}

// LedUnitKinds dà il tipo di ogni unità non archiviata che la persona guida (reparto, team, programma…): una voce per
// unità, vuoto se non ne guida nessuna.
func LedUnitKinds(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	return assignmentssql.New(tx).LedUnitKinds(ctx, memberID)
}

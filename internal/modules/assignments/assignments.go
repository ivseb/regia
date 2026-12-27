// Package assignments assegna e revoca gli incarichi su un'unità: ruolo, titolare (persona, gruppo o
// unità), ambito con o senza sotto-unità, date e motivo. Chi amministra assegna ogni ruolo; il
// responsabile di un'unità solo i ruoli delegabili, nel suo sottoalbero e mai a sé stesso.
package assignments

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/assignments/internal/assignmentssql"
	"regia/internal/platform/separation"
	"regia/internal/platform/sqlval"
)

// Input è un incarico da assegnare su un'unità.
type Input struct {
	RoleID string `json:"role_id"`
	// Titolare: esattamente uno fra persona, gruppo e unità.
	MemberID     string `json:"member_id"`
	GroupID      string `json:"group_id"`
	HolderUnitID string `json:"holder_unit_id"`
	// HolderIncludeSub: l'unità titolare vale anche per chi sta nelle sue sotto-unità.
	HolderIncludeSub bool `json:"holder_include_sub"`
	// OnlyThisUnit: l'incarico non vale per le sotto-unità dell'ambito.
	OnlyThisUnit bool   `json:"only_this_unit"`
	From         string `json:"from"`
	Until        string `json:"until"`
	Reason       string `json:"reason"`
}

// Assignment è un incarico come lo legge la scheda dell'unità o della persona.
type Assignment struct {
	ID           string     `json:"id"`
	RoleID       string     `json:"role_id"`
	RoleName     string     `json:"role_name"`
	HolderKind   string     `json:"holder_kind"`
	HolderID     string     `json:"holder_id"`
	HolderName   string     `json:"holder_name"`
	UnitID       *string    `json:"unit_id"`
	UnitName     string     `json:"unit_name"`
	OnlyThisUnit bool       `json:"only_this_unit"`
	From         time.Time  `json:"from"`
	Until        *time.Time `json:"until"`
	// LastDay: l'ultimo giorno compreso, da mostrare; Until è la mezzanotte del giorno dopo.
	LastDay   *string `json:"last_day"`
	Origin    string  `json:"origin"`
	Reason    string  `json:"reason"`
	Active    bool    `json:"active"`
	CanRevoke bool    `json:"can_revoke"`
	// ConfirmBy: l'incarico manuale di chi ha cambiato unità decade a questa data se nessuno lo conferma.
	ConfirmBy  *string `json:"confirm_by"`
	CanConfirm bool    `json:"can_confirm"`
}

// authority dice se l'attore può assegnare o revocare un incarico con quel ruolo su quell'unità, e
// con quale origine: «manual» per chi amministra, «manager» per il responsabile dell'unità.
func authority(ctx context.Context, tx pgx.Tx, a engine.Actor, roleID, unitID string) (string, error) {
	auth, err := assignmentssql.New(tx).RoleAuthority(ctx, assignmentssql.RoleAuthorityParams{RoleID: roleID, UnitID: unitID, MemberID: sqlval.OptionalString(a.MemberID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidCode("validation.assignment.role", "role_id", "ruolo inesistente")
	}
	if err != nil {
		return "", err
	}
	if auth.AdminRole || !auth.UnitScope {
		return "", engine.InvalidCode("validation.assignment.unit_scope", "role_id", "questo ruolo non si assegna su un'unità")
	}
	if engine.ActsAsAdmin(a) {
		return "manual", nil
	}
	if auth.Managed && auth.Delegable {
		return "manager", nil
	}
	return "", engine.ErrForbidden
}

func validate(in Input) error {
	n := 0
	for _, id := range []string{in.MemberID, in.GroupID, in.HolderUnitID} {
		if id != "" {
			if !engine.IsUUID(id) {
				return engine.InvalidCode("validation.assignment.holder", "member_id", "titolare inesistente")
			}
			n++
		}
	}
	if n != 1 {
		return engine.InvalidCode("validation.assignment.holder", "member_id", "indica una persona, un gruppo o un'unità")
	}
	if in.HolderIncludeSub && in.HolderUnitID == "" {
		return engine.InvalidCode("validation.assignment.holder", "holder_include_sub", "le sotto-unità valgono solo per un'unità titolare")
	}
	for f, d := range map[string]string{"from": in.From, "until": in.Until} {
		if _, err := time.Parse(time.DateOnly, d); d != "" && err != nil {
			return engine.InvalidCode("validation.assignment.dates", f, "data non valida")
		}
	}
	if in.From != "" && in.Until != "" && in.Until < in.From {
		return engine.InvalidCode("validation.assignment.dates", "until", "la fine viene prima dell'inizio")
	}
	return nil
}

// Assign crea l'incarico sull'unità e lo registra. Restituisce anche gli avvisi di separazione dei
// compiti: ruoli incompatibili sulla stessa persona, quando l'organizzazione li consente con un avviso.
func Assign(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID string, in Input) (string, []separation.Warning, error) {
	if !engine.IsUUID(unitID) || !engine.IsUUID(in.RoleID) {
		return "", nil, engine.ErrNotFound
	}
	if err := validate(in); err != nil {
		return "", nil, err
	}
	origin, err := authority(ctx, tx, a, in.RoleID, unitID)
	if err != nil {
		return "", nil, err
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return "", nil, engine.InvalidCode("validation.assignment.reason", "reason", "scrivi il motivo dell'incarico")
	}
	if origin == "manager" && in.MemberID == a.MemberID {
		return "", nil, engine.InvalidCode("validation.assignment.self", "member_id", "non puoi assegnare un incarico a te stesso")
	}
	if origin == "manager" && in.MemberID == "" {
		if err := noGainThroughHolder(ctx, tx, a, unitID, in); err != nil {
			return "", nil, err
		}
	}
	warnings, override, err := enforce(ctx, tx, a, unitID, in)
	if err != nil {
		return "", nil, err
	}
	id, err := insertAssignment(ctx, tx, a, unitID, in, origin, reason)
	if err != nil {
		return "", nil, err
	}
	payload := &assignAudit{UnitID: unitID, RoleID: in.RoleID, MemberID: in.MemberID, GroupID: in.GroupID,
		HolderUnitID: in.HolderUnitID, Origin: origin, Reason: reason, SeparationOverride: override}
	if len(warnings) > 0 {
		payload.SeparationWarnings = warnings
	}
	return id, warnings, record(ctx, tx, a, "assignment.create", "role_assignment", id, payload)
}

// noGainThroughHolder: un responsabile dà un incarico anche a un gruppo o a un reparto di cui fa parte, ma non per
// prendersi così un permesso che sull'unità non ha.
func noGainThroughHolder(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID string, in Input) error {
	perms, err := assignmentssql.New(tx).PermissionsHeldThrough(ctx, assignmentssql.PermissionsHeldThroughParams{RoleID: in.RoleID,
		GroupID: sqlval.OptionalString(in.GroupID), HolderUnitID: sqlval.OptionalString(in.HolderUnitID), HolderIncludeSub: in.HolderIncludeSub, MemberID: a.MemberID})
	if err != nil {
		return err
	}
	for _, p := range perms {
		if !a.Has(p) && !a.HasOn(p, unitID) {
			return engine.InvalidCode("validation.assignment.self_through", "member_id", "fai parte del gruppo o del reparto scelto e riceveresti un permesso che non hai")
		}
	}
	return nil
}

func insertAssignment(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID string, in Input, origin, reason string) (string, error) {
	id, err := assignmentssql.New(tx).InsertAssignment(ctx, assignmentssql.InsertAssignmentParams{
		RoleID: in.RoleID, OnlyThisUnit: in.OnlyThisUnit, MemberID: sqlval.OptionalString(in.MemberID), GroupID: sqlval.OptionalString(in.GroupID),
		HolderUnitID: sqlval.OptionalString(in.HolderUnitID), HolderIncludeSub: in.HolderIncludeSub, ValidFrom: sqlval.OptionalString(in.From),
		Until: sqlval.OptionalString(in.Until), Origin: origin, Reason: reason, GrantedBy: sqlval.OptionalString(a.MemberID), UnitID: unitID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidCode("validation.assignment.holder", "member_id", "unità o titolare non disponibili")
	}
	return id, err
}

// Revoke chiude adesso un incarico su un'unità: resta nella storia, non vale più.
func Revoke(ctx context.Context, tx pgx.Tx, a engine.Actor, id, reason string) error {
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	q := assignmentssql.New(tx)
	cur, err := q.RevocableAssignment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if cur.Origin == "idp_rule" {
		return engine.InvalidCode("validation.assignment.idp_rule", "id", "un incarico dato da una regola dell'IdP non si revoca a mano")
	}
	if _, err := authority(ctx, tx, a, cur.RoleID, cur.UnitID); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if err := q.RevokeAssignment(ctx, assignmentssql.RevokeAssignmentParams{ID: id, MemberID: a.MemberID, Reason: reason}); err != nil {
		return err
	}
	return record(ctx, tx, a, "assignment.revoke", "role_assignment", id, &revokeAudit{UnitID: cur.UnitID, Reason: reason})
}

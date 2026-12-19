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
	"regia/internal/platform/audit"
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
	Origin       string     `json:"origin"`
	Reason       string     `json:"reason"`
	Active       bool       `json:"active"`
	CanRevoke    bool       `json:"can_revoke"`
	// ConfirmBy: l'incarico manuale di chi ha cambiato unità decade a questa data se nessuno lo conferma.
	ConfirmBy  *string `json:"confirm_by"`
	CanConfirm bool    `json:"can_confirm"`
}

const adminPermsSQL = `array['*', 'tenant.admin', 'access.review', 'access.import']`

// authority dice se l'attore può assegnare o revocare un incarico con quel ruolo su quell'unità, e
// con quale origine: «manual» per chi amministra, «manager» per il responsabile dell'unità.
func authority(ctx context.Context, tx pgx.Tx, a engine.Actor, roleID, unitID string) (string, error) {
	var delegable, adminRole, unitScope, managed bool
	err := tx.QueryRow(ctx, `select r.delegable, r.permissions && `+adminPermsSQL+`, 'unit' = any(r.scopes),
		$2::uuid in (select managed_org_units($3::uuid))
		from roles r where r.id = $1`, roleID, unitID, sqlval.Nullable(a.MemberID)).Scan(&delegable, &adminRole, &unitScope, &managed)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidCode("validation.assignment.role", "role_id", "ruolo inesistente")
	}
	if err != nil {
		return "", err
	}
	if adminRole || !unitScope {
		return "", engine.InvalidCode("validation.assignment.unit_scope", "role_id", "questo ruolo non si assegna su un'unità")
	}
	if engine.ActsAsAdmin(a) {
		return "manual", nil
	}
	if managed && delegable {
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
	warnings, override, err := enforce(ctx, tx, a, unitID, in)
	if err != nil {
		return "", nil, err
	}
	id, err := insertAssignment(ctx, tx, a, unitID, in, origin, reason)
	if err != nil {
		return "", nil, err
	}
	payload := map[string]any{"unit_id": unitID, "role_id": in.RoleID,
		"member_id": in.MemberID, "group_id": in.GroupID, "holder_unit_id": in.HolderUnitID, "origin": origin, "reason": reason}
	if len(warnings) > 0 {
		payload["separation_warnings"] = warnings
	}
	if override != "" {
		payload["separation_override"] = override
	}
	return id, warnings, record(ctx, tx, a, "assignment.create", id, payload)
}

func insertAssignment(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID string, in Input, origin, reason string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `insert into role_assignments (tenant_id, role_id, unit_id, include_sub, member_id, group_id,
		holder_unit_id, holder_include_sub, valid_from, expires_at, origin, reason, granted_by)
		select app_tenant(), $1, u.id, not $2, $3, $4, $5, $6, coalesce($7::text::date::timestamptz, now()),
		($8::text::date + 1)::timestamptz, $9, $10, $11
		from org_units u where u.id = $12 and not u.archived
		and ($3::uuid is null or exists (select from members m where m.id = $3 and m.status = 'active' and m.member_type <> 'supplier'))
		returning id::text`,
		in.RoleID, in.OnlyThisUnit, sqlval.Nullable(in.MemberID), sqlval.Nullable(in.GroupID), sqlval.Nullable(in.HolderUnitID),
		in.HolderIncludeSub, sqlval.Nullable(in.From), sqlval.Nullable(in.Until), origin, reason, sqlval.Nullable(a.MemberID), unitID).Scan(&id)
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
	var roleID, unitID, origin string
	err := tx.QueryRow(ctx, `select role_id::text, unit_id::text, origin from role_assignments where id = $1 and unit_id is not null
		and (expires_at is null or expires_at > now()) for update`, id).Scan(&roleID, &unitID, &origin)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if origin == "idp_rule" {
		return engine.InvalidCode("validation.assignment.idp_rule", "id", "un incarico dato da una regola dell'IdP non si revoca a mano")
	}
	if _, err := authority(ctx, tx, a, roleID, unitID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
		revoked_by = nullif($2, '')::uuid, revoke_reason = nullif($3, '') where id = $1`, id, a.MemberID, strings.TrimSpace(reason)); err != nil {
		return err
	}
	return record(ctx, tx, a, "assignment.revoke", id, map[string]any{"unit_id": unitID, "reason": strings.TrimSpace(reason)})
}

func record(ctx context.Context, tx pgx.Tx, a engine.Actor, action, id string, payload map[string]any) error {
	if engine.ActsAsAdmin(a) {
		if r := engine.ByAdminReasonOf(ctx); r != "" {
			payload["by_admin_reason"] = r
		}
	}
	return audit.Append(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP,
		Action: action, EntityType: "role_assignment", EntityID: id, Payload: payload})
}

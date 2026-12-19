// Package emergency è l'accesso d'emergenza: chi ha un ruolo marcato «può chiedere accesso d'emergenza» si
// eleva da sé su un'unità o su un oggetto, con un motivo, per poche ore. Il responsabile dell'unità e chi
// amministra sono avvisati subito; l'accesso resta «da riesaminare» finché uno di loro non lo chiude con un
// esito e una nota.
//
// Non è l'amministratore d'ufficio: l'ambito è uno solo, la durata al più quattro ore, e il ruolo non può
// avere permessi d'amministrazione o di configurazione (rbac.EmergencyEligible). È spento di default:
// l'organizzazione lo accende (tenant_emergency).
package emergency

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// MaxHours è la durata massima di un accesso d'emergenza.
const MaxHours = 4

func invalid(code, field, msg string) error { return engine.InvalidCode(code, field, "%s", msg) }

func appendAudit(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entity, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP,
		Action: action, EntityType: entity, EntityID: id, Payload: payload})
}

// Enabled dice se l'organizzazione ha acceso l'accesso d'emergenza.
func Enabled(ctx context.Context, tx pgx.Tx) (bool, error) {
	var on bool
	err := tx.QueryRow(ctx, `select enabled from tenant_emergency`).Scan(&on)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return on, err
}

// SetEnabled accende o spegne l'accesso d'emergenza (solo chi amministra: lo garantisce il percorso).
func SetEnabled(ctx context.Context, tx pgx.Tx, a engine.Actor, on bool) error {
	if !engine.ActsAsAdmin(a) {
		return engine.ErrForbidden
	}
	before, err := Enabled(ctx, tx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into tenant_emergency (tenant_id, enabled, updated_at, updated_by) values (app_tenant(), $1, now(), $2)
		on conflict (tenant_id) do update set enabled = excluded.enabled, updated_at = now(), updated_by = excluded.updated_by`,
		on, sqlval.Nullable(a.MemberID)); err != nil {
		return err
	}
	return appendAudit(ctx, tx, a, "emergency.settings", "tenant", a.MemberID, map[string]any{"enabled": on, "from": before})
}

// SetRoleMark marca o smarca un ruolo come «può chiedere accesso d'emergenza». Solo i ruoli senza permessi
// d'amministrazione o di configurazione si possono marcare: lo si verifica qui, non nell'interfaccia.
func SetRoleMark(ctx context.Context, tx pgx.Tx, a engine.Actor, roleID string, on bool) error {
	if !engine.ActsAsAdmin(a) {
		return engine.ErrForbidden
	}
	if !engine.IsUUID(roleID) {
		return engine.ErrNotFound
	}
	var perms []string
	var scopes []string
	if err := tx.QueryRow(ctx, `select permissions, scopes from roles where id = $1 for update`, roleID).Scan(&perms, &scopes); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return engine.ErrNotFound
		}
		return err
	}
	if on && !rbac.EmergencyEligible(perms) {
		return invalid("validation.emergency.role_admin", "emergency", "un ruolo con permessi d'amministrazione o di configurazione non può dare l'accesso d'emergenza")
	}
	if on && !hasScope(scopes, "unit", "object") {
		return invalid("validation.emergency.role_scope", "emergency", "il ruolo deve potersi dare su un'unità o su un oggetto")
	}
	if _, err := tx.Exec(ctx, `update roles set emergency = $2 where id = $1`, roleID, on); err != nil {
		return err
	}
	return appendAudit(ctx, tx, a, "role.emergency", "role", roleID, map[string]any{"emergency": on})
}

func hasScope(scopes []string, any ...string) bool {
	for _, s := range scopes {
		for _, w := range any {
			if s == w {
				return true
			}
		}
	}
	return false
}

// RoleRef è un ruolo che la persona può usare per chiedere l'accesso.
type RoleRef struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

// Me è ciò che serve alla persona per chiedere l'accesso: se è acceso, quali ruoli può usare, gli accessi in corso.
type Me struct {
	Enabled bool      `json:"enabled"`
	Roles   []RoleRef `json:"roles"`
	Active  []Access  `json:"active"`
	// Hours è la durata massima.
	Hours int `json:"hours"`
}

// heldEmergencyRoles sono i ruoli marcati che la persona ha già attivi (non quelli ottenuti in emergenza).
func heldEmergencyRoles(ctx context.Context, tx pgx.Tx, memberID string) ([]RoleRef, error) {
	rows, err := tx.Query(ctx, `select r.id::text, r.name, r.scopes from roles r
		where r.emergency and exists (select 1 from role_assignments ra where ra.role_id = r.id and ra.revoked_at is null
			and ra.origin <> 'emergency' and assignment_active(ra.valid_from, ra.expires_at)
			and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, $1::uuid))
		order by lower(r.name)`, memberID)
	if err != nil {
		return nil, err
	}
	out := []RoleRef{}
	var r RoleRef
	_, err = pgx.ForEachRow(rows, []any{&r.ID, &r.Name, &r.Scopes}, func() error { out = append(out, r); return nil })
	return out, err
}

// Mine dice alla persona se può chiedere l'accesso d'emergenza e con quali ruoli.
func Mine(ctx context.Context, tx pgx.Tx, a engine.Actor) (*Me, error) {
	on, err := Enabled(ctx, tx)
	if err != nil {
		return nil, err
	}
	me := &Me{Enabled: on, Roles: []RoleRef{}, Active: []Access{}, Hours: MaxHours}
	if !on || a.MemberID == "" {
		return me, nil
	}
	if me.Roles, err = heldEmergencyRoles(ctx, tx, a.MemberID); err != nil {
		return nil, err
	}
	all, err := List(ctx, tx, a, "mine")
	if err != nil {
		return nil, err
	}
	for _, x := range all {
		if x.Active {
			me.Active = append(me.Active, x)
		}
	}
	return me, nil
}

func clean(s string) string { return strings.TrimSpace(s) }

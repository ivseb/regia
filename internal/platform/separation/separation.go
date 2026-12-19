// Package separation applica la separazione statica dei compiti: due ruoli dichiarati incompatibili non
// stanno sulla stessa persona negli stessi ambiti. L'organizzazione sceglie se un incarico che crea
// l'incompatibilità si assegna con un avviso (di partenza) o si blocca.
package separation

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Modi dell'organizzazione.
const (
	ModeWarn  = "warn"
	ModeBlock = "block"
)

// Scope è l'ambito dell'incarico da assegnare: un'unità (con o senza sotto-unità), un oggetto o, con
// tutto vuoto, l'organizzazione.
type Scope struct {
	UnitID     string
	ElementID  string
	IncludeSub bool
}

// Holder è il titolare dell'incarico: una persona, un gruppo o un'unità.
type Holder struct{ MemberID, GroupID, UnitID string }

// Conflict è una persona che avrebbe due ruoli incompatibili.
type Conflict struct {
	MemberID    string `json:"member_id"`
	Member      string `json:"member"`
	RoleID      string `json:"role_id"`
	Role        string `json:"role"`
	OtherRoleID string `json:"other_role_id"`
	OtherRole   string `json:"other_role"`
}

// Warning è l'avviso come lo legge l'interfaccia: un codice e i valori del testo.
type Warning struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
}

// Warning descrive il conflitto con il nome dei due ruoli e della persona.
func (c Conflict) Warning() Warning {
	return Warning{Code: "incompatible_roles", Params: map[string]any{
		"member": c.Member, "member_id": c.MemberID, "role": c.Role, "other": c.OtherRole}}
}

// Warnings converte i conflitti negli avvisi dell'interfaccia.
func Warnings(cs []Conflict) []Warning {
	out := make([]Warning, len(cs))
	for i, c := range cs {
		out[i] = c.Warning()
	}
	return out
}

// Names dà i nomi dei due ruoli, ordinati e senza ripetizioni, per il testo dell'errore di blocco.
func Names(cs []Conflict) (roles, members string) {
	var r, m []string
	for _, c := range cs {
		for _, n := range []string{c.Role, c.OtherRole} {
			if !slices.Contains(r, n) {
				r = append(r, n)
			}
		}
		if !slices.Contains(m, c.Member) {
			m = append(m, c.Member)
		}
	}
	slices.Sort(r)
	slices.Sort(m)
	return strings.Join(r, ", "), strings.Join(m, ", ")
}

// Mode dice come si comporta l'organizzazione: avviso se non ha scelto.
func Mode(ctx context.Context, tx pgx.Tx) (string, error) {
	var m string
	err := tx.QueryRow(ctx, `select mode from separation_settings`).Scan(&m)
	if errors.Is(err, pgx.ErrNoRows) {
		return ModeWarn, nil
	}
	return m, err
}

// SetMode salva il comportamento dell'organizzazione e lo registra.
func SetMode(ctx context.Context, tx pgx.Tx, ev audit.Event, mode string) error {
	if mode != ModeWarn && mode != ModeBlock {
		return errors.New("separation: modo sconosciuto")
	}
	if _, err := tx.Exec(ctx, `insert into separation_settings (tenant_id, mode, updated_by, updated_at)
		values (app_tenant(), $1, $2, now()) on conflict (tenant_id) do update set mode = excluded.mode,
		updated_by = excluded.updated_by, updated_at = now()`, mode, sqlval.Nullable(ev.ActorMemberID)); err != nil {
		return err
	}
	ev.Action, ev.EntityType = "role.separation_mode", "tenant"
	ev.Payload = map[string]any{"mode": mode}
	return audit.Append(ctx, tx, ev)
}

// Check cerca le persone che, con l'incarico nuovo, avrebbero due ruoli incompatibili in ambiti che si
// sovrappongono. Guarda gli incarichi attivi, anche quelli che la persona ha tramite un gruppo o
// un'unità, e per un gruppo o un'unità titolare ogni suo membro attivo.
func Check(ctx context.Context, tx pgx.Tx, roleID string, h Holder, sc Scope) ([]Conflict, error) {
	rows, err := tx.Query(ctx, `
		with who as (
		  select m.id, m.display_name from members m where m.status = 'active' and (
		    m.id = $2::uuid
		    or m.id in (select group_effective_members($3::uuid))
		    or m.id in (select um.member_id from unit_members um where um.unit_id = $4::uuid
		        and (um.valid_to is null or um.valid_to >= current_date)))
		)
		select distinct w.id::text, w.display_name, r1.id::text, r1.name, r2.id::text, r2.name
		from who w
		join roles r1 on r1.id = $1::uuid
		join role_assignments ra on assignment_active(ra.valid_from, ra.expires_at)
		  and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, w.id)
		join role_incompatibilities ri on (ri.role_a = r1.id and ri.role_b = ra.role_id) or (ri.role_b = r1.id and ri.role_a = ra.role_id)
		join roles r2 on r2.id = ra.role_id
		where assignment_scopes_overlap(ra.unit_id, ra.include_sub, ra.element_id, $5::uuid, $6::boolean, $7::uuid)
		order by 2, 6`,
		roleID, sqlval.Nullable(h.MemberID), sqlval.Nullable(h.GroupID), sqlval.Nullable(h.UnitID),
		sqlval.Nullable(sc.UnitID), sc.IncludeSub, sqlval.Nullable(sc.ElementID))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Conflict])
}

// IncompatibleWith dà i ruoli dichiarati incompatibili con quello indicato.
func IncompatibleWith(ctx context.Context, tx pgx.Tx, roleID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select case when role_a = $1::uuid then role_b else role_a end::text
		from role_incompatibilities where role_a = $1::uuid or role_b = $1::uuid order by 1`, roleID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if out == nil {
		out = []string{}
	}
	return out, err
}

// SetIncompatible sostituisce l'elenco dei ruoli incompatibili con quello indicato e lo registra.
func SetIncompatible(ctx context.Context, tx pgx.Tx, ev audit.Event, roleID string, others []string) error {
	others = slices.DeleteFunc(slices.Compact(slices.Sorted(slices.Values(others))), func(o string) bool { return o == roleID })
	before, err := IncompatibleWith(ctx, tx, roleID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from role_incompatibilities where role_a = $1::uuid or role_b = $1::uuid`, roleID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into role_incompatibilities (tenant_id, role_a, role_b, created_by)
		select app_tenant(), least(r.id, $1::uuid), greatest(r.id, $1::uuid), $3 from roles r where r.id = any($2::uuid[])`,
		roleID, others, sqlval.Nullable(ev.ActorMemberID)); err != nil {
		return err
	}
	ev.Action, ev.EntityType, ev.EntityID = "role.incompatibility", "role", roleID
	ev.Payload = map[string]any{"before": before, "after": others}
	return audit.Append(ctx, tx, ev)
}

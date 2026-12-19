package emergency

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// RequestInput è la richiesta di accesso d'emergenza: un ruolo, un solo bersaglio (unità oppure oggetto per
// chiave), il motivo e le ore.
type RequestInput struct {
	RoleID  string `json:"role_id"`
	UnitID  string `json:"unit_id"`
	Element string `json:"element"`
	Reason  string `json:"reason"`
	Hours   int    `json:"hours"`
}

// target è il bersaglio risolto: dove vale l'incarico e chi risponde dell'unità.
type target struct {
	unitID, elementID, ownerUnit *string
	label                        string
}

type roleInfo struct {
	name   string
	perms  []string
	scopes []string
	flag   bool
}

func (in *RequestInput) check() error {
	in.Reason = clean(in.Reason)
	if in.Reason == "" || len([]rune(in.Reason)) > 1000 {
		return invalid("validation.emergency.reason", "reason", "scrivi il motivo (al massimo 1000 caratteri)")
	}
	if in.Hours < 1 || in.Hours > MaxHours {
		return &engine.ValidationError{Code: "validation.emergency.hours", Field: "hours", Msg: fmt.Sprintf("scegli da 1 a %d ore", MaxHours),
			Params: map[string]any{"max": MaxHours}}
	}
	if (clean(in.UnitID) == "") == (clean(in.Element) == "") {
		return invalid("validation.emergency.target", "unit_id", "indica un'unità oppure un oggetto")
	}
	if !engine.IsUUID(in.RoleID) {
		return invalid("validation.emergency.role", "role_id", "scegli un ruolo")
	}
	return nil
}

// lookupRole verifica che il ruolo sia marcato, ancora ammissibile e già tenuto dalla persona.
func lookupRole(ctx context.Context, tx pgx.Tx, memberID, roleID string) (*roleInfo, error) {
	r := &roleInfo{}
	err := tx.QueryRow(ctx, `select name, permissions, scopes, emergency from roles where id = $1`, roleID).Scan(&r.name, &r.perms, &r.scopes, &r.flag)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!r.flag || !rbac.EmergencyEligible(r.perms))) {
		return nil, invalid("validation.emergency.role", "role_id", "questo ruolo non dà l'accesso d'emergenza")
	}
	if err != nil {
		return nil, err
	}
	held, err := heldEmergencyRoles(ctx, tx, memberID)
	if err != nil {
		return nil, err
	}
	for _, h := range held {
		if h.ID == roleID {
			return r, nil
		}
	}
	return nil, invalid("validation.emergency.role", "role_id", "non hai questo ruolo")
}

// resolveTarget trova l'unità o l'oggetto. L'oggetto si cerca per chiave anche se è fuori dal perimetro di chi
// chiede (è il motivo dell'emergenza): si leggono solo chiave, titolo e unità responsabile, e mai gli oggetti
// riservati.
func resolveTarget(ctx context.Context, tx pgx.Tx, r *roleInfo, in RequestInput) (*target, error) {
	t := &target{}
	if id := clean(in.UnitID); id != "" {
		if !hasScope(r.scopes, "unit") || !engine.IsUUID(id) {
			return nil, invalid("validation.emergency.role_scope", "unit_id", "il ruolo non si dà su un'unità")
		}
		err := tx.QueryRow(ctx, `select id::text, id::text, name from org_units where id = $1 and not archived`, id).Scan(&t.unitID, &t.ownerUnit, &t.label)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalid("validation.emergency.target", "unit_id", "unità inesistente")
		}
		return t, err
	}
	if !hasScope(r.scopes, "object") {
		return nil, invalid("validation.emergency.role_scope", "element", "il ruolo non si dà su un oggetto")
	}
	var prev string
	if err := tx.QueryRow(ctx, `select coalesce(current_setting('app.viewer', true), '')`).Scan(&prev); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `select set_config('app.viewer', '', true)`); err != nil {
		return nil, err
	}
	var ref string
	err := tx.QueryRow(ctx, `select e.id::text, e.unit_id::text, e.ref || ' ' || e.title from elements e
		where e.deleted_at is null and e.confidential_root_id is null and (e.id::text = $1 or e.id = element_ref_id($1))`,
		strings.ToUpper(clean(in.Element))).Scan(&t.elementID, &t.ownerUnit, &ref)
	t.label = ref
	if _, e2 := tx.Exec(ctx, `select set_config('app.viewer', $1, true)`, prev); e2 != nil {
		return nil, e2
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, invalid("validation.emergency.target", "element", "oggetto inesistente")
	}
	return t, err
}

// Request crea l'incarico d'emergenza: scade da solo, si chiede una volta per bersaglio, avvisa il responsabile
// e chi amministra, e resta da riesaminare.
func Request(ctx context.Context, tx pgx.Tx, a engine.Actor, in RequestInput) (*Access, error) {
	on, err := Enabled(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, invalid("validation.emergency.disabled", "", "l'accesso d'emergenza non è attivo in questa organizzazione")
	}
	if a.MemberID == "" {
		return nil, engine.ErrForbidden
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	role, err := lookupRole(ctx, tx, a.MemberID, in.RoleID)
	if err != nil {
		return nil, err
	}
	t, err := resolveTarget(ctx, tx, role, in)
	if err != nil {
		return nil, err
	}
	if err := ensureFree(ctx, tx, a.MemberID, t); err != nil {
		return nil, err
	}
	id, ends, err := insertAccess(ctx, tx, a, in, t)
	if err != nil {
		return nil, err
	}
	if err := appendAudit(ctx, tx, a, "emergency.request", "emergency_access", id, map[string]any{"role": in.RoleID, "unit_id": t.unitID,
		"element_id": t.elementID, "hours": in.Hours, "reason": in.Reason, "ends_at": ends}); err != nil {
		return nil, err
	}
	if err := notifyRequest(ctx, tx, a, t, in.Hours, id, ends); err != nil {
		return nil, err
	}
	return One(ctx, tx, a, id)
}

// ensureFree: una persona ha un solo accesso d'emergenza attivo per bersaglio. Gli incarichi d'emergenza già scaduti
// sullo stesso oggetto si chiudono, perché l'incarico su un oggetto è unico per ruolo e persona finché non è chiuso.
func ensureFree(ctx context.Context, tx pgx.Tx, memberID string, t *target) error {
	var busy bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from emergency_accesses x
		left join role_assignments ra on ra.tenant_id = x.tenant_id and ra.id = x.assignment_id
		where x.member_id = $1 and x.ends_at > now() and ra.revoked_at is null
		and x.unit_id is not distinct from $2::uuid and x.element_id is not distinct from $3::uuid)`,
		memberID, t.unitID, t.elementID).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return invalid("validation.emergency.already_active", "unit_id", "hai già un accesso d'emergenza attivo qui")
	}
	_, err := tx.Exec(ctx, `update role_assignments set revoked_at = expires_at where origin = 'emergency' and member_id = $1
		and revoked_at is null and expires_at <= now() and element_id is not null`, memberID)
	return err
}

func insertAccess(ctx context.Context, tx pgx.Tx, a engine.Actor, in RequestInput, t *target) (string, time.Time, error) {
	var asg string
	var ends time.Time
	if err := tx.QueryRow(ctx, `insert into role_assignments (tenant_id, role_id, member_id, unit_id, element_id, include_sub, valid_from,
		expires_at, origin, reason, granted_by)
		values (app_tenant(), $1, $2, $3, $4, true, now(), now() + make_interval(hours => $5), 'emergency', left($6, 500), $2)
		returning id::text, expires_at`, in.RoleID, a.MemberID, t.unitID, t.elementID, in.Hours, in.Reason).Scan(&asg, &ends); err != nil {
		return "", ends, err
	}
	var id string
	err := tx.QueryRow(ctx, `insert into emergency_accesses (tenant_id, member_id, role_id, assignment_id, unit_id, element_id, owner_unit_id,
		target_label, reason, ends_at) values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9) returning id::text`,
		a.MemberID, in.RoleID, asg, t.unitID, t.elementID, t.ownerUnit, t.label, in.Reason, ends).Scan(&id)
	return id, ends, err
}

// notifyRequest avvisa subito chi risponde dell'unità e chi amministra (non chi ha chiesto).
func notifyRequest(ctx context.Context, tx pgx.Tx, a engine.Actor, t *target, hours int, id string, ends time.Time) error {
	rows, err := tx.Query(ctx, `select distinct m::text from (
			select unnest(unit_manager_chain($1::uuid)) m
			union all select m.id from members m where m.status = 'active' and org_holds(m.id, 'tenant.admin')
		) x where m::text <> $2`, sqlval.Nullable(sqlval.Deref(t.ownerUnit)), a.MemberID)
	if err != nil {
		return err
	}
	to, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var name string
	if err := tx.QueryRow(ctx, `select display_name from members where id = $1`, a.MemberID).Scan(&name); err != nil {
		return err
	}
	_, err = notify.EmitDirect(ctx, tx, notify.KindAccess, to, map[string]any{"event": "emergency_access", "member": name, "target": t.label,
		"hours": hours, "until": ends.UTC().Format(time.RFC3339), "access_id": id})
	return err
}

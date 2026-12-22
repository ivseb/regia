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
	"regia/internal/modules/emergency/internal/emergencysql"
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
	row, err := emergencysql.New(tx).RoleInfo(ctx, roleID)
	r := &roleInfo{name: row.Name, perms: row.Permissions, scopes: row.Scopes, flag: row.Emergency}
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
		unit, err := emergencysql.New(tx).UnitTarget(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalid("validation.emergency.target", "unit_id", "unità inesistente")
		}
		t.unitID, t.ownerUnit, t.label = &unit.ID, &unit.ID, unit.Name
		return t, err
	}
	if !hasScope(r.scopes, "object") {
		return nil, invalid("validation.emergency.role_scope", "element", "il ruolo non si dà su un oggetto")
	}
	q := emergencysql.New(tx)
	prev, err := q.CurrentViewer(ctx)
	if err != nil {
		return nil, err
	}
	if err := q.SetViewer(ctx, ""); err != nil {
		return nil, err
	}
	el, err := q.ElementTarget(ctx, strings.ToUpper(clean(in.Element)))
	t.elementID, t.ownerUnit, t.label = &el.ID, el.UnitID, el.Label
	if e2 := q.SetViewer(ctx, prev); e2 != nil {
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
	if err := appendAudit(ctx, tx, a, "emergency.request", "emergency_access", id, requestAudit{Role: in.RoleID, UnitID: t.unitID,
		ElementID: t.elementID, Hours: in.Hours, Reason: in.Reason, EndsAt: ends}); err != nil {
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
	busy, err := emergencysql.New(tx).AccessBusy(ctx, emergencysql.AccessBusyParams{MemberID: memberID, UnitID: t.unitID, ElementID: t.elementID})
	if err != nil {
		return err
	}
	if busy {
		return invalid("validation.emergency.already_active", "unit_id", "hai già un accesso d'emergenza attivo qui")
	}
	return emergencysql.New(tx).RevokeExpiredEmergencyAssignments(ctx, &memberID)
}

func insertAccess(ctx context.Context, tx pgx.Tx, a engine.Actor, in RequestInput, t *target) (string, time.Time, error) {
	q := emergencysql.New(tx)
	asg, err := q.InsertEmergencyAssignment(ctx, emergencysql.InsertEmergencyAssignmentParams{RoleID: in.RoleID, MemberID: &a.MemberID,
		UnitID: t.unitID, ElementID: t.elementID, Hours: int32(in.Hours), Reason: in.Reason})
	if err != nil {
		return "", time.Time{}, err
	}
	id, err := q.InsertEmergencyAccess(ctx, emergencysql.InsertEmergencyAccessParams{MemberID: a.MemberID, RoleID: in.RoleID, AssignmentID: &asg.ID,
		UnitID: t.unitID, ElementID: t.elementID, OwnerUnitID: t.ownerUnit, TargetLabel: t.label, Reason: in.Reason, EndsAt: *asg.ExpiresAt})
	return id, *asg.ExpiresAt, err
}

// notifyRequest avvisa subito chi risponde dell'unità e chi amministra (non chi ha chiesto).
func notifyRequest(ctx context.Context, tx pgx.Tx, a engine.Actor, t *target, hours int, id string, ends time.Time) error {
	q := emergencysql.New(tx)
	to, err := q.RequestRecipients(ctx, emergencysql.RequestRecipientsParams{OwnerUnit: sqlval.OptionalString(sqlval.Deref(t.ownerUnit)), MemberID: a.MemberID})
	if err != nil {
		return err
	}
	name, err := q.MemberName(ctx, a.MemberID)
	if err != nil {
		return err
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindAccess, to, requestNotice{Event: "emergency_access", Member: name, Target: t.label,
		Hours: hours, Until: ends.UTC().Format(time.RFC3339), AccessID: id})
	return err
}

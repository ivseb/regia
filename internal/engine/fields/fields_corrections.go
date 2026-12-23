package fields

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/engine/notify"
	"regia/internal/engine/visibility"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Correggere un dato bloccato da una fase.
//
// Un dato che ha pesato sulla decisione (una stima) si cambia tornando indietro, e si riapprova. Un errore
// di registrazione (l'unità sbagliata) no: far ripassare tutto dall'approvazione costa più dell'errore.
// Quale dei due vale lo sceglie chi configura, dato per dato, con i ruoli sull'elemento che possono farlo.
// La correzione sul posto non è una modifica qualsiasi: vuole il motivo, scrive valore di prima e di dopo e
// avvisa chi aveva approvato. Chi amministra l'organizzazione corregge sempre, alle stesse condizioni.

// lockCorrections: i dati del tipo che si correggono sul posto, con i ruoli sull'elemento che possono farlo.
func lockCorrections(ctx context.Context, tx pgx.Tx, typeID string) (map[string][]string, error) {
	rows, err := fieldsql.New(tx).TypeLockCorrections(ctx, typeID)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, r := range rows {
		out[r.DataKey] = r.Roles
	}
	return out, nil
}

// roleNames traduce le chiavi dei ruoli nei loro nomi.
func roleNames(ctx context.Context, tx pgx.Tx, keys []string) ([]string, error) {
	rows, err := fieldsql.New(tx).ElementRoleNames(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Name)
	}
	return out, nil
}

// LocksFor completa i blocchi con ciò che chi guarda può farne: correggerli sul posto, d'ufficio, o a chi chiederlo.
func (s *Service) LocksFor(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, locks ...*FieldLock) error {
	if len(locks) == 0 {
		return nil
	}
	corr, err := lockCorrections(ctx, tx, el.TypeID)
	if err != nil {
		return err
	}
	for _, l := range locks {
		if l.Requester {
			continue
		}
		if roles := corr[l.Key]; len(roles) > 0 {
			if l.Correctable, err = holdsRole(ctx, tx, actor, el, roles); err != nil {
				return err
			}
			if l.CorrectBy, err = roleNames(ctx, tx, roles); err != nil {
				return err
			}
		}
		l.ByAdmin = !l.Correctable && config.ActsAsAdmin(actor)
	}
	return nil
}

// holdsRole: chi agisce ha uno dei ruoli sull'elemento, o lo ha sull'unità o sull'organizzazione quando
// sull'elemento non c'è nessuno.
func holdsRole(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, roles []string) (bool, error) {
	if ok, err := visibility.HasRole(ctx, tx, el.ID, actor.MemberID, roles); err != nil || ok || actor.MemberID == "" {
		return ok, err
	}
	ids, _, err := config.RoleHolders(ctx, tx, el.ID, roles)
	return slices.Contains(ids, actor.MemberID), err
}

// Correction è un dato bloccato che si sta cambiando, con il valore di prima e quello di dopo.
type Correction struct {
	FieldLock
	// Kind dice come si legge il valore: money, date, bool, driver… o il tipo del campo personalizzato.
	Kind          string
	Before, After any
	// Label dà il nome di un valore che da solo non dice nulla, come l'identificatore di un'unità.
	BeforeLabel, AfterLabel string
	// Effect è ciò che la correzione muove altrove, da dire prima di confermarla.
	Effect *CorrectionEffect
}

// CorrectionEffect è un effetto della correzione: la chiave del testo e i nomi che servono a scriverlo.
type CorrectionEffect struct {
	Key   string   `json:"key"`
	Names []string `json:"names,omitempty"`
}

// CorrectionValue è un valore nella storia, nel registro e nel dialogo che chiede il motivo.
type CorrectionValue struct {
	Value any    `json:"value"`
	Label string `json:"label,omitempty"`
}

// correctionPayload è la correzione nella storia e nel registro.
type correctionPayload struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Field  bool   `json:"field,omitempty"`
	Phase  string `json:"phase"`
	Reason string `json:"reason"`
	Kind   string `json:"kind"`
	CorrectionValue
}

// correctionAudit è la correzione nel registro.
type correctionAudit struct {
	correctionPayload
	Before CorrectionValue `json:"before"`
}

// correctionChange è una riga del dialogo che chiede il motivo.
type correctionChange struct {
	Key    string            `json:"key"`
	Name   string            `json:"name"`
	Kind   string            `json:"kind"`
	From   CorrectionValue   `json:"from"`
	To     CorrectionValue   `json:"to"`
	Effect *CorrectionEffect `json:"effect,omitempty"`
}

// PassLocks decide se chi agisce può cambiare i dati bloccati indicati. Uno solo che non può correggere
// ferma tutta la modifica. readOnly: un controllo preventivo, che non chiede il motivo e non scrive.
func (s *Service) PassLocks(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, changes []Correction, readOnly bool) error {
	if len(changes) == 0 {
		return nil
	}
	locks := make([]*FieldLock, len(changes))
	for i := range changes {
		locks[i] = &changes[i].FieldLock
	}
	if err := s.LocksFor(ctx, tx, actor, el, locks...); err != nil {
		return err
	}
	for _, l := range locks {
		if !l.Correctable && !l.ByAdmin {
			return LockError(el, *l)
		}
	}
	if readOnly {
		return nil
	}
	people, err := s.toldOf(ctx, tx, actor, el, locks)
	if err != nil {
		return err
	}
	reason := config.ByAdminReasonOf(ctx)
	if reason == "" {
		return reasonError(el, changes, people)
	}
	for _, c := range changes {
		if err := recordCorrection(ctx, tx, actor, el, c, reason); err != nil {
			return err
		}
	}
	return tellCorrection(ctx, tx, actor, el, changes, people, reason)
}

// toldOf: chi aveva approvato l'elemento e chi il dato riguarda, tolto chi agisce.
func (s *Service) toldOf(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, locks []*FieldLock) ([]fieldsql.CorrectionAudienceRow, error) {
	perms := []string{}
	for _, l := range locks {
		if ld, ok := lockableData(el.TypeKey, l.Key); ok && !l.Field {
			perms = append(perms, ld.Told...)
		}
	}
	people, err := fieldsql.New(tx).CorrectionAudience(ctx, fieldsql.CorrectionAudienceParams{ElementID: el.ID, Permissions: perms})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(people, func(p fieldsql.CorrectionAudienceRow) bool { return p.ID == actor.MemberID }), nil
}

// reasonError chiede il motivo dicendo che cosa si corregge e chi lo saprà.
func reasonError(el *core.Element, changes []Correction, people []fieldsql.CorrectionAudienceRow) error {
	rows := make([]correctionChange, len(changes))
	names := make([]string, len(changes))
	for i, c := range changes {
		rows[i], names[i] = correctionChange{Key: c.Key, Name: c.Name, Kind: c.Kind,
			From: CorrectionValue{c.Before, c.BeforeLabel}, To: CorrectionValue{c.After, c.AfterLabel}, Effect: c.Effect}, "«"+c.Name+"»"
	}
	told := make([]string, len(people))
	for i, p := range people {
		told[i] = p.DisplayName
	}
	return core.InvalidParams("validation.correction_reason", "reason",
		map[string]any{"key": el.Key, "phase": changes[0].Phase, "changes": rows, "told": told, "field": strings.Join(names, ", ")},
		"%s è in «%s» e %s è bloccato: per correggerlo scrivi il motivo, che resta nella storia", el.Key, changes[0].Phase, strings.Join(names, ", "))
}

// recordCorrection scrive la correzione nella storia e nel registro; quella d'ufficio va anche tra gli
// interventi dell'amministratore da riesaminare.
func recordCorrection(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, c Correction, reason string) error {
	now := correctionPayload{Key: c.Key, Name: c.Name, Field: c.Field, Phase: c.Phase, Reason: reason, Kind: c.Kind,
		CorrectionValue: CorrectionValue{c.After, c.AfterLabel}}
	was := CorrectionValue{c.Before, c.BeforeLabel}
	if c.ByAdmin {
		return config.RecordByAdmin(ctx, tx, actor, config.ByAdmin{Action: "field.locked." + c.Key, ElementID: el.ID, Reason: reason, NeedReason: true,
			Extra: map[string]any{"key": c.Key, "name": c.Name, "field": c.Field, "phase": c.Phase, "kind": c.Kind, "value": now.Value, "label": now.Label, "before": was}})
	}
	if err := config.AddActivity(ctx, tx, el.ID, actor.MemberID, "field", "correction", now, was); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "element.correct_field", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, correctionAudit{now, was})
}

// tellCorrection avvisa una volta sola, anche se i dati corretti insieme sono più d'uno.
func tellCorrection(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, changes []Correction, people []fieldsql.CorrectionAudienceRow, reason string) error {
	if len(people) == 0 {
		return nil
	}
	ids, names := make([]string, len(people)), make([]string, len(changes))
	for i, p := range people {
		ids[i] = p.ID
	}
	for i, c := range changes {
		names[i] = c.Name
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindCorrection, ElementID: el.ID, ActorID: actor.MemberID, Members: ids},
		notify.CorrectionNotice{Fields: strings.Join(names, ", "), Reason: reason})
	return err
}

// OnlyCorrections dice se la modifica tocca soltanto dati che chi agisce può correggere (changed: le chiavi
// che cambiano davvero). Vale anche dove il contenuto è fermo: una correzione non cambia ciò che è stato deciso.
func (s *Service) OnlyCorrections(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, changed int, locks []FieldLock) (bool, error) {
	if changed == 0 || changed != len(locks) {
		return false, nil
	}
	refs := make([]*FieldLock, len(locks))
	for i := range locks {
		refs[i] = &locks[i]
	}
	if err := s.LocksFor(ctx, tx, actor, el, refs...); err != nil {
		return false, err
	}
	return !slices.ContainsFunc(locks, func(l FieldLock) bool { return !l.Correctable }), nil
}

// SetCorrection sceglie che cosa si fa quando un dato bloccato è sbagliato: con dei ruoli si corregge sul
// posto, senza si torna indietro di fase.
func (s *Service) SetCorrection(ctx context.Context, tx pgx.Tx, actor core.Actor, typeKey, key string, roles []string) error {
	t, err := core.LoadType(ctx, tx, typeKey)
	if err != nil {
		return err
	}
	if ok, err := canConfigureLocks(ctx, tx, actor, t.ID); err != nil {
		return err
	} else if !ok {
		return core.ErrForbidden
	}
	q := fieldsql.New(tx)
	if err := correctable(ctx, q, t, key); err != nil {
		return err
	}
	roles = slices.Compact(slices.Sorted(slices.Values(roles)))
	if len(roles) == 0 {
		err = q.DeleteTypeLockCorrection(ctx, fieldsql.DeleteTypeLockCorrectionParams{TypeID: t.ID, DataKey: key})
	} else {
		var known []fieldsql.ElementRoleNamesRow
		if known, err = q.ElementRoleNames(ctx, roles); err != nil {
			return err
		}
		if len(known) != len(roles) {
			return core.NotFound("corrections", "role", "un ruolo indicato non esiste tra quelli sull'elemento")
		}
		err = q.UpsertTypeLockCorrection(ctx, fieldsql.UpsertTypeLockCorrectionParams{TypeID: t.ID, DataKey: key, Roles: roles,
			UpdatedBy: sqlval.OptionalString(actor.MemberID)})
	}
	if err != nil {
		return err
	}
	return AuditType(ctx, tx, actor, "field.lock_correction", t.ID, CorrectionAudit{Type: t.Key, Key: key, Roles: roles})
}

// correctable controlla che la chiave sia un campo del tipo o un dato bloccabile del suo modulo.
func correctable(ctx context.Context, q *fieldsql.Queries, t *core.TypeInfo, key string) error {
	if ld, ok := lockableData(t.Key, key); ok && !ld.Requester {
		return nil
	}
	if _, err := q.TypeFieldByKey(ctx, fieldsql.TypeFieldByKeyParams{TypeID: t.ID, Key: key}); err != nil {
		return core.NotFound("corrections", "field", "campo inesistente per questo tipo")
	}
	return nil
}

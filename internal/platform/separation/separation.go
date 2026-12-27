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
	"regia/internal/platform/separation/internal/separationsql"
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

// Holder è il titolare dell'incarico: una persona, un gruppo o un'unità (IncludeSub: con le sue sotto-unità).
type Holder struct {
	MemberID, GroupID, UnitID string
	IncludeSub                bool
}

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
	m, err := separationsql.New(tx).Mode(ctx)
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
	if err := separationsql.New(tx).UpsertMode(ctx, separationsql.UpsertModeParams{Mode: mode, UpdatedBy: sqlval.OptionalString(ev.ActorMemberID)}); err != nil {
		return err
	}
	ev.Action, ev.EntityType = "role.separation_mode", "tenant"
	ev.Payload = map[string]any{"mode": mode}
	return audit.Append(ctx, tx, ev)
}

// OpenerMaySign dice se l'organizzazione permette a chi apre una richiesta di esserne lo sponsor e di approvarla: di
// partenza no.
func OpenerMaySign(ctx context.Context, tx pgx.Tx) (bool, error) {
	allowed, err := separationsql.New(tx).OpenerMaySign(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return allowed, err
}

// SetOpenerMaySign salva la scelta dell'organizzazione e la registra.
func SetOpenerMaySign(ctx context.Context, tx pgx.Tx, ev audit.Event, allowed bool) error {
	if err := separationsql.New(tx).UpsertOpenerMaySign(ctx, separationsql.UpsertOpenerMaySignParams{Allowed: allowed,
		UpdatedBy: sqlval.OptionalString(ev.ActorMemberID)}); err != nil {
		return err
	}
	ev.Action, ev.EntityType = "role.opener_may_sign", "tenant"
	return audit.AppendPayload(ctx, tx, ev, openerPayload{Allowed: allowed})
}

// openerPayload è la voce del registro della scelta.
type openerPayload struct {
	Allowed bool `json:"allowed"`
}

// Check cerca le persone che, con l'incarico nuovo, avrebbero due ruoli incompatibili in ambiti che si
// sovrappongono. Guarda gli incarichi attivi, anche quelli che la persona ha tramite un gruppo o
// un'unità, e per un gruppo o un'unità titolare ogni suo membro attivo.
func Check(ctx context.Context, tx pgx.Tx, roleID string, h Holder, sc Scope) ([]Conflict, error) {
	rows, err := separationsql.New(tx).Conflicts(ctx, separationsql.ConflictsParams{RoleID: roleID,
		MemberID: sqlval.OptionalString(h.MemberID), GroupID: sqlval.OptionalString(h.GroupID), UnitID: sqlval.OptionalString(h.UnitID), HolderIncludeSub: h.IncludeSub,
		ScopeUnitID: sqlval.OptionalString(sc.UnitID), IncludeSub: sc.IncludeSub, ScopeElementID: sqlval.OptionalString(sc.ElementID)})
	if err != nil {
		return nil, err
	}
	out := make([]Conflict, len(rows))
	for i, r := range rows {
		out[i] = Conflict{MemberID: r.MemberID, Member: r.DisplayName, RoleID: r.RoleID, Role: r.RoleName,
			OtherRoleID: r.OtherRoleID, OtherRole: r.OtherRoleName}
	}
	return out, nil
}

// IncompatibleWith dà i ruoli dichiarati incompatibili con quello indicato.
func IncompatibleWith(ctx context.Context, tx pgx.Tx, roleID string) ([]string, error) {
	out, err := separationsql.New(tx).IncompatibleWith(ctx, roleID)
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
	q := separationsql.New(tx)
	if err := q.DeleteIncompatibilities(ctx, roleID); err != nil {
		return err
	}
	if err := q.InsertIncompatibilities(ctx, separationsql.InsertIncompatibilitiesParams{RoleID: roleID, Others: others,
		CreatedBy: sqlval.OptionalString(ev.ActorMemberID)}); err != nil {
		return err
	}
	ev.Action, ev.EntityType, ev.EntityID = "role.incompatibility", "role", roleID
	ev.Payload = map[string]any{"before": before, "after": others}
	return audit.Append(ctx, tx, ev)
}

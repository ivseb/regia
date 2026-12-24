package assignments

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/separation"
)

// Separazione dei compiti sugli incarichi di unità: due ruoli incompatibili sulla stessa persona, in
// ambiti che si sovrappongono, danno un avviso o, se l'organizzazione lo chiede, un blocco. Chi
// amministra passa dal blocco solo d'ufficio, con la motivazione (X-Regia-Reason): resta nel registro.

// Check è l'esito dell'anteprima: gli avvisi e se, con la regola dell'organizzazione, l'incarico si
// bloccherebbe per chi lo sta assegnando.
type Check struct {
	Warnings []separation.Warning `json:"warnings"`
	Blocked  bool                 `json:"blocked"`
	// CanOverride: chi guarda amministra l'organizzazione e può passare d'ufficio.
	CanOverride bool   `json:"can_override"`
	Mode        string `json:"mode"`
	Impact      Impact `json:"impact"`
}

func conflictsFor(ctx context.Context, tx pgx.Tx, unitID string, in Input) ([]separation.Conflict, error) {
	return separation.Check(ctx, tx, in.RoleID,
		separation.Holder{MemberID: in.MemberID, GroupID: in.GroupID, UnitID: in.HolderUnitID, IncludeSub: in.HolderIncludeSub},
		separation.Scope{UnitID: unitID, IncludeSub: !in.OnlyThisUnit})
}

// Preview dice, prima di salvare, se l'incarico creerebbe ruoli incompatibili e cosa cambia. Vale l'autorità di Assign.
func Preview(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID string, in Input) (*Check, error) {
	if !engine.IsUUID(unitID) || !engine.IsUUID(in.RoleID) {
		return nil, engine.ErrNotFound
	}
	if err := validate(in); err != nil {
		return nil, err
	}
	if _, err := authority(ctx, tx, a, in.RoleID, unitID); err != nil {
		return nil, err
	}
	cs, err := conflictsFor(ctx, tx, unitID, in)
	if err != nil {
		return nil, err
	}
	mode, err := separation.Mode(ctx, tx)
	if err != nil {
		return nil, err
	}
	impact, err := impactOf(ctx, tx, unitID, in)
	if err != nil {
		return nil, err
	}
	return &Check{Warnings: separation.Warnings(cs), Blocked: len(cs) > 0 && mode == separation.ModeBlock,
		CanOverride: engine.ActsAsAdmin(a), Mode: mode, Impact: impact}, nil
}

// enforce applica la regola dell'organizzazione all'incarico che si sta per creare: restituisce gli avvisi
// da portare nella risposta e, se un amministratore passa d'ufficio dal blocco, la motivazione.
func enforce(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID string, in Input) ([]separation.Warning, string, error) {
	cs, err := conflictsFor(ctx, tx, unitID, in)
	if err != nil || len(cs) == 0 {
		return []separation.Warning{}, "", err
	}
	mode, err := separation.Mode(ctx, tx)
	if err != nil {
		return nil, "", err
	}
	if mode == separation.ModeWarn {
		return separation.Warnings(cs), "", nil
	}
	override := engine.ByAdminReasonOf(ctx)
	if !engine.ActsAsAdmin(a) || override == "" {
		roles, members := separation.Names(cs)
		// I parametri dell'errore sono liberi: li legge il catalogo di traduzione.
		return nil, "", engine.InvalidParams("validation.separation.blocked", "role_id",
			map[string]any{"roles": roles, "members": members, "can_override": engine.ActsAsAdmin(a)},
			"i ruoli %s sono incompatibili per %s: l'organizzazione non consente di assegnarli insieme", roles, members)
	}
	if err := engine.QueueAdminReview(ctx, tx, a, "role.separation", "", override); err != nil {
		return nil, "", err
	}
	return separation.Warnings(cs), override, nil
}

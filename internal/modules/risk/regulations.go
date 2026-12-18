package risk

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// Norme a cui è soggetta l'organizzazione (tabella tenant_regulations). Per ora una scelta sola: DORA,
// che vale per le entità finanziarie. Se la riga non c'è (tenant creato dopo la migrazione senza
// passare dall'avvio guidato) vale lo schema DORA degli incidenti, se è attivo.

// Norme è la scelta dell'organizzazione.
type Norme struct {
	Dora    bool `json:"dora"`
	CanEdit bool `json:"can_edit"`
}

// DoraApplies dice se all'organizzazione si applica DORA.
func DoraApplies(ctx context.Context, tx pgx.Tx) (bool, error) {
	var v bool
	err := tx.QueryRow(ctx, `select coalesce((select dora_applies from tenant_regulations where tenant_id = app_tenant()),
		exists (select 1 from incident_schemes where key = 'dora' and active))`).Scan(&v)
	return v, err
}

// Norme legge la scelta (a chiunque nel tenant).
func (s *Service) Norme(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Norme, error) {
	v, err := DoraApplies(ctx, tx)
	if err != nil {
		return nil, err
	}
	return &Norme{Dora: v, CanEdit: actor.Has(PermAdmin)}, nil
}

// RegulationSet salva la scelta (risk.admin). Con DORA attivato si riattiva lo schema DORA degli
// incidenti, se c'è; disattivato, lo schema si spegne: niente più incidenti «gravi» con le
// notifiche DORA. Le notifiche già generate restano com'erano.
func (s *Service) RegulationSet(ctx context.Context, tx pgx.Tx, actor engine.Actor, dora bool) (*Norme, error) {
	if !actor.Has(PermAdmin) {
		return nil, engine.ErrForbidden
	}
	if err := SetDoraApplies(ctx, tx, actor.MemberID, dora); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "risk.norme.update", EntityType: "tenant_regulations",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"dora": dora}}); err != nil {
		return nil, err
	}
	return s.Norme(ctx, tx, actor)
}

// SetDoraApplies scrive la scelta e allinea lo schema DORA degli incidenti. memberID può essere vuoto.
func SetDoraApplies(ctx context.Context, tx pgx.Tx, memberID string, dora bool) error {
	var by any
	if memberID != "" {
		by = memberID
	}
	if _, err := tx.Exec(ctx, `insert into tenant_regulations (tenant_id, dora_applies, updated_by) values (app_tenant(), $1, $2)
		on conflict (tenant_id) do update set dora_applies = excluded.dora_applies, updated_by = excluded.updated_by, updated_at = now()`, dora, by); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `update incident_schemes set active = $1, updated_at = now() where key = 'dora' and active <> $1`, dora)
	return err
}

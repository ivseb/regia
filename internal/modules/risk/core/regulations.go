package core

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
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
	return incidentsql.New(tx).DoraApplies(ctx)
}

// DoraChosen dice se qualcuno ha scelto che all'organizzazione si applica DORA: a differenza di DoraApplies non
// guarda lo schema degli incidenti, che in un'organizzazione nuova è acceso senza che nessuno l'abbia deciso.
func DoraChosen(ctx context.Context, tx pgx.Tx) (bool, error) {
	return incidentsql.New(tx).DoraChosen(ctx)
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
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "risk.norme.update", EntityType: "tenant_regulations",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Dora bool `json:"dora"`
	}{dora}); err != nil {
		return nil, err
	}
	return s.Norme(ctx, tx, actor)
}

// SetDoraApplies scrive la scelta e allinea lo schema DORA degli incidenti. memberID può essere vuoto.
func SetDoraApplies(ctx context.Context, tx pgx.Tx, memberID string, dora bool) error {
	q := incidentsql.New(tx)
	if err := q.SetDoraApplies(ctx, incidentsql.SetDoraAppliesParams{Dora: dora, UpdatedBy: sqlval.OptionalString(memberID)}); err != nil {
		return err
	}
	return q.SetDoraScheme(ctx, dora)
}

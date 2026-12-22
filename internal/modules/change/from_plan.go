package change

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/change/internal/changemgmtsql"
	"regia/internal/modules/devsecops"
)

// Il change nato da un rilascio pianificato.
//
// Scrivendo un numero nuovo nel rilascio pianificato nasceva il change con il suo elemento, ma vuoto: nessun
// ruolo, nessuna applicazione. Chi aveva pianificato non poteva compilare né la finestra né il piano, e la
// scheda diceva «Nessun ruolo assegnato» senza dire a chi rivolgersi. Ora chi pianifica diventa change manager
// (se il change non ne ha uno) e l'applicazione del rilascio è «toccata» dal change, con il suo responsabile
// copiato dall'applicazione, come per un change creato da Regia (Create).

// onPlanned reagisce a devsecops.EventChangePlanned. Un guasto non ferma la pianificazione: si registra.
func (s *Service) onPlanned(ctx context.Context, tx pgx.Tx, changeID string) error {
	by, ok := devsecops.PlannedByOf(ctx)
	if !ok {
		return nil
	}
	row, err := changemgmtsql.New(tx).ChangeKindElement(ctx, changeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	element := row.ElementID
	if row.Kind != "change" || element == nil {
		return nil
	}
	if err := savepoint(ctx, tx, func(sp pgx.Tx) error {
		if by.AppID != "" {
			if err := s.attachApplications(ctx, sp, *element, []string{by.AppID}); err != nil {
				return err
			}
		}
		if by.Actor.MemberID == "" {
			return nil
		}
		// Chi pianifica è il richiedente del change: finché è «Registrato» lo compila come chi l'ha creato da Regia.
		q := changemgmtsql.New(sp)
		if err := q.SetReporter(ctx, changemgmtsql.SetReporterParams{ID: *element, ReporterID: &by.Actor.MemberID}); err != nil {
			return err
		}
		manager := RoleChangeManager
		has, err := q.HasRoleHolder(ctx, changemgmtsql.HasRoleHolderParams{ElementID: element, RoleKey: &manager})
		if err != nil || has {
			return err
		}
		return engine.SetStakeholder(ctx, sp, by.Actor, *element, RoleChangeManager, by.Actor.MemberID, "", false)
	}); err != nil {
		logFailure("ruoli del change "+changeID, err)
	}
	return nil
}

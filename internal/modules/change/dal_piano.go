package change

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
)

// Il change nato da un rilascio pianificato (verifica di usabilità, L24).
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
	var kind string
	var element *string
	err := tx.QueryRow(ctx, `select kind, element_id::text from changes where id = $1`, changeID).Scan(&kind, &element)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if kind != "change" || element == nil {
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
		if _, err := sp.Exec(ctx, `update elements set reporter_id = $2 where id = $1 and reporter_id is null`, *element, by.Actor.MemberID); err != nil {
			return err
		}
		var has bool
		if err := sp.QueryRow(ctx, `select exists (select 1 from stakeholders sh
			join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = $2
			where sh.element_id = $1)`, *element, RoleChangeManager).Scan(&has); err != nil || has {
			return err
		}
		return engine.SetStakeholder(ctx, sp, by.Actor, *element, RoleChangeManager, by.Actor.MemberID, "", false)
	}); err != nil {
		logFailure("ruoli del change "+changeID, err)
	}
	return nil
}

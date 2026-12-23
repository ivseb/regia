package plan

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/planning"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/platform/sqlval"
)

// impactsToWorkPackages: ogni intervento operativo della richiesta diventa un work package agile del
// progetto, con applicazione, team, stima, date e dipendenze; l'impatto resta (ext_impact) e
// il work package lo cita, così l'epic del team (figlio dell'impatto) ne porta l'avanzamento.
// Le parti nascono nell'ordine di priorità delle aree (architecture/impacts_order.go): prima quelle che hanno
// un posto, poi le altre. La priorità non si copia: la parte la legge dall'area (part.go).
func (s *Service) impactsToWorkPackages(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, requestID string, restart bool) error {
	q := changesql.New(tx)
	buildNames, err := buildPhaseNamesOf(ctx, tx, projectID)
	if err != nil {
		return err
	}
	phaseID, err := q.BuildPhase(ctx, changesql.BuildPhaseParams{ProjectID: projectID, Names: buildNames})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	wpType, err := engine.LoadType(ctx, tx, core.TypeWorkPackage)
	if err != nil {
		return err
	}
	list, err := q.PendingImpacts(ctx, changesql.PendingImpactsParams{RequestID: requestID, Restart: restart, ProjectID: projectID})
	if err != nil {
		return err
	}
	wpOf := map[string]string{}
	for _, i := range list {
		mode := core.ModeAgile
		in := ItemInput{Kind: core.TypeWorkPackage, Title: i.Application, PhaseID: phaseID,
			Mode: &mode, ApplicationID: &i.ApplicationID, TeamID: i.TeamID, EffortDays: i.EstimateEffortDays, impactID: i.ElementID}
		if restart {
			// Il vecchio piano mantiene l'epic originale. Accettando la nuova parte
			// il team ne crea una nuova, figlia del WP, come per una parte autonoma.
			in.impactID, in.restartImpactID = "", i.ElementID
		}
		wp, err := s.createItem(ctx, tx, actor, projectID, in)
		if err != nil {
			return fmt.Errorf("work package dall'impatto %s: %w", i.Title, err)
		}
		wpOf[i.ElementID] = wp.ID
		if i.StartAt != nil && i.DueAt != nil {
			if err := q.SetDates(ctx, changesql.SetDatesParams{ID: wp.ID, StartAt: i.StartAt, DueAt: i.DueAt}); err != nil {
				return err
			}
		}
		// Lo stato segue quello dell'impatto: avviato, chiuso o annullato. Un impatto in analisi o stimato non è
		// lavoro avviato: finché sotto non c'è un'epic del team, la parte nasce da pianificare e l'area la accetta.
		if !restart && (i.Category != "in_progress" || i.HasWork) {
			if err := ForceState(ctx, tx, wp.ID, core.TypeWorkPackage, stateFor(wpType.States, i.Category)); err != nil {
				return err
			}
		}
	}
	// Dipendenze tra impatti → dipendenze fine→inizio tra work package.
	err = q.CopyDependencies(ctx, changesql.CopyDependenciesParams{ImpactIds: keysOf(wpOf), PackageIds: valuesOf(wpOf),
		CreatedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil || len(wpOf) < 2 {
		return err
	}
	// Verifica anche le relazioni storiche, prima di confermare la conversione.
	el, err := s.Eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return err
	}
	p, err := s.LoadPlan(ctx, tx, el)
	if err != nil {
		return err
	}
	return planning.NewScheduler(p.Tasks()).CheckCycle()
}

// stateFor dà la fase di un work package che riprende il lavoro di un impatto: quella che segue
// l'accettazione se è avviato, altrimenti la prima della stessa categoria. Vuota se il processo non ne ha: la parte
// resta dov'è nata.
func stateFor(states []engine.State, category string) string {
	accepted := len(engine.BeforeMeaning(states, engine.MeaningAccepted))
	first, at := "", 0
	for _, st := range states {
		if st.Category == category && category != "todo" {
			if category != "in_progress" || at > accepted {
				return st.Name
			}
			if first == "" {
				first = st.Name
			}
		}
		if !st.OffPath {
			at++
		}
	}
	return first
}

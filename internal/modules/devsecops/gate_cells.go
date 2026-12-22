package devsecops

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/gatesql"
)

// Da dove il pannello del gate prende la versione (e il change) da valutare.
const (
	CellPlanned      = "planned"       // il prossimo rilascio pianificato per l'applicazione nell'ambiente
	CellDeployed     = "deployed"      // l'ultimo deploy riuscito nell'ambiente
	CellLastDecision = "last_decision" // l'ultima domanda della pipeline
	CellChange       = "change"        // il pannello del change: le versioni collegate al change
	CellNone         = "none"          // non si sa: serve indicare versione e change
)

// cellSeed è una domanda da valutare per il pannello: che cosa, dove, e da dove lo si è saputo.
type cellSeed struct {
	appID      string
	env        string
	version    string
	change     string
	request    string
	source     string
	plannedFor string
}

func (c cellSeed) input() GateInput {
	return GateInput{Application: c.appID, Environment: c.env, Version: c.version, Change: c.change, Request: c.request, Prova: true}
}

// deployedChange è il change dell'ultimo deploy della versione nell'ambiente (anche attraverso il rilascio
// della pipeline): la simulazione lo usa quando nessuno dichiara il change.
func deployedChange(ctx context.Context, tx pgx.Tx, appID string, svcIDs []string, version, env string) (string, error) {
	if version == "" {
		return "", nil
	}
	number, err := gatesql.New(tx).DeployedChange(ctx, gatesql.DeployedChangeParams{Version: version, Env: env, AppID: appID, ServiceIds: svcIDs})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return number, err
}

// appSeed dice che cosa valutare per l'applicazione in un ambiente: il prossimo rilascio pianificato, altrimenti la
// versione in esercizio con il suo change, altrimenti l'ultima domanda della pipeline. Senza niente di tutto
// questo la fonte è CellNone: il pannello chiede versione e change invece di rispondere «bloccato».
func appSeed(ctx context.Context, tx pgx.Tx, appID, env string) (cellSeed, error) {
	c := cellSeed{appID: appID, env: env, source: CellNone}
	q := gatesql.New(tx)
	planned, err := q.PlannedSeed(ctx, gatesql.PlannedSeedParams{AppID: appID, Env: env})
	if err == nil {
		c.version, c.change, c.plannedFor, c.source = planned.Version, planned.Number, planned.PlannedFor, CellPlanned
		return c, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	deployed, err := q.DeployedSeed(ctx, gatesql.DeployedSeedParams{AppID: appID, Env: env})
	if err == nil {
		c.version, c.change, c.source = deployed.Version, deployed.Number, CellDeployed
		return c, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	last, err := q.LastDecisionSeed(ctx, gatesql.LastDecisionSeedParams{AppID: appID, Env: env})
	if err == nil {
		c.version, c.change, c.request, c.source = last.Version, last.ChangeNumber, last.Ref, CellLastDecision
		return c, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	return c, nil
}

// changeSeeds sono le versioni collegate a un change, per ambiente: i rilasci pianificati con quel change e i
// deploy fatti con quel change (anche quelli del rilascio della pipeline). envs: gli ambienti da mostrare, per i
// piani senza ambiente. Al massimo max domande.
func changeSeeds(ctx context.Context, tx pgx.Tx, changeID, number string, envs []string, max int) ([]cellSeed, bool, error) {
	list, err := gatesql.New(tx).ChangeSeeds(ctx, changeID)
	if err != nil {
		return nil, false, err
	}
	out := []cellSeed{}
	partial := len(list) > 60
	if partial {
		list = list[:60]
	}
	seen := map[[3]string]bool{}
	add := func(x gatesql.ChangeSeedsRow, env string) {
		k := [3]string{x.App, env, x.Version}
		if seen[k] {
			return
		}
		if len(out) >= max {
			partial = true
			return
		}
		seen[k] = true
		out = append(out, cellSeed{appID: x.App, env: env, version: x.Version, change: number, source: x.Source, plannedFor: x.Planned})
	}
	for _, x := range list {
		if x.Env != "" || len(envs) == 0 {
			// Una destinazione esplicita resta collegata anche se la relativa regola viene rimossa.
			add(x, x.Env)
			continue
		}
		for _, e := range envs { // un piano senza ambiente vale per tutti quelli con regole
			add(x, e)
			if partial && len(out) >= max {
				break
			}
		}
	}
	return out, partial, nil
}

// overrideAbility dice se per quell'esito si può chiedere un override e a chi, come per le decisioni: il pulsante
// a chi può chiederlo davvero (RequestOverride vuole element.write), agli altri i responsabili dell'applicazione.
type overrideAbility struct {
	possible bool
	can      bool
	by       *[]string
	maxHours int
	pending  bool
}

func (s *Service) abilityOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, policies []GatePolicy, appID string, o *GateOutcome) (overrideAbility, error) {
	var a overrideAbility
	pol := policyFor(policies, o.Environment)
	if pol == nil || !pol.OverrideEnabled || o.RawResult != "fail" || o.Result != "fail" {
		return a, nil
	}
	var err error
	if a.pending, err = gatesql.New(tx).PendingOverrideExists(ctx, gatesql.PendingOverrideExistsParams{AppID: appID, Env: o.Environment}); err != nil {
		return a, err
	}
	if a.pending {
		return a, nil
	}
	a.possible = true
	a.can = actor.Has("element.write")
	if a.can {
		a.maxHours = pol.OverrideHours
		return a, nil
	}
	_, names, err := engine.RoleHolders(ctx, tx, appID, []string{"application_owner"})
	if err != nil {
		return a, err
	}
	if names == nil {
		names = []string{}
	}
	a.by = &names
	return a, nil
}

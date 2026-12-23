package metrics

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/metricssql"
	"regia/internal/platform/sqlval"
)

// ProductionDeploy è un rilascio in produzione concluso, con il motivo se è andato male.
type ProductionDeploy struct {
	ID, Service, Version string
	// ReleaseID è la scheda del rilascio, se il deploy ne ha una.
	ReleaseID    string
	AppID, App   string
	TeamID, Team string
	At           time.Time
	// Problem è il primo motivo per cui è contato fra i falliti: failed, reverted, incident, hotfix; vuoto se è
	// andato bene.
	Problem string
}

// ProductionDeploys elenca i rilasci in produzione conclusi da from in poi. Quali sono andati male lo decide la
// regola del tasso di fallimento. Restano fuori quelli di un'applicazione che chi guarda non può aprire.
func (s *Service) ProductionDeploys(ctx context.Context, tx pgx.Tx, actor engine.Actor, from time.Time) ([]ProductionDeploy, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	st, err := loadDoraSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	// I tre mesi prima servono a riconoscere il ritorno a una versione precedente, come nell'approfondimento.
	data, err := loadDora(ctx, tx, from.Add(-90*24*time.Hour), s.NowUTC(), "")
	if err != nil {
		return nil, err
	}
	data.analyze(st)
	teams := map[string]string{}
	out := []ProductionDeploy{}
	for _, y := range data.deploys {
		if y.At.Before(from) {
			continue
		}
		app := sqlval.Deref(y.AppID)
		info := data.apps[app]
		if app != "" && info == nil {
			continue
		}
		p := ProductionDeploy{ID: y.ID, Service: y.Service, Version: y.Version, ReleaseID: sqlval.Deref(y.ReleaseID), AppID: app, At: y.At, Problem: problemOf(y)}
		if info != nil {
			_, p.App, _ = strings.Cut(data.appNames[app], " ")
			p.TeamID = info.team
		}
		if p.TeamID != "" {
			name, ok := teams[p.TeamID]
			if !ok {
				name, err = metricssql.New(tx).DoraTeamName(ctx, p.TeamID)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return nil, err
				}
				teams[p.TeamID] = name
			}
			if p.Team = name; name == "" {
				p.TeamID = "" // il responsabile non è un team: vale come senza team
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// problemOf riassume in una parola perché il deploy è contato fra i falliti: prima ciò che è successo al deploy
// stesso, poi ciò che lo ha seguito.
func problemOf(y *DeployRow) string {
	kinds := map[string]bool{}
	for _, r := range y.Reasons {
		kinds[r.Kind] = true
	}
	switch {
	case !y.Failed:
		return ""
	case y.Status == "failed":
		return "failed"
	case y.Status == "rolled_back", kinds["rollback"]:
		return "reverted"
	case kinds["incident"], kinds["linked"]:
		return "incident"
	}
	return "hotfix"
}

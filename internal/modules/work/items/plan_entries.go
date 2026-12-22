package items

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/internal/timesql"
)

// Voci di piano dei progetti nel tempo e nel «Mio lavoro». Chi lavora su progetti a cascata o con un fornitore registra le ore sui work
// package e sulle attività di piano, che non stanno su nessuna board: il foglio ore e «Mio lavoro»
// le propongono. Sono quelle aperte, di progetti aperti, assegnate alla persona o pianificate su
// un team di cui fa parte (anche come referente). Il modulo work legge le tabelle dei progetti
// senza dipendere dal loro pacchetto (i progetti dipendono dal lavoro, non il contrario).

// PlanItem è una voce di piano proposta: il work package o l'attività con il suo progetto.
type PlanItem struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	Title    string `json:"title"`
	Type     string `json:"type"`
	State    string `json:"state"`
	Project  string `json:"project"`
	ProjectT string `json:"project_title"`
	Assigned bool   `json:"assigned"`
}

// PlanItemsOf elenca gli elementi di lavoro assegnati a una persona, per il piano.
func PlanItemsOf(ctx context.Context, tx pgx.Tx, memberID string) ([]PlanItem, error) {
	rows, err := timesql.New(tx).PlanItems(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := make([]PlanItem, len(rows))
	for i, r := range rows {
		out[i] = PlanItem{ID: r.ID, Key: r.Key, Title: r.Title, Type: r.Type, State: r.State, Project: r.Project, ProjectT: r.ProjectTitle, Assigned: r.Assigned}
	}
	return out, nil
}

// PlanItems sono le voci di piano dei progetti in cui lavora l'attore («Mio lavoro»).
func (s *Service) PlanItems(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]PlanItem, error) {
	if !actor.HasSomewhere("element.read") || actor.MemberID == "" {
		return []PlanItem{}, nil
	}
	return PlanItemsOf(ctx, tx, actor.MemberID)
}

// OnPlanTeam: l'elemento è un work package, o un'attività di un work package, pianificato su un
// team di cui l'attore fa parte. Chi ci lavora registra le ore anche senza element.write.
func OnPlanTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (bool, error) {
	if actor.MemberID == "" {
		return false, nil
	}
	return timesql.New(tx).OnPlanTeam(ctx, timesql.OnPlanTeamParams{MemberID: actor.MemberID, ElementID: elementID})
}

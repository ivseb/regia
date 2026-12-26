package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
)

// LandscapeTech è una tecnologia dichiarata dell'applicazione; Ends è la fine del supporto o della vita, vuota se non si sa.
type LandscapeTech struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Category string `json:"category"`
	Ends     string `json:"ends"`
}

// LandscapeOwner è chi ha un ruolo sull'applicazione; il primo dell'elenco è chi ne risponde.
type LandscapeOwner struct {
	Role string `json:"role"`
	Name string `json:"name"`
}

// LandscapeApp è ciò che la mappa racconta di un'applicazione oltre al suo nodo del grafo: che cosa fa, con che cosa
// gira e chi ne risponde. Exposure arriva dalle pipeline ed è vuota finché nessuna l'ha detta.
type LandscapeApp struct {
	ID                 string           `json:"id"`
	Summary            string           `json:"summary"`
	DataClassification string           `json:"data_classification"`
	Origin             string           `json:"origin"`
	Joined             bool             `json:"joined"`
	TeamLead           string           `json:"team_lead"`
	Exposure           string           `json:"exposure"`
	Technologies       []LandscapeTech  `json:"technologies"`
	Owners             []LandscapeOwner `json:"owners"`
}

// Landscape descrive le applicazioni della mappa. Quelle che chi guarda vede nel grafo ma non può aprire non ci sono:
// del loro contenuto non si dice nulla.
func (s *Service) Landscape(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]LandscapeApp, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	q := archsql.New(tx)
	nodes, err := q.GraphNodes(ctx, []string{AppType})
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(nodes))
	for i, n := range nodes {
		ids[i] = n.ID
	}
	if ids, err = s.eng.VisibleElementIDs(ctx, tx, actor, ids); err != nil {
		return nil, err
	}
	rows, err := q.LandscapeApplications(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]LandscapeApp, len(rows))
	at := make(map[string]*LandscapeApp, len(rows))
	for i, r := range rows {
		out[i] = LandscapeApp{ID: r.ID, Summary: r.Summary, DataClassification: r.DataClassification, Origin: r.Origin, Joined: r.Joined,
			TeamLead: r.TeamLead, Exposure: r.Exposure, Technologies: []LandscapeTech{}, Owners: []LandscapeOwner{}}
		at[r.ID] = &out[i]
	}
	return out, fillLandscape(ctx, q, ids, at)
}

// fillLandscape aggiunge tecnologie e persone alle applicazioni già lette.
func fillLandscape(ctx context.Context, q *archsql.Queries, ids []string, at map[string]*LandscapeApp) error {
	techs, err := q.LandscapeTechnologies(ctx, ids)
	if err != nil {
		return err
	}
	for _, t := range techs {
		if a := at[t.ApplicationID]; a != nil {
			a.Technologies = append(a.Technologies, LandscapeTech{Name: t.Name, Version: t.Version, Category: t.Category, Ends: t.Ends})
		}
	}
	owners, err := q.LandscapeOwners(ctx, ids)
	if err != nil {
		return err
	}
	for _, o := range owners {
		if a := at[o.ApplicationID]; a != nil && o.Holder != "" {
			a.Owners = append(a.Owners, LandscapeOwner{Role: o.Role, Name: o.Holder})
		}
	}
	return nil
}

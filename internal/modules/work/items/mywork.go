package items

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/timesql"
)

// MyItem è un elemento assegnato a chi guarda.
type MyItem struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Title    string  `json:"title"`
	Type     string  `json:"type"`
	TypeName string  `json:"type_name"`
	State    string  `json:"state"`
	Category string  `json:"category"`
	Space    string  `json:"space"`
	Priority *string `json:"priority"` // nome dell'opzione
	Color    *string `json:"priority_color"`
	// Urgency: da 1, la prima priorità dell'elenco, a 0, l'ultima; manca a chi non ha priorità.
	Urgency *float64     `json:"priority_urgency"`
	Points  *float64     `json:"points"`
	Due     *string      `json:"due"`
	Sprint  *string      `json:"sprint"`
	Updated string       `json:"updated_at"`
	Tags    []engine.Tag `json:"tags,omitempty"` // etichette
}

// MyWork elenca gli elementi assegnati all'attore in tutti gli spazi (non solo del lavoro dei
// team: anche impatti e valutazioni), aperti più quelli chiusi negli ultimi 7 giorni.
// Il raggruppamento per fase lo fa l'interfaccia, nell'ordine delle categorie.
func (s *Service) MyWork(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]MyItem, error) {
	rows, err := timesql.New(tx).MyWork(ctx, timesql.MyWorkParams{PointsField: core.FieldPoints, PriorityField: core.FieldPriority, MemberID: actor.MemberID})
	if err != nil {
		return nil, err
	}
	out := make([]MyItem, len(rows))
	for i, r := range rows {
		out[i] = MyItem{ID: r.ID, Key: r.Key, Title: r.Title, Type: r.Type, TypeName: r.TypeName, State: r.State, Category: r.Category,
			Space: r.Space, Priority: r.Priority, Color: r.PriorityColor, Urgency: r.PriorityUrgency, Points: r.Points, Due: r.Due, Sprint: r.Sprint, Updated: r.UpdatedAt}
	}
	ids := make([]string, len(out))
	for i, m := range out {
		ids[i] = m.ID
	}
	tags, err := engine.TagsOf(ctx, tx, actor.MemberID, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Tags = tags[out[i].ID]
	}
	return out, nil
}

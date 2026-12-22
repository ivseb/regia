package architecture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/architecture/internal/archsql"
)

// AppRef è un'applicazione con la sua chiave leggibile.
type AppRef struct {
	ID  string
	Key string
}

// AppImpact è una richiesta aperta che tocca l'applicazione, vista dalla scheda dell'applicazione.
type AppImpact struct {
	Key             string `json:"key"`
	Title           string `json:"title"`
	State           string `json:"state"`
	StateCategory   string `json:"state_category"`
	RequestKey      string `json:"request_key"`
	RequestTitle    string `json:"request_title"`
	RequestState    string `json:"request_state"`
	RequestCategory string `json:"request_category"`
}

// OpenImpact è un impatto aperto con l'id dell'elemento che lo porta, per controllare chi lo può leggere.
type OpenImpact struct {
	ID     string
	Impact AppImpact
}

// ApplicationsImpactedBy elenca le applicazioni degli impatti della richiesta che chi guarda può leggere
// (riservatezza compresa), non oltre 12.
func ApplicationsImpactedBy(ctx context.Context, tx pgx.Tx, requestID string) ([]AppRef, error) {
	rows, err := archsql.New(tx).ApplicationsImpactedBy(ctx, requestID)
	if err != nil {
		return nil, err
	}
	out := make([]AppRef, len(rows))
	for i, r := range rows {
		out[i] = AppRef{ID: r.ID, Key: r.Ref}
	}
	return out, nil
}

// IsJoined dice se l'applicazione è stata riunita in un'altra.
func IsJoined(ctx context.Context, tx pgx.Tx, applicationID string) (bool, error) {
	return archsql.New(tx).IsJoined(ctx, applicationID)
}

// TeamLeadName legge il nome del referente del team (nil se non ne ha).
func TeamLeadName(ctx context.Context, tx pgx.Tx, teamID string) (*string, error) {
	return archsql.New(tx).TeamLeadName(ctx, teamID)
}

// ApplicationOrigin legge l'origine dell'applicazione (interna se non è registrata).
func ApplicationOrigin(ctx context.Context, tx pgx.Tx, applicationID string) (string, error) {
	return archsql.New(tx).ApplicationOrigin(ctx, applicationID)
}

// OpenImpactsOfApplication elenca gli impatti aperti sull'applicazione con la richiesta che li porta, non oltre 40.
func OpenImpactsOfApplication(ctx context.Context, tx pgx.Tx, applicationID string) ([]OpenImpact, error) {
	rows, err := archsql.New(tx).OpenImpactsOfApplication(ctx, applicationID)
	if err != nil {
		return nil, err
	}
	var imps []OpenImpact
	for _, r := range rows {
		imps = append(imps, OpenImpact{ID: r.ID, Impact: AppImpact{Key: r.Ref, Title: r.Title, State: r.State, StateCategory: r.StateCategory,
			RequestKey: r.RequestKey, RequestTitle: r.RequestTitle, RequestState: r.RequestState, RequestCategory: r.RequestCategory}})
	}
	return imps, nil
}

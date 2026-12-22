package devsecops

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/vulnsql"
)

// CVEProfileSummary è lo stato del profilo CVE con i conteggi mostrati nel pannello.
type CVEProfileSummary struct {
	Scope    string
	Group    string
	Features []string
	Open     int
	Unowned  int
	Services int
}

// CVEGap è un intervallo di sospensione della ricezione CVE ancora da verificare.
type CVEGap struct {
	ID      string     `json:"id"`
	Started time.Time  `json:"started_at"`
	Resumed *time.Time `json:"resumed_at"`
}

// CVEProfileFeatures legge le funzioni abilitate alla persona dal profilo che la riguarda (tutti o un suo gruppo);
// senza profilo restituisce pgx.ErrNoRows.
func CVEProfileFeatures(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	return vulnsql.New(tx).CVEProfileFeatures(ctx, memberID)
}

// LoadCVEProfileSummary legge profilo e conteggi delle campagne e dei servizi.
func LoadCVEProfileSummary(ctx context.Context, tx pgx.Tx) (CVEProfileSummary, error) {
	r, err := vulnsql.New(tx).CVEProfileSummary(ctx)
	return CVEProfileSummary{Scope: r.Scope, Group: r.GroupID, Features: r.Features, Open: int(r.OpenCampaigns), Unowned: int(r.UnownedCampaigns), Services: int(r.Services)}, err
}

// OpenCVEGaps elenca gli intervalli non ancora verificati, i più recenti per primi.
func OpenCVEGaps(ctx context.Context, tx pgx.Tx) ([]CVEGap, error) {
	rows, err := vulnsql.New(tx).OpenCVEGaps(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CVEGap, len(rows))
	for i, r := range rows {
		out[i] = CVEGap(r)
	}
	return out, nil
}

// ClearCVEProfile toglie il profilo dell'organizzazione.
func ClearCVEProfile(ctx context.Context, tx pgx.Tx) error {
	return vulnsql.New(tx).ClearCVEProfile(ctx)
}

// SetCVEProfile imposta il profilo (per tutti se group è vuoto); restituisce le righe scritte,
// zero se il gruppo non esiste o è di sistema.
func SetCVEProfile(ctx context.Context, tx pgx.Tx, group string, features []string) (int64, error) {
	return vulnsql.New(tx).SetCVEProfile(ctx, vulnsql.SetCVEProfileParams{GroupID: group, Features: features})
}

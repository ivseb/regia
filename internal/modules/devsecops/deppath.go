package devsecops

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// DepPath dice come un pacchetto arriva in un servizio. Kind: «direct» (lo dichiara il servizio),
// «transitive» (lo porta un'altra libreria: Via è la catena dalla radice) o «unknown» (lo SBOM non
// riporta le dipendenze, o il pacchetto non è raggiungibile dalla radice: non si inventa nulla).
type DepPath struct {
	Kind string   `json:"kind"`
	Via  []string `json:"via"`
	// Scope: l'ambito dichiarato dallo SBOM per il pacchetto (required, optional, excluded,
	// development), vuoto se lo SBOM non lo dice.
	Scope string `json:"scope"`
}

// remedyPaths riempie Path dei rimedi di tipo libreria.
func (s *Service) remedyPaths(ctx context.Context, tx pgx.Tx, items []Remedy) error {
	return nil
}

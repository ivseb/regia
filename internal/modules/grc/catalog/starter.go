package catalog

import (
	"embed"
	"fmt"
	"slices"

	"regia/internal/engine"
)

// catalogStarters incorpora i cataloghi dei pacchetti di partenza, letti da Library e dal provisioning.
//
//go:embed starter/catalogs/*.json
var catalogStarters embed.FS

// StarterKeys sono i cataloghi dei pacchetti di partenza, nell'ordine in cui si offrono.
var StarterKeys = []string{"dora", "nis2", "iso27001", "gdpr", "agid_acn"}

// StarterCatalog legge e valida il catalogo di partenza con la chiave data.
func StarterCatalog(key string) (*CatalogFile, error) {
	if !slices.Contains(StarterKeys, key) {
		return nil, engine.ErrNotFound
	}
	raw, err := catalogStarters.ReadFile("starter/catalogs/" + key + ".json")
	if err != nil {
		return nil, err
	}
	c, err := DecodeCatalog(raw)
	if err != nil {
		return nil, fmt.Errorf("pacchetto %s: %w", key, err)
	}
	return c, c.Validate()
}

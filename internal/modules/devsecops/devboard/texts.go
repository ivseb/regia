package devboard

import (
	"context"

	"regia/internal/platform/i18n"
)

// Testi del quadro d'insieme, nella lingua di chi legge.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"devsecops.overview.no_asset": {It: "Senza asset", En: "No asset"},
	})
}

// unassignedName è il nome del gruppo dei servizi che non appartengono a nessun asset.
func unassignedName(ctx context.Context) string { return i18n.Tc(ctx, "devsecops.overview.no_asset") }

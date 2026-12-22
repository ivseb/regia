package shared

import (
	"regia/internal/engine"
	"regia/internal/modules/risk"
)

// CanExportRiskRegister richiede sia il permesso di leggere gli elementi sia l’accesso in lettura al tipo rischio.
func CanExportRiskRegister(actor engine.Actor) bool {
	return actor.Has("element.read") && engine.CanReadType(actor, risk.RiskType)
}

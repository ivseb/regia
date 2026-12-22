package shared

import (
	"regia/internal/engine"
	"regia/internal/platform/rbac"
)

// ActorAdmin: chi guarda amministra l'organizzazione (anche con «*»).
func ActorAdmin(a engine.Actor) bool { return a.Has(rbac.TenantAdmin) }

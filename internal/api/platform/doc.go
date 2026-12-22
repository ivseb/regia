// Package platform serve l'amministrazione di piattaforma sotto /api/v1/platform/tenants: elenco, creazione,
// ridenominazione, sospensione e riattivazione delle organizzazioni. Solo il superamministratore con
// sessione (State.PlatformAdmin); il resto delle rotte dell'istanza non lo può chiamare.
// L'organizzazione si crea con internal/platform/tenant e si gestisce con internal/platform/admin.
package platform

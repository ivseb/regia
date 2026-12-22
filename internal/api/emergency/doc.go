// Package emergency serve l'accesso d'emergenza: la richiesta di elevarsi su un'unità (/api/v1/me/emergency-access,
// /api/v1/emergency-access), il riesame successivo e, sotto /api/v1/admin, i ruoli marcati d'emergenza
// e l'elenco degli accessi. Le rotte amministrative passano da shared.AdminOnly e shared.AdminSession.
// Le regole, compresa la durata massima, sono in internal/modules/emergency.
package emergency

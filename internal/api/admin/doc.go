// Package admin serve l'amministrazione dell'organizzazione sotto /api/v1/admin: membri, ruoli, gruppi, ruoli di
// stakeholder, regole dell'IdP, politica di sicurezza (MFA), separazione dei compiti, simulazione di
// una persona e i canali di notifica. Le letture richiedono tenant.admin (shared.AdminOnly) e ogni
// modifica anche una sessione con cookie (shared.AdminSession), così un token API non crea
// amministratori. Il registro (/api/v1/audit/export e /verify) richiede il permesso di lettura
// dell'audit. Le regole stanno in internal/platform/admin.
package admin

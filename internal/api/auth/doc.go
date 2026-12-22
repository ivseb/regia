// Package auth serve accesso e sessione: login, password dimenticata e inviti (/api/v1/auth), secondo fattore
// (/api/v1/me/mfa), token API personali (/api/v1/me/tokens), scelta dell'organizzazione e moduli
// attivi (/api/v1/tenant/modules), profilo CVE dell'organizzazione. Le rotte di accesso sono aperte,
// perché precedono la sessione; le altre richiedono la sessione e, per le impostazioni
// dell'organizzazione, tenant.admin. La logica di autenticazione è in internal/platform/auth.
package auth

// Package webhooks serve la configurazione dei webhook sotto /api/v1/admin/webhooks e la cronologia delle consegne
// (/api/v1/admin/webhook-deliveries). Leggere richiede tenant.admin (shared.AdminOnly), modificare
// anche una sessione con cookie (shared.AdminSession). La consegna e il blocco degli indirizzi privati
// stanno in internal/engine/webhooks.
package webhooks

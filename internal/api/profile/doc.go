// Package profile serve le preferenze della persona e dell'organizzazione: lingua (/api/v1/me/language,
// /api/v1/tenant/language), preferenze personali (/api/v1/me/preferences) e aspetto
// (/api/v1/tenant/appearance). Le preferenze personali richiedono solo la sessione; lingua e aspetto
// dell'organizzazione si leggono con una sessione e si cambiano con tenant.admin. La normalizzazione
// delle lingue è in internal/platform/i18n.
package profile

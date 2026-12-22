// Package collab serve commenti, allegati, osservatori e notifiche degli elementi (/api/v1/elements/{id}/comments,
// /api/v1/comments, /api/v1/attachments, /api/v1/notifications, /api/v1/me/notification-prefs).
// Richiede una sessione con organizzazione attiva; il permesso di leggere o scrivere sull'elemento è
// verificato da internal/modules/collab, e la generazione delle notifiche è in internal/engine/notify.
package collab

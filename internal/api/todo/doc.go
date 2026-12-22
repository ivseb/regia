// Package todo serve la pagina «Da fare» (/api/v1/todo/count, /api/v1/ready-actions, /api/v1/me/where,
// /api/v1/me/silenced) e le regole di notifica dell'organizzazione (/api/v1/org-notification-rules).
// Richiede una sessione con organizzazione attiva; le letture sono in internal/modules/todo.
package todo

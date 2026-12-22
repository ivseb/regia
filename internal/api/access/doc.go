// Package access serve le rotte /api/v1/access/applications e, sotto /api/v1/admin, i ruoli assegnati, i membri, i
// gruppi e gli accessi in scadenza: le campagne in cui chi è responsabile conferma o revoca gli
// accessi e le evidenze per la conformità. Le letture amministrative passano da shared.AdminOnly e le
// modifiche da shared.AdminSession (sessione con cookie); le altre rotte da shared.InTenant. Le regole
// delle campagne stanno in internal/modules/access.
package access

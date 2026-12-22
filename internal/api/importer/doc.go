// Package importer serve la procedura guidata di importazione da Jira, YouTrack o foglio di calcolo (/api/v1/imports e
// /api/v1/import-profiles): caricamento o connessione, anteprima, esecuzione e rapporto. Le rotte sono
// riservate a tenant.admin. Il caricamento ha un limite di dimensione; la logica e l'esecuzione in
// background stanno in internal/modules/importer.
package importer

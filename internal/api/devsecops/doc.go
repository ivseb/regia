// Package devsecops serve l'area DevSecOps: le integrazioni con i sistemi esterni (GitHub, GitLab,
// Gitea, ServiceNow, ALM, SonarQube, sotto /api/v1/devsecops/<sistema>), il push delle pipeline e
// la lettura di servizi, ambienti, installazioni, controlli, SBOM, rilasci e piani di rilascio,
// gate, vulnerabilità con campagne ed eccezioni, metriche DORA, calendario dei change,
// operazioni sui repository (/api/v1/devsecops e /api/v1/devsecops/ops, più il portale dei
// fornitori sotto /api/v1/supplier-portal/ops). Richiede una sessione con organizzazione attiva.
// La configurazione delle integrazioni è del solo amministratore dell'organizzazione (le modifiche
// anche con sessione, non con token API); il resto chiede i permessi di lettura delle
// vulnerabilità, di scrittura DevSecOps, del gate o degli elementi, secondo la rotta. Regole e
// query sono in internal/modules/devsecops e nei suoi connettori.
package devsecops

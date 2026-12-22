// Package suppliers serve i fornitori come unità dell'organigramma e il loro portale: anagrafica e affidamenti di
// un'applicazione (/api/v1/suppliers, /api/v1/supplier-assignments), e le viste riservate alla persona
// del fornitore (/api/v1/supplier-portal), che vede solo ciò che è affidato al suo fornitore. Richiede
// una sessione con organizzazione attiva; le regole sono in internal/modules/suppliers.
package suppliers

package rbac

import "slices"

// Permessi. Il formato è "area.azione"; "*" li concede tutti.
const (
	All = "*"

	TenantAdmin  = "tenant.admin"  // membri, gruppi, ruoli, configurazione
	ElementRead  = "element.read"  // leggere elementi visibili
	ElementWrite = "element.write" // creare e modificare elementi
	CommentWrite = "comment.write"
	AuditRead    = "audit.read"
	FinanceRead  = "finance.read"  // tariffe e singole voci di costo (apre app.finance)
	FinanceWrite = "finance.write" // budget, tariffe, import dei costi
	PortalSubmit = "portal.submit" // aprire richieste dal portale
	// RequestOpen: aprire richieste, sull'organizzazione o nella propria unità, senza modificare gli altri elementi.
	RequestOpen  = "request.open"
	ProcessAdmin = "process.admin"      // processi, gate, regole; non serve essere tenant admin
	ArchWrite    = "architecture.write" // catalogo di asset logici, applicazioni e team
	// PortfolioAdmin: scorecard, impostazioni della graduatoria e organi di governance.
	PortfolioAdmin = "portfolio.admin"
	// FieldsAdmin: campi personalizzati, insiemi di valori e associazioni ai tipi di elemento.
	FieldsAdmin = "fields.admin"
	// ReleaseRead: interrogare il gate di rilascio (GET /api/v1/release-gate), per le pipeline.
	// Finisce in .read: un token con solo questo permesso è di sola lettura.
	ReleaseRead = "release.read"
	// DevsecopsWrite: inviare a Regia servizi, esiti dei controlli, rilasci, deploy, SBOM e
	// report delle vulnerabilità (POST /api/v1/devsecops/..., piano), per le pipeline.
	DevsecopsWrite = "devsecops.write"
	// DevsecopsGate: chiedere il gate di rilascio prima del deploy (POST /api/v1/devsecops/gate).
	// Non è di sola lettura: ogni chiamata registra una decisione.
	DevsecopsGate = "devsecops.gate"
	// BacklogRank: ordinare il backlog di uno spazio di team (la posizione degli elementi nelle liste),
	// senza pianificarli negli sprint né modificarli. È un permesso a sé: un'organizzazione può dare
	// l'ordinamento a chi non pianifica, o toglierlo a chi pianifica. Lo hanno di partenza i ruoli che
	// modificano gli elementi.
	BacklogRank = "backlog.rank"
)

// Known sono i permessi esistenti (senza "*"): servono, per esempio, a scegliere
// i permessi ridotti di un token API quando il membro li ha tutti.
var Known = []string{
	ElementRead, ElementWrite, CommentWrite, AuditRead, FinanceRead, FinanceWrite,
	PortalSubmit, ProcessAdmin, ArchWrite, TenantAdmin, FieldsAdmin, ReleaseRead,
	DevsecopsWrite, DevsecopsGate, BacklogRank, RequestOpen,
}

// SystemRole è un ruolo creato con ogni nuovo tenant.
type SystemRole struct {
	Key         string
	Name        string
	Permissions []string
}

// SystemRoles sono i ruoli di default; nomi in italiano, modificabili dal tenant.
var SystemRoles = []SystemRole{
	{"tenant_admin", "Amministratore del tenant", []string{All}},
	// L'editor corregge incidenti e vulnerabilità: li legge. Registro dei rischi e contratti no (rbac/reads.go).
	{"editor", "Editor", []string{ElementRead, ElementWrite, BacklogRank, CommentWrite, IncidentRead, VulnRead}},
	{"viewer", "Lettore", []string{ElementRead}},
	// Il revisore legge anche la finanza (mai scrive): FinanceRead, non FinanceWrite (migrazione 0268 per i tenant esistenti).
	{"auditor", "Auditor", []string{ElementRead, AuditRead, FinanceRead, RiskRead, IncidentRead, ProviderRead, VulnRead}},
	// «Finanza»: prima «Finanza e PMO», ma il PMO non ha il ruolo e leggeva di gestire un budget che non
	// poteva aprire (migrazione 0187 per i tenant esistenti).
	{"finance", "Finanza", []string{ElementRead, FinanceRead, FinanceWrite, ProviderRead}}, // i contratti: costo e scadenze
	{"requester", "Richiedente (portale)", []string{PortalSubmit, CommentWrite}},           // commenta solo ciò che vede
	{"process_admin", "Amministratore di processo", []string{ElementRead, ProcessAdmin}},
	{"architect", "Architetto", []string{ElementRead, ElementWrite, BacklogRank, CommentWrite, ArchWrite, IncidentRead, ProviderRead, VulnRead}},
	{"portfolio_manager", "Governo del portafoglio", []string{ElementRead, ElementWrite, BacklogRank, CommentWrite, PortfolioAdmin, RiskRead}},
	// Membro di un team valutatore: legge, commenta per i chiarimenti, decide
	// sulle valutazioni del suo team (il permesso di decidere viene dal gruppo del team).
	{"assessor", "Valutatore", []string{ElementRead, CommentWrite}},
	// Configura i campi personalizzati senza essere amministratore del tenant.
	{"fields_admin", "Amministratore dei campi", []string{ElementRead, FieldsAdmin}},
	// Pipeline di rilascio: solo il gate di rilascio, per i token API.
	{"release_gate", "Pipeline di rilascio", []string{ReleaseRead}},
	// Pipeline: solo l'invio dei dati DevSecOps, per i token API.
	{"pipeline", "Pipeline", []string{DevsecopsWrite, DevsecopsGate}},
}

// UnitRoles sono i compiti su un'unità (un reparto, una divisione, un programma): i permessi valgono
// solo per il lavoro dell'unità e delle sue sotto-unità. La chiave è «unit_» seguito dal compito, che
// sui programmi decide anche il lavoro da fare (program_duties).
var UnitRoles = []SystemRole{
	{"unit_read", "Lettura", []string{ElementRead}},
	{"unit_delivery", "Sviluppo", []string{ElementRead, ElementWrite, BacklogRank, CommentWrite}},
	{"unit_business", "Business", []string{ElementRead, CommentWrite}},
	{"unit_test", "Collaudo", []string{ElementRead, CommentWrite}},
	// Il coordinamento ordina il backlog dei team dell'unità; l'organizzazione può toglierglielo.
	{"unit_coordinate", "Coordinamento", []string{ElementRead, BacklogRank}},
	// Il solo ordinamento del backlog: legge gli elementi (non si ordina ciò che non si vede) e non scrive.
	{"unit_rank", "Ordinamento del backlog", []string{ElementRead, BacklogRank}},
}

// ImplicitUnitRoles sono i ruoli che una persona ha su un'unità per il solo fatto di guidarla
// (unit_manager) o di farne parte (il ruolo d'appartenenza dell'unità, di partenza contributor per
// team e programmi). Valgono anche sulle sotto-unità. company_member è l'appartenenza alla società: ci sta
// chiunque, quindi legge, commenta e apre richieste ma non modifica, e vale solo nella società.
var ImplicitUnitRoles = []SystemRole{
	{"unit_manager", "Responsabile d'unità", []string{ElementRead, ElementWrite, BacklogRank, CommentWrite}},
	{"contributor", "Collaboratore", []string{ElementRead, ElementWrite, BacklogRank, CommentWrite}},
	{"company_member", "Persona della società", []string{ElementRead, CommentWrite, RequestOpen}},
}

// SupplierRole è il ruolo dell'affidamento: un'unità fornitore lo tiene su un'applicazione, con scadenza.
// Non dà permessi: il perimetro delle persone del fornitore lo calcola perimeter_apps.
var SupplierRole = SystemRole{"supplier", "Fornitore", nil}

// DelegableRoles sono i ruoli di sistema che il responsabile di un'unità può dare nel suo sottoalbero,
// oltre ai compiti dell'unità; l'organizzazione cambia la scelta ruolo per ruolo.
var DelegableRoles = []string{"editor", "viewer", "contributor"}

// Has dice se l'insieme di permessi concede p.
func Has(perms []string, p string) bool {
	return slices.Contains(perms, All) || slices.Contains(perms, p)
}

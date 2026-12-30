package shared

import (
	"context"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/suppliers"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// supplierExact sono i percorsi esatti consentiti a un fornitore, con il metodo.
var supplierExact = map[string][]string{
	"/api/v1/supplier-portal/security-work":           {http.MethodGet},
	"/api/v1/health":                                  {http.MethodGet},
	"/api/v1/me":                                      {http.MethodGet},
	"/api/v1/me/account":                              {http.MethodGet},
	"/api/v1/me/tenant":                               {http.MethodPost},
	"/api/v1/me/language":                             {http.MethodGet, http.MethodPut},
	"/api/v1/me/preferences":                          {http.MethodGet, http.MethodPut},
	"/api/v1/me/notification-prefs":                   {http.MethodGet, http.MethodPut},
	"/api/v1/me/devices":                              {http.MethodGet, http.MethodPut},
	"/api/v1/me/alerts":                               {http.MethodGet},
	"/api/v1/notifications":                           {http.MethodGet},
	"/api/v1/notifications/count":                     {http.MethodGet},
	"/api/v1/notifications/read-all":                  {http.MethodPost},
	"/api/v1/supplier-portal":                         {http.MethodGet},
	"/api/v1/supplier-portal/vulnerabilities":         {http.MethodGet},
	"/api/v1/supplier-portal/vulnerabilities/actions": {http.MethodPost},
	// Operazioni fuori produzione sulle applicazioni affidate (devsecops_ops.go).
	"/api/v1/supplier-portal/ops/availability": {http.MethodGet},
	"/api/v1/supplier-portal/ops/requests":     {http.MethodGet, http.MethodPost},
}

// supplierAllowed dice se un fornitore può chiamare il percorso. Tutto ciò che non è qui
// risponde 404, anche i percorsi che verranno aggiunti in futuro: il confine non dipende dal
// ricordarsi di filtrare ogni nuova API.
func supplierAllowed(method, path string) bool {
	if !strings.HasPrefix(path, "/api/") {
		return true // l'interfaccia (file statici); i dati passano solo dalle API
	}
	if ms, ok := supplierExact[path]; ok {
		return slices.Contains(ms, method)
	}
	switch {
	case method == http.MethodPost && strings.HasPrefix(path, "/api/v1/supplier-portal/security-work/"):
		id, action, ok := strings.Cut(strings.TrimPrefix(path, "/api/v1/supplier-portal/security-work/"), "/")
		return ok && engine.IsUUID(id) && (action == "take" || action == "return")
	case supplierWorkPath(method, path):
		return true // story e difetti delle applicazioni affidate: ogni rotta ricontrolla il perimetro
	case strings.HasPrefix(path, "/api/v1/auth/"):
		return true // accesso, uscita, secondo fattore, inviti, recupero della password
	case strings.HasPrefix(path, "/api/v1/me/mfa"):
		return true // il secondo fattore è obbligatorio per i fornitori
	case (method == http.MethodDelete || method == http.MethodPost) && strings.HasPrefix(path, "/api/v1/me/devices/"):
		return true // i propri dispositivi: ogni rotta li cerca fra quelli di chi chiama
	case method == http.MethodPost && strings.HasPrefix(path, "/api/v1/notifications/") && strings.HasSuffix(path, "/read"):
		return strings.Count(path, "/") == 5 // /api/v1/notifications/{id}/read
	case method == http.MethodGet && strings.HasPrefix(path, "/api/v1/supplier-portal/vulnerabilities/"):
		return strings.Count(path, "/") == 5 // /api/v1/supplier-portal/vulnerabilities/{id}
	}
	return false
}

// externalReads: una persona esterna con un ruolo «assegnabile a un esterno» (il revisore esterno) legge dove i suoi
// permessi lo consentono; le richieste che scrivono restano fuori dal perimetro anche se un permesso le ammetterebbe.
func externalReads(p *auth.Principal, method, path string) bool {
	return len(p.Permissions) > 0 && (method == http.MethodGet || method == http.MethodHead || asksInPost(method, path))
}

// asksInPost: la domanda al gate su più rilasci insieme arriva in POST perché ha un elenco nel corpo, ma il gestore apre
// una transazione di sola lettura. Senza questa eccezione chi legge soltanto vedrebbe la pagina di un rilascio senza risposta.
func asksInPost(method, path string) bool {
	return method == http.MethodPost && path == "/api/v1/devsecops/gate/release"
}

// WithPerimeter ferma le richieste di un fornitore fuori dal suo elenco. Il controllo usa il
// tipo di membro dell'organizzazione attiva, che vale anche per token e accessi OAuth.
func (s *State) WithPerimeter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Chi amministra e sta simulando una persona del fornitore (impersonate.go) deve poter cambiare
		// persona e tornare se stesso: quelle chiamate sono sue, non del fornitore.
		if p := Principal(r.Context()); p != nil && p.MemberType == "supplier" && !supplierAllowed(r.Method, r.URL.Path) &&
			!externalReads(p, r.Method, r.URL.Path) &&
			!(p.Impersonator != nil && strings.HasPrefix(r.URL.Path, "/api/v1/admin/impersonation")) {
			if len(p.Permissions) > 0 {
				WriteProblem(w, r, http.StatusForbidden, "perimeter.read_only", "il tuo accesso è di sola lettura")
				return
			}
			WriteProblem(w, r, http.StatusNotFound, "perimeter.outside", "non disponibile per le persone dei fornitori")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// SupplierActor è l'attore con cui il portale chiama il modulo DevSecOps: legge (e, per le
// azioni consentite, lavora) solo dopo che il portale ha ristretto tutto al perimetro.
func SupplierActor(r *http.Request, p *auth.Principal, write bool) engine.Actor {
	perms := []string{rbac.ElementRead}
	if write {
		perms = append(perms, rbac.ElementWrite)
	}
	return engine.Actor{AccountID: p.AccountID, MemberID: p.MemberID, Permissions: perms, IP: ClientIP(r)}
}

// PerimeterOf ricava le applicazioni a cui limitare la visibilità del membro nel portale fornitori.
func PerimeterOf(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	return suppliers.Perimeter(ctx, tx, memberID)
}

// OnlySuppliers: il portale è per le persone dei fornitori; gli altri hanno le viste DevSecOps.
func (s *State) OnlySuppliers(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if p.MemberType != "supplier" {
		WriteProblem(w, r, http.StatusForbidden, "perimeter.not_supplier", "il portale è per le persone dei fornitori")
		return false
	}
	return true
}

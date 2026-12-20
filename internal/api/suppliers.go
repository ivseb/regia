package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/suppliers"
	"regia/internal/platform/admin"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Fornitori delegati e perimetro per applicazione (DevSecOps; migrazione 0231).
//
// L'azienda affida applicazioni a un fornitore, sempre con una data di fine. Le persone del
// fornitore sono membri di tipo «supplier»: niente ruoli, niente gruppi, niente permessi
// dell'organizzazione. withPerimeter lascia loro solo un elenco chiuso di percorsi; il portale
// del fornitore (/api/v1/supplier-portal) mostra e lascia lavorare solo le vulnerabilità delle
// applicazioni affidate. La responsabilità resta al team interno: il fornitore prende in carico
// e lavora, ma non chiude le critiche né segna falsi positivi (devsecops.reservedFor).

func (s *Server) supplierRoutes(mux *http.ServeMux) {
	s.supplierSecurityRoutes(mux)
	s.supplierWorkRoutes(mux)
	// Gestione: chi amministra l'organizzazione o DevSecOps.
	mux.HandleFunc("GET /api/v1/suppliers", inTenant(s.listSuppliers))
	mux.HandleFunc("POST /api/v1/suppliers", inTenant(s.createSupplier))
	mux.HandleFunc("GET /api/v1/suppliers/{id}", inTenant(s.getSupplier))
	mux.HandleFunc("PATCH /api/v1/suppliers/{id}", inTenant(s.updateSupplier))
	mux.HandleFunc("POST /api/v1/suppliers/{id}/members", inTenant(s.addSupplierMember))
	mux.HandleFunc("POST /api/v1/suppliers/{id}/assignments", inTenant(s.assignToSupplier))
	mux.HandleFunc("POST /api/v1/supplier-assignments/{id}/revoke", inTenant(s.revokeSupplierAssignment))
	// A chi è affidata un'applicazione (scheda dell'applicazione): chi legge l'organizzazione.
	mux.HandleFunc("GET /api/v1/supplier-assignments", inTenant(s.listSupplierAssignments))
	// Portale del fornitore: solo le persone dei fornitori.
	mux.HandleFunc("GET /api/v1/supplier-portal", inTenant(s.supplierPortal))
	mux.HandleFunc("GET /api/v1/supplier-portal/vulnerabilities", inTenant(s.supplierVulns))
	mux.HandleFunc("GET /api/v1/supplier-portal/vulnerabilities/{id}", inTenant(s.supplierVuln))
	mux.HandleFunc("POST /api/v1/supplier-portal/vulnerabilities/actions", inTenant(s.supplierVulnAction))
}

// ---------------------------------------------------------------------
// Il confine: «nega tutto tranne»
// ---------------------------------------------------------------------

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
	case method == http.MethodPost && strings.HasPrefix(path, "/api/v1/notifications/") && strings.HasSuffix(path, "/read"):
		return strings.Count(path, "/") == 5 // /api/v1/notifications/{id}/read
	case method == http.MethodGet && strings.HasPrefix(path, "/api/v1/supplier-portal/vulnerabilities/"):
		return strings.Count(path, "/") == 5 // /api/v1/supplier-portal/vulnerabilities/{id}
	}
	return false
}

// externalReads: una persona esterna con un ruolo «assegnabile a un esterno» (il revisore esterno) legge dove i suoi
// permessi lo consentono; le richieste che scrivono restano fuori dal perimetro anche se un permesso le ammetterebbe.
func externalReads(p *auth.Principal, method string) bool {
	return len(p.Permissions) > 0 && (method == http.MethodGet || method == http.MethodHead)
}

// withPerimeter ferma le richieste di un fornitore fuori dal suo elenco. Il controllo usa il
// tipo di membro dell'organizzazione attiva, che vale anche per token e accessi OAuth.
func (s *Server) withPerimeter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Chi amministra e sta simulando una persona del fornitore (impersonate.go) deve poter cambiare
		// persona e tornare se stesso: quelle chiamate sono sue, non del fornitore.
		if p := principal(r.Context()); p != nil && p.MemberType == "supplier" && !supplierAllowed(r.Method, r.URL.Path) &&
			!externalReads(p, r.Method) &&
			!(p.Impersonator != nil && strings.HasPrefix(r.URL.Path, "/api/v1/admin/impersonation")) {
			if len(p.Permissions) > 0 {
				writeProblem(w, r, http.StatusForbidden, "perimeter.read_only", "il tuo accesso è di sola lettura")
				return
			}
			writeProblem(w, r, http.StatusNotFound, "perimeter.outside", "non disponibile per le persone dei fornitori")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------------
// Gestione dei fornitori e degli affidamenti
// ---------------------------------------------------------------------

func canManageSuppliers(p *auth.Principal) bool {
	return p.Can(rbac.TenantAdmin) || p.Can(rbac.DevsecopsAdmin)
}

type supplierAssignment = suppliers.Assignment

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

func (s *Server) listSuppliers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := suppliers.List(r.Context(), tx)
		return map[string]any{"items": items}, err
	})
}

type supplierInput struct {
	Name     *string `json:"name"`
	Note     *string `json:"note"`
	Archived *bool   `json:"archived"`
}

func cleanSupplierName(v string) (string, error) {
	n := strings.Join(strings.Fields(v), " ")
	if n == "" {
		return "", engine.Required("name", "scrivi il nome del fornitore")
	}
	if len([]rune(n)) > 120 {
		return "", engine.Invalid("name", "al massimo 120 caratteri")
	}
	return n, nil
}

func (s *Server) createSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	var in supplierInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		name, err := cleanSupplierName(sqlval.Deref(in.Name))
		if err != nil {
			return nil, err
		}
		note := clip.TrimmedRunes(sqlval.Deref(in.Note), 2000)
		id, err := suppliers.Create(ctx, tx, name, note)
		if err != nil {
			if isUniqueViolation(err) {
				return nil, engine.InvalidCode("validation.supplier_exists", "name", "esiste già un fornitore con questo nome")
			}
			return nil, err
		}
		if err := s.supplierAudit(ctx, tx, r, p, "supplier.create", id, map[string]any{"name": name}); err != nil {
			return nil, err
		}
		return suppliers.ByID(ctx, tx, id)
	})
}

func (s *Server) getSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		sup, err := suppliers.ByIDText(ctx, tx, r.PathValue("id"))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		people, err := suppliers.People(ctx, tx, sup.ID)
		if err != nil {
			return nil, err
		}
		as, err := suppliers.AssignmentsOfSupplier(ctx, tx, sup.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"supplier": sup, "people": people, "assignments": as}, nil
	})
}

func (s *Server) updateSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	var in supplierInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		id := r.PathValue("id")
		cur, err := suppliers.LockID(ctx, tx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		} else if err != nil {
			return nil, err
		}
		payload := map[string]any{}
		if in.Name != nil {
			name, err := cleanSupplierName(*in.Name)
			if err != nil {
				return nil, err
			}
			if err := suppliers.Rename(ctx, tx, cur, name); err != nil {
				if isUniqueViolation(err) {
					return nil, engine.InvalidCode("validation.supplier_exists", "name", "esiste già un fornitore con questo nome")
				}
				return nil, err
			}
			payload["name"] = name
		}
		if in.Note != nil {
			if err := suppliers.SetNote(ctx, tx, cur, clip.TrimmedRunes(*in.Note, 2000)); err != nil {
				return nil, err
			}
			payload["note"] = true
		}
		if in.Archived != nil {
			// Archiviato, il fornitore perde subito il perimetro (perimeter_apps); gli affidamenti restano nella storia.
			if err := suppliers.SetArchived(ctx, tx, cur, *in.Archived); err != nil {
				return nil, err
			}
			payload["archived"] = *in.Archived
		}
		if len(payload) > 0 {
			if err := s.supplierAudit(ctx, tx, r, p, "supplier.update", cur, payload); err != nil {
				return nil, err
			}
		}
		return suppliers.ByID(ctx, tx, cur)
	})
}

// addSupplierMember invita (o crea) una persona del fornitore: membro di tipo «supplier»,
// senza ruoli né gruppi. Serve una sessione: un token API non crea accessi.
func (s *Server) addSupplierMember(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	if p.TokenID != "" {
		writeProblem(w, r, http.StatusForbidden, "auth.session_required", "operazione non consentita con un token API")
		return
	}
	var in struct {
		Email string `json:"email"`
		Name  string `json:"display_name"`
		Mode  string `json:"mode"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	supplierID := r.PathValue("id")
	var archived bool
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) (err error) {
		archived, err = suppliers.IsArchived(r.Context(), tx, supplierID)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		s.engineError(w, r, engine.ErrNotFound)
		return
	case err != nil:
		s.engineError(w, r, err)
		return
	case archived:
		s.engineError(w, r, engine.InvalidCode("validation.supplier_archived", "supplier", "il fornitore è archiviato"))
		return
	}
	mode := in.Mode
	if mode == "" {
		mode = "invite"
	}
	out, err := s.adm.admin.AddMember(r.Context(), adminActor(r, p), admin.NewMember{Email: in.Email, Name: in.Name, Mode: mode, SupplierID: supplierID})
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"member_id": out.MemberID, "new_account": out.NewAccount,
		"link": s.linkView(out.Link), "emailed": s.mailLink(r.Context(), p, out.MemberID, strings.ToLower(strings.TrimSpace(in.Email)), out.Link)})
}

func (s *Server) assignToSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	var in struct {
		Application string `json:"application"`
		StartsOn    string `json:"starts_on"`
		EndsOn      string `json:"ends_on"`
		Note        string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		supplierID, archived, err := suppliers.IDAndArchived(ctx, tx, r.PathValue("id"))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		} else if err != nil {
			return nil, err
		}
		if archived {
			return nil, engine.InvalidCode("validation.supplier_archived", "supplier", "il fornitore è archiviato")
		}
		appID, err := suppliers.ApplicationID(ctx, tx, strings.TrimSpace(in.Application))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidCode("validation.supplier_application", "application", "scegli un'applicazione del catalogo")
		}
		if err != nil {
			return nil, err
		}
		starts := strings.TrimSpace(in.StartsOn)
		if starts == "" {
			// Oggi per il database, lo stesso giorno che decide se l'affidamento è in corso:
			// l'ora del server può essere già domani (o ancora ieri) rispetto a current_date.
			var err error
			if starts, err = suppliers.Today(ctx, tx); err != nil {
				return nil, err
			}
		}
		st, err := time.Parse(time.DateOnly, starts)
		if err != nil {
			return nil, engine.Invalid("starts_on", "data non valida")
		}
		en, err := time.Parse(time.DateOnly, strings.TrimSpace(in.EndsOn))
		if err != nil {
			return nil, engine.InvalidCode("validation.supplier_ends_on", "ends_on", "serve la data di fine dell'affidamento")
		}
		if !en.After(st) || en.After(st.AddDate(1, 0, 1)) {
			return nil, engine.InvalidCode("validation.supplier_period", "ends_on", "la fine va dopo l'inizio e al massimo un anno dopo")
		}
		id, err := suppliers.Assign(ctx, tx, supplierID, appID, st, en, clip.TrimmedRunes(in.Note, 500), p.MemberID)
		if isUniqueViolation(err) {
			return nil, engine.InvalidCode("validation.supplier_assigned", "application", "l'applicazione è già affidata a questo fornitore: revoca l'affidamento in corso per cambiarne le date")
		}
		if err != nil {
			return nil, err
		}
		if err := s.supplierAudit(ctx, tx, r, p, "supplier.assign", supplierID, map[string]any{
			"assignment": id, "application": appID, "starts_on": st.Format(time.DateOnly), "ends_on": en.Format(time.DateOnly)}); err != nil {
			return nil, err
		}
		as, err := suppliers.AssignmentByID(ctx, tx, id)
		if err != nil || len(as) == 0 {
			return nil, err
		}
		return as[0], nil
	})
}

func (s *Server) revokeSupplierAssignment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		id, supplierID, appID, err := suppliers.Revoke(ctx, tx, r.PathValue("id"), p.MemberID, clip.TrimmedRunes(in.Note, 2000))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		if err := s.supplierAudit(ctx, tx, r, p, "supplier.revoke", supplierID, map[string]any{"assignment": id, "application": appID}); err != nil {
			return nil, err
		}
		as, err := suppliers.AssignmentByID(ctx, tx, id)
		if err != nil || len(as) == 0 {
			return nil, err
		}
		return as[0], nil
	})
}

// listSupplierAssignments: gli affidamenti di un'applicazione (application=chiave) o tutti quelli in corso.
func (s *Server) listSupplierAssignments(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !p.Can(rbac.ElementRead) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		app := strings.TrimSpace(r.URL.Query().Get("application"))
		var items []supplierAssignment
		var err error
		if app != "" {
			items, err = suppliers.AssignmentsOfApplication(r.Context(), tx, app)
		} else {
			items, err = suppliers.ActiveAssignments(r.Context(), tx)
		}
		return map[string]any{"items": items, "can_manage": canManageSuppliers(p)}, err
	})
}

func (s *Server) supplierAudit(ctx context.Context, tx pgx.Tx, r *http.Request, p *auth.Principal, action, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "supplier", EntityID: id, Payload: payload,
		ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: clientIP(r)})
}

// ---------------------------------------------------------------------
// Portale del fornitore
// ---------------------------------------------------------------------

// supplierActor è l'attore con cui il portale chiama il modulo DevSecOps: legge (e, per le
// azioni consentite, lavora) solo dopo che il portale ha ristretto tutto al perimetro.
func supplierActor(r *http.Request, p *auth.Principal, write bool) engine.Actor {
	perms := []string{rbac.ElementRead}
	if write {
		perms = append(perms, rbac.ElementWrite)
	}
	return engine.Actor{AccountID: p.AccountID, MemberID: p.MemberID, Permissions: perms, IP: clientIP(r)}
}

func perimeterOf(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	return suppliers.Perimeter(ctx, tx, memberID)
}

// onlySuppliers: il portale è per le persone dei fornitori; gli altri hanno le viste DevSecOps.
func (s *Server) onlySuppliers(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if p.MemberType != "supplier" {
		writeProblem(w, r, http.StatusForbidden, "perimeter.not_supplier", "il portale è per le persone dei fornitori")
		return false
	}
	return true
}

func (s *Server) supplierPortal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		name, err := suppliers.SupplierNameOfMember(ctx, tx, p.MemberID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		apps, err := suppliers.PortalApps(ctx, tx, p.MemberID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"supplier": name, "applications": apps}, nil
	})
}

func (s *Server) supplierVulns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		apps, err := perimeterOf(r.Context(), tx, p.MemberID)
		if err != nil {
			return nil, err
		}
		fl := vulnFilter(r, p)
		fl.Team = "" // i team interni non sono affar suo: si filtra per applicazione
		fl.Scoped, fl.Apps = true, apps
		return s.dso.ListVulns(r.Context(), tx, supplierActor(r, p, false), fl)
	})
}

// inPerimeter dice se tutte le vulnerabilità indicate sono di applicazioni del perimetro.
func inPerimeter(ctx context.Context, tx pgx.Tx, memberID string, ids []string) (bool, error) {
	n, err := suppliers.FindingsInPerimeter(ctx, tx, memberID, ids)
	return n == len(ids) && n > 0, err
}

func (s *Server) supplierVuln(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		id := r.PathValue("id")
		ok, err := inPerimeter(ctx, tx, p.MemberID, []string{id})
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.ErrNotFound
		}
		d, err := s.dso.VulnDetail(ctx, tx, supplierActor(r, p, false), id)
		if err != nil {
			return nil, err
		}
		// Le altre applicazioni colpite: solo quelle del perimetro. Le eccezioni sono decisioni
		// interne (rischio accettato da chi ne risponde): il fornitore vede lo stato sull'elemento.
		apps, err := perimeterOf(ctx, tx, p.MemberID)
		if err != nil {
			return nil, err
		}
		d.Others = slices.DeleteFunc(d.Others, func(o devsecops.VulnItem) bool { return o.AppID == nil || !slices.Contains(apps, *o.AppID) })
		d.Exceptions = []devsecops.ExceptionView{}
		return d, nil
	})
}

// supplierVulnActions: il fornitore prende in carico, inizia e segna come risolte (non le
// critiche: le chiude chi fa sicurezza o il referente del team owner).
var supplierVulnActions = []string{"take", "start", "resolve"}

func (s *Server) supplierVulnAction(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	var in devsecops.BulkInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !slices.Contains(supplierVulnActions, in.Action) {
			return nil, engine.InvalidCode("validation.supplier_action", "action", "azione non disponibile per i fornitori")
		}
		if len(in.IDs) == 0 {
			return nil, engine.Required("ids", "scegli almeno una vulnerabilità")
		}
		ok, err := inPerimeter(r.Context(), tx, p.MemberID, slices.Compact(slices.Sorted(slices.Values(in.IDs))))
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.ErrNotFound
		}
		return s.dso.BulkAction(r.Context(), tx, supplierActor(r, p, true), devsecops.BulkInput{IDs: in.IDs, Action: in.Action, Note: in.Note})
	})
}

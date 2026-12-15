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
	"regia/internal/platform/admin"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Fornitori delegati e perimetro per applicazione (DevSecOps, passo 1; migrazione 0231).
//
// L'azienda affida applicazioni a un fornitore, sempre con una data di fine. Le persone del
// fornitore sono membri di tipo «supplier»: niente ruoli, niente gruppi, niente permessi
// dell'organizzazione. withPerimeter lascia loro solo un elenco chiuso di percorsi; il portale
// del fornitore (/api/v1/supplier-portal) mostra e lascia lavorare solo le vulnerabilità delle
// applicazioni affidate. La responsabilità resta al team interno: il fornitore prende in carico
// e lavora, ma non chiude le critiche né segna falsi positivi (devsecops.reservedFor).

func (s *Server) supplierRoutes(mux *http.ServeMux) {
	s.supplierSecurityRoutes(mux)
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

// withPerimeter ferma le richieste di un fornitore fuori dal suo elenco. Il controllo usa il
// tipo di membro dell'organizzazione attiva, che vale anche per token e accessi OAuth.
func (s *Server) withPerimeter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Chi amministra e sta simulando una persona del fornitore (simula.go) deve poter cambiare
		// persona e tornare se stesso: quelle chiamate sono sue, non del fornitore.
		if p := principal(r.Context()); p != nil && p.MemberType == "supplier" && !supplierAllowed(r.Method, r.URL.Path) &&
			!(p.Impersonator != nil && strings.HasPrefix(r.URL.Path, "/api/v1/admin/impersonation")) {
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

type supplierRow struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Note        string     `json:"note"`
	ArchivedAt  *time.Time `json:"archived_at"`
	CreatedAt   time.Time  `json:"created_at"`
	People      int        `json:"people"`
	ActiveApps  int        `json:"active_applications"`
	NextEndDate *string    `json:"next_end"`
}

type supplierPerson struct {
	ID     string `json:"id"`
	Name   string `json:"display_name"`
	Email  string `json:"email"`
	Status string `json:"status"`
}

type supplierAssignment struct {
	ID         string     `json:"id"`
	SupplierID string     `json:"supplier_id"`
	Supplier   string     `json:"supplier"`
	AppID      string     `json:"application_id"`
	AppKey     string     `json:"application_key"`
	App        string     `json:"application"`
	StartsOn   string     `json:"starts_on"`
	EndsOn     string     `json:"ends_on"`
	Note       string     `json:"note"`
	GrantedBy  *string    `json:"granted_by"`
	CreatedAt  time.Time  `json:"created_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	RevokedBy  *string    `json:"revoked_by"`
	RevokeNote string     `json:"revoke_note"`
	State      string     `json:"state"` // active | scheduled | expired | revoked
}

const supplierRowSQL = `
	select s.id::text, s.name, s.note, s.archived_at, s.created_at,
	       (select count(*) from supplier_members sm join members m on m.tenant_id = sm.tenant_id and m.id = sm.member_id
	          where sm.supplier_id = s.id and m.status in ('active', 'invited'))::int,
	       (select count(distinct sa.application_element_id) from supplier_assignments sa where sa.supplier_id = s.id
	          and sa.revoked_at is null and current_date >= sa.starts_on and current_date < sa.ends_on)::int,
	       (select to_char(min(sa.ends_on), 'YYYY-MM-DD') from supplier_assignments sa where sa.supplier_id = s.id
	          and sa.revoked_at is null and current_date < sa.ends_on)
	from suppliers s`

func scanSupplier(row pgx.Row) (supplierRow, error) {
	var o supplierRow
	err := row.Scan(&o.ID, &o.Name, &o.Note, &o.ArchivedAt, &o.CreatedAt, &o.People, &o.ActiveApps, &o.NextEndDate)
	return o, err
}

const assignmentSQL = `
	select sa.id::text, s.id::text, s.name, e.id::text, e.ref, e.title, to_char(sa.starts_on, 'YYYY-MM-DD'), to_char(sa.ends_on, 'YYYY-MM-DD'),
	       sa.note, g.display_name, sa.created_at, sa.revoked_at, rv.display_name, sa.revoke_note,
	       case when sa.revoked_at is not null then 'revoked'
	            when current_date < sa.starts_on then 'scheduled'
	            when current_date >= sa.ends_on then 'expired' else 'active' end
	from supplier_assignments sa
	join suppliers s on s.tenant_id = sa.tenant_id and s.id = sa.supplier_id
	join elements e on e.tenant_id = sa.tenant_id and e.id = sa.application_element_id
	left join members g on g.tenant_id = sa.tenant_id and g.id = sa.granted_by
	left join members rv on rv.tenant_id = sa.tenant_id and rv.id = sa.revoked_by`

func scanAssignments(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]supplierAssignment, error) {
	rows, err := tx.Query(ctx, assignmentSQL+" "+where, args...)
	if err != nil {
		return nil, err
	}
	out := []supplierAssignment{}
	for rows.Next() {
		var a supplierAssignment
		if err := rows.Scan(&a.ID, &a.SupplierID, &a.Supplier, &a.AppID, &a.AppKey, &a.App, &a.StartsOn, &a.EndsOn, &a.Note, &a.GrantedBy,
			&a.CreatedAt, &a.RevokedAt, &a.RevokedBy, &a.RevokeNote, &a.State); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	rows.Close()
	return out, rows.Err()
}

// clipText taglia il testo a n caratteri, senza spazi ai bordi.
func clipText(v string, n int) string {
	v = strings.TrimSpace(v)
	if r := []rune(v); len(r) > n {
		return string(r[:n])
	}
	return v
}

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
		rows, err := tx.Query(r.Context(), supplierRowSQL+" order by s.archived_at nulls first, lower(s.name)")
		if err != nil {
			return nil, err
		}
		items := []supplierRow{}
		for rows.Next() {
			o, err := scanSupplier(rows)
			if err != nil {
				rows.Close()
				return nil, err
			}
			items = append(items, o)
		}
		rows.Close()
		return map[string]any{"items": items}, rows.Err()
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
		name, err := cleanSupplierName(deref(in.Name))
		if err != nil {
			return nil, err
		}
		note := clipText(deref(in.Note), 2000)
		var id string
		if err := tx.QueryRow(ctx, `insert into suppliers (tenant_id, name, note, created_by) values (app_tenant(), $1, $2, nullif($3, '')::uuid) returning id::text`,
			name, note, p.MemberID).Scan(&id); err != nil {
			if isUniqueViolation(err) {
				return nil, engine.InvalidCode("validation.supplier_exists", "name", "esiste già un fornitore con questo nome")
			}
			return nil, err
		}
		if err := s.supplierAudit(ctx, tx, r, p, "supplier.create", id, map[string]any{"name": name}); err != nil {
			return nil, err
		}
		return scanSupplier(tx.QueryRow(ctx, supplierRowSQL+" where s.id = $1", id))
	})
}

func (s *Server) getSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		sup, err := scanSupplier(tx.QueryRow(ctx, supplierRowSQL+" where s.id::text = $1", r.PathValue("id")))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `select m.id::text, m.display_name, coalesce(m.email, ''), m.status
			from supplier_members sm join members m on m.tenant_id = sm.tenant_id and m.id = sm.member_id
			where sm.supplier_id = $1 order by m.status = 'active' desc, lower(m.display_name)`, sup.ID)
		if err != nil {
			return nil, err
		}
		people := []supplierPerson{}
		for rows.Next() {
			var o supplierPerson
			if err := rows.Scan(&o.ID, &o.Name, &o.Email, &o.Status); err != nil {
				rows.Close()
				return nil, err
			}
			people = append(people, o)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		as, err := scanAssignments(ctx, tx, "where sa.supplier_id = $1 order by sa.revoked_at is not null, sa.ends_on desc, lower(e.title)", sup.ID)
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
		var cur string
		if err := tx.QueryRow(ctx, "select id::text from suppliers where id::text = $1 for update", id).Scan(&cur); errors.Is(err, pgx.ErrNoRows) {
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
			if _, err := tx.Exec(ctx, "update suppliers set name = $2 where id = $1", cur, name); err != nil {
				if isUniqueViolation(err) {
					return nil, engine.InvalidCode("validation.supplier_exists", "name", "esiste già un fornitore con questo nome")
				}
				return nil, err
			}
			payload["name"] = name
		}
		if in.Note != nil {
			if _, err := tx.Exec(ctx, "update suppliers set note = $2 where id = $1", cur, clipText(*in.Note, 2000)); err != nil {
				return nil, err
			}
			payload["note"] = true
		}
		if in.Archived != nil {
			// Archiviato, il fornitore perde subito il perimetro (perimeter_apps); gli affidamenti restano nella storia.
			if _, err := tx.Exec(ctx, "update suppliers set archived_at = case when $2 then coalesce(archived_at, now()) else null end where id = $1", cur, *in.Archived); err != nil {
				return nil, err
			}
			payload["archived"] = *in.Archived
		}
		if len(payload) > 0 {
			if err := s.supplierAudit(ctx, tx, r, p, "supplier.update", cur, payload); err != nil {
				return nil, err
			}
		}
		return scanSupplier(tx.QueryRow(ctx, supplierRowSQL+" where s.id = $1", cur))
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
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), "select archived_at is not null from suppliers where id::text = $1", supplierID).Scan(&archived)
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
		var supplierID string
		var archived bool
		if err := tx.QueryRow(ctx, "select id::text, archived_at is not null from suppliers where id::text = $1", r.PathValue("id")).Scan(&supplierID, &archived); errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		} else if err != nil {
			return nil, err
		}
		if archived {
			return nil, engine.InvalidCode("validation.supplier_archived", "supplier", "il fornitore è archiviato")
		}
		var appID string
		err := tx.QueryRow(ctx, `select e.id::text from elements e join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
			where (e.id::text = $1 or e.id = element_ref_id($1)) and e.deleted_at is null`, strings.TrimSpace(in.Application)).Scan(&appID)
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
			if err := tx.QueryRow(ctx, `select to_char(current_date, 'YYYY-MM-DD')`).Scan(&starts); err != nil {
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
		var id string
		err = tx.QueryRow(ctx, `insert into supplier_assignments (tenant_id, supplier_id, application_element_id, starts_on, ends_on, note, granted_by)
			values (app_tenant(), $1, $2, $3, $4, $5, nullif($6, '')::uuid) returning id::text`,
			supplierID, appID, st, en, clipText(in.Note, 2000), p.MemberID).Scan(&id)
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
		as, err := scanAssignments(ctx, tx, "where sa.id = $1", id)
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
		var id, supplierID, appID string
		err := tx.QueryRow(ctx, `update supplier_assignments set revoked_at = now(), revoked_by = nullif($2, '')::uuid, revoke_note = $3
			where id::text = $1 and revoked_at is null returning id::text, supplier_id::text, application_element_id::text`,
			r.PathValue("id"), p.MemberID, clipText(in.Note, 2000)).Scan(&id, &supplierID, &appID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		if err := s.supplierAudit(ctx, tx, r, p, "supplier.revoke", supplierID, map[string]any{"assignment": id, "application": appID}); err != nil {
			return nil, err
		}
		as, err := scanAssignments(ctx, tx, "where sa.id = $1", id)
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
			items, err = scanAssignments(r.Context(), tx, "where (sa.application_element_id::text = $1 or sa.application_element_id = element_ref_id($1)) order by sa.revoked_at is not null, sa.ends_on desc", app)
		} else {
			items, err = scanAssignments(r.Context(), tx, "where sa.revoked_at is null and current_date < sa.ends_on order by lower(s.name), lower(e.title)")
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
	rows, err := tx.Query(ctx, "select id::text from perimeter_apps($1::uuid) as id", memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// onlySuppliers: il portale è per le persone dei fornitori; gli altri hanno le viste DevSecOps.
func (s *Server) onlySuppliers(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if p.MemberType != "supplier" {
		writeProblem(w, r, http.StatusForbidden, "perimeter.not_supplier", "il portale è per le persone dei fornitori")
		return false
	}
	return true
}

type supplierApp struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Criticality *string    `json:"criticality"`
	Team        *string    `json:"team"`
	EndsOn      string     `json:"ends_on"`
	Critical    int        `json:"critical"`
	High        int        `json:"high"`
	Medium      int        `json:"medium"`
	Low         int        `json:"low"`
	Overdue     int        `json:"overdue"`
	NextDue     *time.Time `json:"next_due"`
}

func (s *Server) supplierPortal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.onlySuppliers(w, r, p) {
		return
	}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		var name *string
		if err := tx.QueryRow(ctx, `select s.name from supplier_members sm join suppliers s on s.tenant_id = sm.tenant_id and s.id = sm.supplier_id
			where sm.member_id = $1::uuid`, p.MemberID).Scan(&name); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		rows, err := tx.Query(ctx, `
			with apps as (select perimeter_apps($1::uuid) as id),
			ends as (select sa.application_element_id as id, to_char(max(sa.ends_on), 'YYYY-MM-DD') as ends_on
			         from supplier_assignments sa join supplier_members sm on sm.tenant_id = sa.tenant_id and sm.supplier_id = sa.supplier_id
			         where sm.member_id = $1::uuid and sa.revoked_at is null and current_date >= sa.starts_on and current_date < sa.ends_on
			         group by 1)
			select e.id::text, e.ref, e.title, a.criticality, t.name, coalesce(en.ends_on, ''),
			       count(f.id) filter (where f.severity = 'critical')::int, count(f.id) filter (where f.severity = 'high')::int,
			       count(f.id) filter (where f.severity = 'medium')::int, count(f.id) filter (where f.severity = 'low')::int,
			       count(f.id) filter (where f.due_at < now())::int, min(f.due_at)
			from apps join elements e on e.id = apps.id and e.deleted_at is null
			left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
			left join teams t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
			left join ends en on en.id = e.id
			left join findings f on f.tenant_id = e.tenant_id and f.application_element_id = e.id
			     and f.stage in ('open', 'taken', 'in_progress') and f.severity <> 'info'
			group by e.id, e.ref, e.title, a.criticality, t.name, en.ends_on
			order by lower(e.title)`, p.MemberID)
		if err != nil {
			return nil, err
		}
		apps := []supplierApp{}
		for rows.Next() {
			var o supplierApp
			if err := rows.Scan(&o.ID, &o.Key, &o.Title, &o.Criticality, &o.Team, &o.EndsOn, &o.Critical, &o.High, &o.Medium, &o.Low, &o.Overdue, &o.NextDue); err != nil {
				rows.Close()
				return nil, err
			}
			apps = append(apps, o)
		}
		rows.Close()
		return map[string]any{"supplier": name, "applications": apps}, rows.Err()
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
	var n int
	err := tx.QueryRow(ctx, `select count(*) from findings f where f.id::text = any($1::text[])
		and f.application_element_id in (select perimeter_apps($2::uuid))`, ids, memberID).Scan(&n)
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

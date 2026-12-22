package suppliers

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	adminhttp "regia/internal/api/admin"
	devsecopshttp "regia/internal/api/devsecops"
	"regia/internal/api/shared"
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

func (s *Server) supplierRoutes(mux *http.ServeMux) {
	s.supplierSecurityRoutes(mux)
	s.supplierWorkRoutes(mux)
	// Gestione: chi amministra l'organizzazione o DevSecOps.
	mux.HandleFunc("GET /api/v1/suppliers", shared.InTenant(s.listSuppliers))
	mux.HandleFunc("POST /api/v1/suppliers", shared.InTenant(s.createSupplier))
	mux.HandleFunc("GET /api/v1/suppliers/{id}", shared.InTenant(s.getSupplier))
	mux.HandleFunc("PATCH /api/v1/suppliers/{id}", shared.InTenant(s.updateSupplier))
	mux.HandleFunc("POST /api/v1/suppliers/{id}/members", shared.InTenant(s.addSupplierMember))
	mux.HandleFunc("POST /api/v1/suppliers/{id}/assignments", shared.InTenant(s.assignToSupplier))
	mux.HandleFunc("POST /api/v1/supplier-assignments/{id}/revoke", shared.InTenant(s.revokeSupplierAssignment))
	// A chi è affidata un'applicazione (scheda dell'applicazione): chi legge l'organizzazione.
	mux.HandleFunc("GET /api/v1/supplier-assignments", shared.InTenant(s.listSupplierAssignments))
	// Portale del fornitore: solo le persone dei fornitori.
	mux.HandleFunc("GET /api/v1/supplier-portal", shared.InTenant(s.supplierPortal))
	mux.HandleFunc("GET /api/v1/supplier-portal/vulnerabilities", shared.InTenant(s.supplierVulns))
	mux.HandleFunc("GET /api/v1/supplier-portal/vulnerabilities/{id}", shared.InTenant(s.supplierVuln))
	mux.HandleFunc("POST /api/v1/supplier-portal/vulnerabilities/actions", shared.InTenant(s.supplierVulnAction))
}

func canManageSuppliers(p *auth.Principal) bool {
	return p.Can(rbac.TenantAdmin) || p.Can(rbac.DevsecopsAdmin)
}

type supplierAssignment = suppliers.Assignment

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// listSuppliers elenca i fornitori dell'organizzazione. Serve `tenant.admin` o `devsecops.admin`.
func (s *Server) listSuppliers(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := suppliers.List(r.Context(), tx)
		return itemsResponse[suppliers.Row]{Items: items}, err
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

// createSupplier crea un fornitore, con nome (al massimo 120 caratteri, unico) e nota. Serve `tenant.admin` o `devsecops.admin`.
func (s *Server) createSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	var in supplierInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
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
		if err := s.supplierAudit(ctx, tx, r, p, "supplier.create", id, supplierCreateAudit{Name: name}); err != nil {
			return nil, err
		}
		return suppliers.ByID(ctx, tx, id)
	})
}

// getSupplier restituisce un fornitore con le sue persone e i suoi affidamenti. Serve `tenant.admin` o `devsecops.admin`.
func (s *Server) getSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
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
		return supplierDetail{Supplier: sup, People: people, Assignments: as}, nil
	})
}

// updateSupplier modifica nome, nota o archiviazione di un fornitore; i campi non indicati restano come sono.
// Serve `tenant.admin` o `devsecops.admin`. Archiviato, il fornitore perde subito il perimetro; gli affidamenti restano nella storia.
func (s *Server) updateSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	var in supplierInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		id := r.PathValue("id")
		cur, err := suppliers.LockID(ctx, tx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		} else if err != nil {
			return nil, err
		}
		var payload supplierUpdateAudit
		changed := false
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
			payload.Name, changed = name, true
		}
		if in.Note != nil {
			if err := suppliers.SetNote(ctx, tx, cur, clip.TrimmedRunes(*in.Note, 2000)); err != nil {
				return nil, err
			}
			payload.Note, changed = true, true
		}
		if in.Archived != nil {
			// Archiviato, il fornitore perde subito il perimetro (perimeter_apps); gli affidamenti restano nella storia.
			if err := suppliers.SetArchived(ctx, tx, cur, *in.Archived); err != nil {
				return nil, err
			}
			payload.Archived, changed = in.Archived, true
		}
		if changed {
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
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	if p.TokenID != "" {
		shared.WriteProblem(w, r, http.StatusForbidden, "auth.session_required", "operazione non consentita con un token API")
		return
	}
	var in struct {
		Email string `json:"email"`
		Name  string `json:"display_name"`
		Mode  string `json:"mode"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	supplierID := r.PathValue("id")
	var archived bool
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) (err error) {
		archived, err = suppliers.IsArchived(r.Context(), tx, supplierID)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		s.EngineError(w, r, engine.ErrNotFound)
		return
	case err != nil:
		s.EngineError(w, r, err)
		return
	case archived:
		s.EngineError(w, r, engine.InvalidCode("validation.supplier_archived", "supplier", "il fornitore è archiviato"))
		return
	}
	mode := in.Mode
	if mode == "" {
		mode = "invite"
	}
	out, err := s.Administration.Admin.AddMember(r.Context(), shared.AdminActor(r, p), admin.NewMember{Email: in.Email, Name: in.Name, Mode: mode, SupplierID: supplierID})
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	admins := &adminhttp.Server{State: s.State}
	shared.WriteJSON(w, http.StatusCreated, memberAdded{MemberID: out.MemberID, NewAccount: out.NewAccount, Link: admins.LinkView(out.Link),
		Emailed: admins.MailLink(r.Context(), p, out.MemberID, strings.ToLower(strings.TrimSpace(in.Email)), out.Link)})
}

// assignToSupplier affida un'applicazione del catalogo a un fornitore per un periodo (la fine va dopo l'inizio e al massimo un anno dopo; senza `starts_on` parte da oggi).
// Serve `tenant.admin` o `devsecops.admin`; un fornitore archiviato non si può incaricare, e se l'applicazione è già affidata allo stesso fornitore va prima revocato l'affidamento in corso.
func (s *Server) assignToSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	var in struct {
		Application string `json:"application"`
		StartsOn    string `json:"starts_on"`
		EndsOn      string `json:"ends_on"`
		Note        string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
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
		if err := s.supplierAudit(ctx, tx, r, p, "supplier.assign", supplierID, supplierAssignAudit{
			Assignment: id, Application: appID, StartsOn: st.Format(time.DateOnly), EndsOn: en.Format(time.DateOnly)}); err != nil {
			return nil, err
		}
		as, err := suppliers.AssignmentByID(ctx, tx, id)
		if err != nil || len(as) == 0 {
			return nil, err
		}
		return as[0], nil
	})
}

// revokeSupplierAssignment revoca un affidamento a un fornitore, con una nota. Serve `tenant.admin` o `devsecops.admin`.
func (s *Server) revokeSupplierAssignment(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !canManageSuppliers(p) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		id, supplierID, appID, err := suppliers.Revoke(ctx, tx, r.PathValue("id"), p.MemberID, clip.TrimmedRunes(in.Note, 2000))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		if err := s.supplierAudit(ctx, tx, r, p, "supplier.revoke", supplierID, supplierRevokeAudit{Assignment: id, Application: appID}); err != nil {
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
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		app := strings.TrimSpace(r.URL.Query().Get("application"))
		var items []supplierAssignment
		var err error
		if app != "" {
			items, err = suppliers.AssignmentsOfApplication(r.Context(), tx, app)
		} else {
			items, err = suppliers.ActiveAssignments(r.Context(), tx)
		}
		return assignmentsResponse{Items: items, CanManage: canManageSuppliers(p)}, err
	})
}

func (s *Server) supplierAudit(ctx context.Context, tx pgx.Tx, r *http.Request, p *auth.Principal, action, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "supplier", EntityID: id,
		ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r)}, payload)
}

// supplierPortal restituisce la home del portale del fornitore che chiama: il nome del fornitore e le applicazioni del suo perimetro. Solo per i fornitori.
func (s *Server) supplierPortal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		name, err := suppliers.SupplierNameOfMember(ctx, tx, p.MemberID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		apps, err := suppliers.PortalApps(ctx, tx, p.MemberID)
		if err != nil {
			return nil, err
		}
		return portalHome{Supplier: name, Applications: apps}, nil
	})
}

// supplierVulns elenca le vulnerabilità delle applicazioni nel perimetro del fornitore che chiama. Solo per i fornitori.
func (s *Server) supplierVulns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		apps, err := shared.PerimeterOf(r.Context(), tx, p.MemberID)
		if err != nil {
			return nil, err
		}
		fl := devsecopshttp.VulnFilter(r, p)
		fl.Team = "" // i team interni non sono affar suo: si filtra per applicazione
		fl.Scoped, fl.Apps = true, apps
		return s.DevSecOps.ListVulns(r.Context(), tx, shared.SupplierActor(r, p, false), fl)
	})
}

// inPerimeter dice se tutte le vulnerabilità indicate sono di applicazioni del perimetro.
func inPerimeter(ctx context.Context, tx pgx.Tx, memberID string, ids []string) (bool, error) {
	n, err := suppliers.FindingsInPerimeter(ctx, tx, memberID, ids)
	return n == len(ids) && n > 0, err
}

// supplierVuln restituisce una vulnerabilità di un'applicazione del perimetro del fornitore che chiama; le altre applicazioni colpite sono solo quelle del suo perimetro e le eccezioni non si vedono. Solo per i fornitori.
func (s *Server) supplierVuln(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		id := r.PathValue("id")
		ok, err := inPerimeter(ctx, tx, p.MemberID, []string{id})
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.ErrNotFound
		}
		d, err := s.DevSecOps.VulnDetail(ctx, tx, shared.SupplierActor(r, p, false), id)
		if err != nil {
			return nil, err
		}
		// Le altre applicazioni colpite: solo quelle del perimetro. Le eccezioni sono decisioni
		// interne (rischio accettato da chi ne risponde): il fornitore vede lo stato sull'elemento.
		apps, err := shared.PerimeterOf(ctx, tx, p.MemberID)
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

// supplierVulnAction applica a più vulnerabilità del perimetro del fornitore che chiama un'azione fra `take`, `start` e `resolve`.
// Solo per i fornitori; le vulnerabilità critiche le chiude chi fa sicurezza o il referente del team proprietario.
func (s *Server) supplierVulnAction(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.OnlySuppliers(w, r, p) {
		return
	}
	var in devsecops.BulkInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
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
		return s.DevSecOps.BulkAction(r.Context(), tx, shared.SupplierActor(r, p, true), devsecops.BulkInput{IDs: in.IDs, Action: in.Action, Note: in.Note})
	})
}

package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/access"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Revisione degli accessi (docs/sviluppo/revisione-accessi.md): scadenze, campagne su Regia e
// sulle applicazioni del catalogo, conti delle applicazioni. Le regole stanno in
// internal/modules/access e, per scadenze e revoche, in internal/platform/admin.
//
//	PUT  /api/v1/admin/members/{id}/expiry                     scadenza del membro {"access_until"}
//	PUT  /api/v1/admin/role-assignments/{id}/expiry            scadenza di un ruolo dato {"expires_at"}
//	PUT  /api/v1/admin/groups/{id}/members/{member}/expiry     scadenza di un'appartenenza {"expires_at"}
//	GET  /api/v1/admin/expiring?days=                          accessi in scadenza
//	GET  /api/v1/access-reviews                                campagne
//	POST /api/v1/access-reviews                                nuova campagna (bozza)
//	GET  /api/v1/access-reviews/mine                           le mie voci da decidere
//	GET/PATCH/DELETE /api/v1/access-reviews/{ref}              campagna (numero o id)
//	POST /api/v1/access-reviews/{ref}/launch                   lancio
//	POST /api/v1/access-reviews/{ref}/close                    chiusura ed evidenza
//	GET  /api/v1/access-reviews/{ref}/items                    voci (reviewer, decision, outcome, kind, q)
//	POST /api/v1/access-reviews/{ref}/decide                   {"ids", "decision", "note"}
//	POST /api/v1/access-reviews/{ref}/reassign                 {"ids", "reviewer_id"}
//	POST /api/v1/access-reviews/{ref}/apply                    {"ids"}
//	POST /api/v1/access-reviews/{ref}/resolve                  {"ids", "note"}
//	GET  /api/v1/access-reviews/{ref}/export.csv               storico per l'auditor
//	GET  /api/v1/access/applications                           applicazioni con i conti
//	GET  /api/v1/access/applications/{app}/accounts?status=    conti
//	POST /api/v1/access/applications/{app}/accounts?mode=      import (JSON, text/csv o multipart con «file»)
//	GET  /api/v1/access/applications/{app}/history             storico dei conti

// maxAccountsBody: un import di 50.000 conti sta comodo in 20 MB.
const maxAccountsBody = 20 << 20

func (s *Server) accessInit(o Options) {
	s.acc = access.New(o.DB, s.grc, o.BaseURL)
}

// Access è il servizio della revisione degli accessi (per il giro periodico in serve.go).
func (s *Server) Access() *access.Service { return s.acc }

func (s *Server) accessRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/v1/admin/members/{id}/expiry", adminSession(s.adminMemberExpiry))
	mux.HandleFunc("PUT /api/v1/admin/role-assignments/{id}/expiry", adminSession(s.adminAssignmentExpiry))
	mux.HandleFunc("PUT /api/v1/admin/groups/{id}/members/{member}/expiry", adminSession(s.adminGroupMemberExpiry))
	mux.HandleFunc("GET /api/v1/admin/expiring", adminOnly(s.adminExpiring))

	const base = "/api/v1/access-reviews"
	mux.HandleFunc("GET "+base, inTenant(s.accList))
	mux.HandleFunc("POST "+base, sessionTenant(s.accCreate))
	mux.HandleFunc("GET "+base+"/mine", inTenant(s.accMine))
	mux.HandleFunc("GET "+base+"/{ref}", inTenant(s.accGet))
	mux.HandleFunc("PATCH "+base+"/{ref}", sessionTenant(s.accUpdate))
	mux.HandleFunc("DELETE "+base+"/{ref}", sessionTenant(s.accDelete))
	mux.HandleFunc("POST "+base+"/{ref}/launch", sessionTenant(s.accLaunch))
	mux.HandleFunc("POST "+base+"/{ref}/close", sessionTenant(s.accClose))
	mux.HandleFunc("GET "+base+"/{ref}/items", inTenant(s.accItems))
	mux.HandleFunc("POST "+base+"/{ref}/decide", sessionTenant(s.accDecide))
	mux.HandleFunc("POST "+base+"/{ref}/reassign", sessionTenant(s.accReassign))
	mux.HandleFunc("POST "+base+"/{ref}/apply", sessionTenant(s.accApply))
	mux.HandleFunc("POST "+base+"/{ref}/resolve", sessionTenant(s.accResolve))
	mux.HandleFunc("GET "+base+"/{ref}/export.csv", inTenant(s.accExport))

	mux.HandleFunc("GET /api/v1/access/applications", inTenant(s.accApps))
	mux.HandleFunc("GET /api/v1/access/applications/{app}/accounts", inTenant(s.accAccounts))
	mux.HandleFunc("POST /api/v1/access/applications/{app}/accounts", inTenant(s.accImport))
	mux.HandleFunc("GET /api/v1/access/applications/{app}/history", inTenant(s.accHistory))
}

// ---------------------------------------------------------------------
// Scadenze (Persone e accessi)

// expiryBody accetta una data e ora (RFC 3339) o un giorno (fine giornata, ora di Roma), oppure null.
type expiryBody struct {
	AccessUntil *string `json:"access_until"`
	ExpiresAt   *string `json:"expires_at"`
}

var romeTZ = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Rome"); err == nil {
		return l
	}
	return time.UTC
}()

func parseExpiry(v *string) (*time.Time, bool) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil, true
	}
	s := strings.TrimSpace(*v)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return &t, true
	}
	if d, err := time.ParseInLocation(time.DateOnly, s, romeTZ); err == nil {
		t := d.Add(24*time.Hour - time.Second)
		return &t, true
	}
	return nil, false
}

func (s *Server) decodeExpiry(w http.ResponseWriter, r *http.Request, field string) (*time.Time, bool) {
	var in expiryBody
	if !decodeJSON(w, r, &in) {
		return nil, false
	}
	v := in.ExpiresAt
	if field == "access_until" {
		v = in.AccessUntil
	}
	t, ok := parseExpiry(v)
	if !ok {
		problemField(w, r, http.StatusUnprocessableEntity, "validation.access.bad_date", "data non valida", field)
		return nil, false
	}
	return t, true
}

func (s *Server) adminMemberExpiry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	at, ok := s.decodeExpiry(w, r, "access_until")
	if !ok {
		return
	}
	if err := s.adm.admin.SetMemberExpiry(r.Context(), adminActor(r, p), r.PathValue("id"), at); err != nil {
		s.adminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminAssignmentExpiry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	at, ok := s.decodeExpiry(w, r, "expires_at")
	if !ok {
		return
	}
	if err := s.adm.admin.SetAssignmentExpiry(r.Context(), adminActor(r, p), r.PathValue("id"), at); err != nil {
		s.adminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminGroupMemberExpiry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	at, ok := s.decodeExpiry(w, r, "expires_at")
	if !ok {
		return
	}
	if err := s.adm.admin.SetGroupMemberExpiry(r.Context(), adminActor(r, p), r.PathValue("id"), r.PathValue("member"), at); err != nil {
		s.adminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminExpiring(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	items, err := s.adm.admin.ListExpiring(r.Context(), p.TenantID, days)
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ---------------------------------------------------------------------
// Campagne

func (s *Server) accList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.acc.List(r.Context(), tx, actorOf(r, p))
		a := actorOf(r, p)
		// can_see_all: chi non le vede tutte legge solo le campagne con voci sue, e la pagina lo dice.
		return map[string]any{"items": items, "can_manage": a.Has(rbac.AccessReview), "can_see_all": access.CanSeeCampaigns(a)}, err
	})
}

func (s *Server) accCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in access.CampaignInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*access.Campaign, error) {
		return s.acc.Create(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) accGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*access.Campaign, error) {
		return s.acc.Get(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) accUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in access.CampaignInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.Campaign, error) {
		return s.acc.Update(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) accDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.acc.Delete(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) accLaunch(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.Campaign, error) {
		return s.acc.Launch(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) accClose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.Campaign, error) {
		return s.acc.Close(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) accMine(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.acc.Mine(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) accItems(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := access.ItemFilter{Reviewer: q.Get("reviewer"), Decision: q.Get("decision"), Outcome: q.Get("outcome"), Kind: q.Get("kind"), Q: q.Get("q")}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.acc.Items(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), f)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) accDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in access.DecideInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.Result, error) {
		return s.acc.Decide(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) accIDs(w http.ResponseWriter, r *http.Request, p *auth.Principal,
	fn func(context.Context, pgx.Tx, engine.Actor, string, access.IDsInput) (*access.Result, error)) {
	var in access.IDsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.Result, error) {
		return fn(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) accReassign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.accIDs(w, r, p, s.acc.Reassign)
}

func (s *Server) accApply(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.accIDs(w, r, p, s.acc.Apply)
}

func (s *Server) accResolve(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.accIDs(w, r, p, s.acc.Resolve)
}

func (s *Server) accExport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var data []byte
	var name string
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		data, name, err = s.acc.ExportCSV(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"))
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(data)
}

// ---------------------------------------------------------------------
// Conti delle applicazioni

func (s *Server) accApps(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := actorOf(r, p)
		items, err := s.acc.Applications(r.Context(), tx, a)
		return map[string]any{"items": items, "can_import": a.Has(rbac.AccessReview) || a.Has(rbac.AccessImport)}, err
	})
}

func (s *Server) accAccounts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*access.AccountsView, error) {
		return s.acc.Accounts(r.Context(), tx, actorOf(r, p), r.PathValue("app"), r.URL.Query().Get("status"))
	})
}

func (s *Server) accHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.acc.History(r.Context(), tx, actorOf(r, p), r.PathValue("app"))
		return map[string]any{"items": items}, err
	})
}

// accImport riceve i conti come JSON {"mode", "accounts"}, come text/csv nel corpo o come file
// «file» in multipart/form-data. La modalità si può dare anche nella query (?mode=delta).
func (s *Server) accImport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	in := access.ImportInput{Mode: r.URL.Query().Get("mode")}
	source := "api"
	var rowErrors []access.RowError
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	body := http.MaxBytesReader(w, r.Body, maxAccountsBody)
	var csvBody io.Reader
	switch mt {
	case "application/json":
		dec := json.NewDecoder(body)
		dec.DisallowUnknownFields()
		var j access.ImportInput
		if err := dec.Decode(&j); err != nil {
			writeProblem(w, r, http.StatusBadRequest, "request.invalid_json", "JSON non valido")
			return
		}
		in.Accounts = j.Accounts
		if j.Mode != "" {
			in.Mode = j.Mode
		}
	case "text/csv", "text/plain":
		csvBody = body
	case "multipart/form-data":
		if err := r.ParseMultipartForm(maxAccountsBody); err != nil {
			writeProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "manca il file")
			return
		}
		defer f.Close()
		if m := r.FormValue("mode"); m != "" {
			in.Mode = m
		}
		csvBody = f
		source = "csv"
	default:
		writeProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve application/json, text/csv o multipart/form-data")
		return
	}
	if csvBody != nil {
		list, errs, err := access.ParseCSV(csvBody)
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", "file troppo grande")
				return
			}
			s.engineError(w, r, err)
			return
		}
		in.Accounts, rowErrors = list, errs
		if source == "api" && mt == "text/csv" {
			source = "csv"
		}
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.ImportResult, error) {
		res, err := s.acc.ImportAccounts(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("app"), source, in)
		if res != nil && len(rowErrors) > 0 {
			res.Errors = rowErrors
		}
		return res, err
	})
}

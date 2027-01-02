package access

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/access"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/strictjson"
)

// itemsBody è la risposta degli elenchi semplici.
type itemsBody[E any] struct {
	Items []E `json:"items"`
}

func itemsOf[E any](items []E) itemsBody[E] { return itemsBody[E]{Items: items} }

// campaignsBody è l'elenco delle campagne con ciò che la pagina può fare: can_see_all dice se chi legge le vede tutte
// o solo quelle in cui ha voci.
type campaignsBody struct {
	Items     []access.Campaign `json:"items"`
	CanManage bool              `json:"can_manage"`
	CanSeeAll bool              `json:"can_see_all"`
}

type applicationsBody struct {
	Items     []access.AppSummary `json:"items"`
	CanImport bool                `json:"can_import"`
}

// maxAccountsBody: un import di 50.000 conti sta comodo in 20 MB.
const maxAccountsBody = 20 << 20

// AccessInit collega le revisioni degli accessi al servizio GRC per la raccolta delle evidenze.
func (s *Server) AccessInit(o shared.Options) {
	s.AccessService = access.New(o.DB, s.GRC, o.BaseURL)
}

func (s *Server) accessRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/v1/admin/members/{id}/expiry", shared.AdminSession(s.adminMemberExpiry))
	mux.HandleFunc("PUT /api/v1/admin/role-assignments/{id}/expiry", shared.AdminSession(s.adminAssignmentExpiry))
	mux.HandleFunc("PUT /api/v1/admin/groups/{id}/members/{member}/expiry", shared.AdminSession(s.adminGroupMemberExpiry))
	mux.HandleFunc("GET /api/v1/admin/expiring", shared.AdminOnly(s.adminExpiring))

	const base = "/api/v1/access-reviews"
	mux.HandleFunc("GET "+base, shared.InTenant(s.accList))
	mux.HandleFunc("POST "+base, shared.SessionTenant(s.accCreate))
	mux.HandleFunc("GET "+base+"/mine", shared.InTenant(s.accMine))
	mux.HandleFunc("GET "+base+"/{ref}", shared.InTenant(s.accGet))
	mux.HandleFunc("PATCH "+base+"/{ref}", shared.SessionTenant(s.accUpdate))
	mux.HandleFunc("DELETE "+base+"/{ref}", shared.SessionTenant(s.accDelete))
	mux.HandleFunc("POST "+base+"/{ref}/launch", shared.SessionTenant(s.accLaunch))
	mux.HandleFunc("POST "+base+"/{ref}/close", shared.SessionTenant(s.accClose))
	mux.HandleFunc("GET "+base+"/{ref}/items", shared.InTenant(s.accItems))
	mux.HandleFunc("POST "+base+"/{ref}/decide", shared.SessionTenant(s.accDecide))
	mux.HandleFunc("POST "+base+"/{ref}/reassign", shared.SessionTenant(s.accReassign))
	mux.HandleFunc("POST "+base+"/{ref}/apply", shared.SessionTenant(s.accApply))
	mux.HandleFunc("POST "+base+"/{ref}/resolve", shared.SessionTenant(s.accResolve))
	mux.HandleFunc("GET "+base+"/{ref}/export.csv", shared.InTenant(s.accExport))

	mux.HandleFunc("GET /api/v1/access/applications", shared.InTenant(s.accApps))
	mux.HandleFunc("GET /api/v1/access/applications/{app}/accounts", shared.InTenant(s.accAccounts))
	mux.HandleFunc("POST /api/v1/access/applications/{app}/accounts", shared.InTenant(s.accImport))
	mux.HandleFunc("GET /api/v1/access/applications/{app}/history", shared.InTenant(s.accHistory))
}

// expiryBody accetta una data e ora (RFC 3339) o un giorno (fine giornata, ora di Roma), oppure null.
type expiryBody struct {
	AccessUntil *string `json:"access_until"`
	ExpiresAt   *string `json:"expires_at"`
}

func (s *Server) decodeExpiry(w http.ResponseWriter, r *http.Request, field string) (*time.Time, bool) {
	var in expiryBody
	if !shared.DecodeJSON(w, r, &in) {
		return nil, false
	}
	v := in.ExpiresAt
	if field == "access_until" {
		v = in.AccessUntil
	}
	t, ok := shared.ParseExpiry(v)
	if !ok {
		shared.ProblemField(w, r, http.StatusUnprocessableEntity, "validation.access.bad_date", "data non valida", field)
		return nil, false
	}
	return t, true
}

// adminMemberExpiry imposta o toglie (`access_until` nullo) la scadenza dell'accesso di un membro. La data è un istante RFC 3339 o un giorno (fine giornata, ora di Roma). Solo per l'amministratore, con sessione.
func (s *Server) adminMemberExpiry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	at, ok := s.decodeExpiry(w, r, "access_until")
	if !ok {
		return
	}
	if err := s.Administration.Admin.SetMemberExpiry(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), at); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminAssignmentExpiry imposta o toglie (`expires_at` nullo) la scadenza di un ruolo assegnato. La data è un istante RFC 3339 o un giorno (fine giornata, ora di Roma). Solo per l'amministratore, con sessione.
func (s *Server) adminAssignmentExpiry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	at, ok := s.decodeExpiry(w, r, "expires_at")
	if !ok {
		return
	}
	if err := s.Administration.Admin.SetAssignmentExpiry(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), at); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminGroupMemberExpiry imposta o toglie (`expires_at` nullo) la scadenza dell'appartenenza manuale di un membro a un gruppo. La data è un istante RFC 3339 o un giorno (fine giornata, ora di Roma). Solo per l'amministratore, con sessione.
func (s *Server) adminGroupMemberExpiry(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	at, ok := s.decodeExpiry(w, r, "expires_at")
	if !ok {
		return
	}
	if err := s.Administration.Admin.SetGroupMemberExpiry(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), r.PathValue("member"), at); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminExpiring elenca gli accessi con una scadenza nei prossimi `days` giorni, compresi quelli già scaduti dei membri, che restano finché qualcuno non toglie la scadenza. Solo per l'amministratore.
func (s *Server) adminExpiring(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	items, err := s.Administration.Admin.ListExpiring(r.Context(), p.TenantID, days)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOf(items))
}

// accList elenca le campagne di revisione degli accessi: tutte a chi le gestisce o le audita, a un revisore quelle in cui ha voci.
// La risposta dice anche se chi chiama può gestirle (`can_manage`) e se le vede tutte (`can_see_all`).
func (s *Server) accList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.AccessService.List(r.Context(), tx, shared.ActorOf(r, p))
		a := shared.ActorOf(r, p)
		// can_see_all: chi non le vede tutte legge solo le campagne con voci sue, e la pagina lo dice.
		return campaignsBody{Items: items, CanManage: a.Has(rbac.AccessReview), CanSeeAll: access.CanSeeCampaigns(a)}, err
	})
}

// accCreate crea una campagna di revisione degli accessi in bozza.
func (s *Server) accCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in access.CampaignInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*access.Campaign, error) {
		return s.AccessService.Create(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in)
	})
}

// accGet restituisce una campagna di revisione degli accessi.
func (s *Server) accGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*access.Campaign, error) {
		return s.AccessService.Get(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// accUpdate modifica una campagna di revisione degli accessi: tutto se è in bozza; titolo, descrizione, scadenza, promemoria e regola di chiusura se è aperta; niente se è chiusa.
func (s *Server) accUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in access.CampaignInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.Campaign, error) {
		return s.AccessService.Update(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// accDelete cancella una campagna di revisione degli accessi in bozza.
func (s *Server) accDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.AccessService.Delete(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// accLaunch avvia una campagna: fotografa le voci, assegna i revisori e la apre.
func (s *Server) accLaunch(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.Campaign, error) {
		return s.AccessService.Launch(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// accClose chiude una campagna: le voci non decise si mantengono o si revocano secondo la regola della campagna, poi si registra l'evidenza automatica per la conformità.
// Una campagna chiusa non cambia più; le revoche già decise seguono il loro corso.
func (s *Server) accClose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.Campaign, error) {
		return s.AccessService.Close(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// accMine elenca le voci da decidere di chi chiama, nelle campagne aperte.
func (s *Server) accMine(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.AccessService.Mine(r.Context(), tx, shared.ActorOf(r, p))
		return itemsOf(items), err
	})
}

// accItems elenca le voci di una campagna: tutte a chi la gestisce, la audita o segue la conformità, le proprie a un revisore.
// Si filtra con `reviewer`, `decision`, `outcome`, `kind` e `q`.
func (s *Server) accItems(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := access.ItemFilter{Reviewer: q.Get("reviewer"), Decision: q.Get("decision"), Outcome: q.Get("outcome"), Kind: q.Get("kind"), Q: q.Get("q")}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.AccessService.Items(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), f)
		return itemsOf(items), err
	})
}

// accDecide registra la decisione del revisore (o di chi gestisce la campagna) su una voce; una revoca si applica subito se si può.
func (s *Server) accDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in access.DecideInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.Result, error) {
		return s.AccessService.Decide(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) accIDs(w http.ResponseWriter, r *http.Request, p *auth.Principal,
	fn func(context.Context, pgx.Tx, engine.Actor, string, access.IDsInput) (*access.Result, error)) {
	var in access.IDsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.Result, error) {
		return fn(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// accReassign cambia il revisore delle voci indicate ancora da decidere. Lo fa chi gestisce la campagna.
func (s *Server) accReassign(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.accIDs(w, r, p, s.AccessService.Reassign)
}

// accApply riprova ad applicare le revoche indicate rimaste da applicare, con i permessi di chi gestisce la campagna. Vale anche a campagna chiusa.
func (s *Server) accApply(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.accIDs(w, r, p, s.AccessService.Apply)
}

// accResolve segna come eseguite, con una nota, le revoche fatte fuori da Regia: nell'IdP o nell'applicazione. Lo fa chi gestisce la campagna o il revisore della voce.
func (s *Server) accResolve(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.accIDs(w, r, p, s.AccessService.Resolve)
}

// accExport scarica come file CSV lo storico della campagna per l'auditor: una riga per voce, con decisione ed esito.
func (s *Server) accExport(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var data []byte
	var name string
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		data, name, err = s.AccessService.ExportCSV(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(data)
}

// accApps elenca le applicazioni del catalogo con i loro conti: tutte a chi gestisce o audita, quelle del proprio team a un responsabile.
// La risposta dice anche se chi chiama può importare i conti (`can_import`).
func (s *Server) accApps(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		items, err := s.AccessService.Applications(r.Context(), tx, a)
		return applicationsBody{Items: items, CanImport: a.Has(rbac.AccessReview) || a.Has(rbac.AccessImport)}, err
	})
}

// accAccounts restituisce i conti di un'applicazione, a pagine se si chiede `limit`; `status` sceglie tra attivi, rimossi o tutti,
// `q` cerca, `signal` prende un segnale (privileged, suspended, unmatched, dormant, requested), `sort` ordina (name, last_login, removed; con «-» davanti, decrescente).
func (s *Server) accAccounts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := access.AccountFilter{Status: q.Get("status"), Q: q.Get("q"), Signal: q.Get("signal")}
	f.Sort, f.Desc = shared.SortParam(r)
	f.Limit, f.Offset = shared.PageParams(r)
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*access.AccountsView, error) {
		return s.AccessService.Accounts(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("app"), f)
	})
}

// accHistory restituisce lo storico dei conti di un'applicazione, dal più recente.
func (s *Server) accHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.AccessService.History(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("app"))
		return itemsOf(items), err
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
		var j access.ImportInput
		if err := strictjson.Decode(body, &j); err != nil {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_json", "JSON non valido")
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
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "corpo multipart non valido")
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_multipart", "manca il file")
			return
		}
		defer f.Close()
		if m := r.FormValue("mode"); m != "" {
			in.Mode = m
		}
		csvBody = f
		source = "csv"
	default:
		shared.WriteProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve application/json, text/csv o multipart/form-data")
		return
	}
	if csvBody != nil {
		list, errs, err := access.ParseCSV(csvBody)
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", "file troppo grande")
				return
			}
			s.EngineError(w, r, err)
			return
		}
		in.Accounts, rowErrors = list, errs
		if source == "api" && mt == "text/csv" {
			source = "csv"
		}
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*access.ImportResult, error) {
		res, err := s.AccessService.ImportAccounts(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("app"), source, in)
		if res != nil && len(rowErrors) > 0 {
			res.Errors = rowErrors
		}
		return res, err
	})
}

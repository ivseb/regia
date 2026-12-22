package devsecops

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/devsecops"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) policyRoutes(mux *http.ServeMux) {
	const b = "/api/v1/devsecops"
	mux.HandleFunc("GET "+b+"/policy", shared.InTenant(s.polGet))
	mux.HandleFunc("PUT "+b+"/policy", shared.InTenant(s.polSave))
	mux.HandleFunc("POST "+b+"/policy/impact", shared.InTenant(s.polImpact))
	mux.HandleFunc("GET "+b+"/policy/diff", shared.InTenant(s.polDiff))
	mux.HandleFunc("GET "+b+"/policy/versions", shared.InTenant(s.polVersions))
	mux.HandleFunc("GET "+b+"/policy/versions/{n}", shared.InTenant(s.polVersion))
	mux.HandleFunc("GET "+b+"/adherence", shared.InTenant(s.polAdherence))
	mux.HandleFunc("GET "+b+"/elements/{ref}/pipeline", shared.InTenant(s.polPipeline))
	mux.HandleFunc("GET "+b+"/applications/{id}/adoption", shared.InTenant(s.polAdoptionOptions))
	mux.HandleFunc("POST "+b+"/applications/{id}/adoption/sync", shared.InTenant(s.polAdoptionSync))
	mux.HandleFunc("GET "+b+"/adoption/repositories", shared.InTenant(s.polAdoptionRepos))
	mux.HandleFunc("POST "+b+"/adoption/preview", shared.InTenant(s.polAdoptionPreview))
	mux.HandleFunc("POST "+b+"/adoption/download", shared.InTenant(s.polAdoptionDownload))
	mux.HandleFunc("POST "+b+"/adoption/pull-request", shared.InTenant(s.polAdoptionPR))
}

// polJSON è tenantJSON con gli errori della politica (problemi di validazione).
func polJSON[T any](s *Server, w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (T, error)) {
	var out T
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly}, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	if err != nil {
		var ve *devsecops.ValidationError
		if errors.As(err, &ve) {
			shared.WriteProblemDetails(w, r, shared.Problem{Status: http.StatusUnprocessableEntity, Detail: ve.Error(), Code: "policy.invalid", Problems: ve.Problems})
			return
		}
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, status, out)
}

// polGet legge la politica DevSecOps in vigore (o quella di partenza, se non ne è mai stata salvata una) con i
// campi selezionabili; con summary=1 senza lo storico delle versioni.
func (s *Server) polGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	polJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.PolicyState(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.URL.Query().Get("summary") != "1")
	})
}

// polVersions elenca le versioni salvate della politica DevSecOps, a pagine.
func (s *Server) polVersions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	polJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		page := historyPage(r)
		if page == nil {
			page = &devsecops.HistoryPage{}
		}
		items, err := s.DevSecOps.PolicyVersions(r.Context(), tx, shared.ActorOf(r, p), page)
		return historyResult(items, page), err
	})
}

// polSave salva una nuova versione della politica DevSecOps se la definizione è diversa dalla corrente. Se non
// è valida risponde 422 con l'elenco dei problemi.
func (s *Server) polSave(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.PolicyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	polJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.SavePolicy(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// polImpact confronta la politica salvata con una bozza (definition) e dice quante applicazioni e servizi
// cambierebbero stato, senza salvare.
func (s *Server) polImpact(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Definition devsecops.PolicyDef `json:"definition"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	polJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.PolicyImpact(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), in.Definition)
	})
}

// polDiff confronta due versioni della politica: to è obbligatorio, from è facoltativo (0 o assente: tutto è
// nuovo).
func (s *Server) polDiff(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	a, _ := strconv.Atoi(r.URL.Query().Get("from"))
	b, err := strconv.Atoi(r.URL.Query().Get("to"))
	if err != nil || b < 1 || a < 0 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "servono le versioni from (facoltativa) e to")
		return
	}
	polJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ch, err := s.DevSecOps.PolicyDiff(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), a, b)
		return diffOut{Changes: ch, From: a, To: b}, err
	})
}

// polVersion legge una versione della politica DevSecOps per numero.
func (s *Server) polVersion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "numero di versione non valido")
		return
	}
	polJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.PolicyVersionOf(r.Context(), tx, shared.ActorOf(r, p), n)
	})
}

// polAdherence calcola l'aderenza del portafoglio alla politica DevSecOps.
func (s *Server) polAdherence(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	polJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Adherence(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
	})
}

// polPipeline: la scheda «Pipeline» di un'applicazione o di un asset, con l'elenco guidato
// «cosa manca» completato con ciò che sa il connettore GitHub.
func (s *Server) polPipeline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var v *devsecops.PipelineView
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		v, err = s.DevSecOps.PipelineOf(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	ids := make([]string, len(v.Applications))
	for i, a := range v.Applications {
		ids[i] = a.Application.ID
	}
	adoptions := map[string][]ghconn.AdoptionPR{}
	if s.GitHub != nil {
		brief, err := s.GitHub.AdoptionSummary(r.Context(), p.TenantID, ids)
		if err != nil {
			s.Internal(w, r, err)
			return
		}
		adoptions = brief.Adoptions
		for i := range v.Applications {
			a := &v.Applications[i]
			a.Items = append(a.Items, connectorItems(brief, adoptions[a.Application.ID], a.Items)...)
		}
		s.GitHub.RefreshAdoptionsAsync(p.TenantID, ids)
	}
	shared.WriteJSON(w, http.StatusOK, adoptionsOut{Adoptions: adoptions, Pipeline: v})
}

// connectorItems sono le voci dell'elenco guidato che dipendono da GitHub.
func connectorItems(b *ghconn.AdoptionBrief, prs []ghconn.AdoptionPR, existing []devsecops.ChecklistItem) []devsecops.ChecklistItem {
	var out []devsecops.ChecklistItem
	add := func(key, label, state, detail, action string) {
		out = append(out, devsecops.ChecklistItem{Key: key, Label: label, State: state, Detail: detail, Action: action})
	}
	if b.Integrations == 0 {
		add("github", "GitHub è collegato a Regia", "todo", "Nessuna integrazione GitHub attiva: serve per leggere i repository e aprire le pull request.", "github")
	} else {
		add("github", "GitHub è collegato a Regia", "ok", fmt.Sprintf("%d integrazioni attive.", b.Integrations), "")
	}
	if !b.Templates {
		add("template", "I template della pipeline sono configurati", "todo", "Nessun profilo ha template di adozione: si configurano da Politica della pipeline → Adozione.", "template")
	} else {
		add("template", "I template della pipeline sono configurati", "ok", "", "")
	}
	if len(prs) > 0 {
		pr := prs[0]
		switch pr.State {
		case "open":
			add("pr", "La pull request di adozione è unita", "info", fmt.Sprintf("#%d su %s è aperta, in attesa di revisione.", pr.Number, pr.Repository), "")
		case "merged":
			add("pr", "La pull request di adozione è unita", "ok", fmt.Sprintf("#%d su %s è stata unita.", pr.Number, pr.Repository), "")
		default:
			add("pr", "La pull request di adozione è unita", "todo", fmt.Sprintf("#%d su %s è stata chiusa senza essere unita.", pr.Number, pr.Repository), "propose")
		}
	}
	return out
}

// requireConfigure: l'adozione è di chi gestisce il catalogo o l'organizzazione.
func (s *Server) requireConfigure(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if !devsecops.CanConfigure(shared.ActorOf(r, p)) {
		shared.WriteProblem(w, r, http.StatusForbidden, "auth.forbidden", "serve il permesso di configurare DevSecOps (devsecops.admin) o l'amministrazione")
		return false
	}
	if s.GitHub == nil {
		shared.WriteProblem(w, r, http.StatusServiceUnavailable, "github.unavailable", "il connettore GitHub non è attivo")
		return false
	}
	return true
}

// polAdoptionOptions elenca le fonti, i repository candidati e le pull request di adozione di un'applicazione.
// Serve poter configurare DevSecOps.
func (s *Server) polAdoptionOptions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.requireConfigure(w, r, p) {
		return
	}
	o, err := s.GitHub.AdoptionOptions(r.Context(), p.TenantID, r.PathValue("id"))
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, o)
}

// polAdoptionSync rilegge da GitHub lo stato delle pull request di adozione di un'applicazione e restituisce
// le adozioni aggiornate e quante ne ha controllate. Serve poter configurare DevSecOps.
func (s *Server) polAdoptionSync(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.requireConfigure(w, r, p) {
		return
	}
	n, err := s.GitHub.SyncAdoptions(r.Context(), p.TenantID, r.PathValue("id"), true)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	list, err := s.GitHub.AdoptionSummary(r.Context(), p.TenantID, []string{r.PathValue("id")})
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, checkedOut{Adoptions: list.Adoptions[r.PathValue("id")], Checked: n})
}

// polAdoptionRepos cerca tra i repository scoperti (parametro q) per sceglierne uno non ancora associato
// all'applicazione. Serve poter configurare DevSecOps.
func (s *Server) polAdoptionRepos(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.requireConfigure(w, r, p) {
		return
	}
	items, err := s.GitHub.RepositorySearch(r.Context(), p.TenantID, r.URL.Query().Get("q"))
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, itemsOut{Items: items})
}

// polAdoptionPreview genera i file della pipeline per un repository e ne mostra la differenza con quello che
// c'è, senza scrivere. Serve poter configurare DevSecOps.
func (s *Server) polAdoptionPreview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.AdoptionInput
	if !shared.DecodeJSON(w, r, &in) || !s.requireConfigure(w, r, p) {
		return
	}
	pv, err := s.GitHub.PreviewAdoption(r.Context(), p.TenantID, in)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, pv)
}

// polAdoptionDownload: i file generati in un archivio zip, per chi non dà alla App i
// permessi di scrittura o per aprire la pull request a mano.
func (s *Server) polAdoptionDownload(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.AdoptionInput
	if !shared.DecodeJSON(w, r, &in) || !s.requireConfigure(w, r, p) {
		return
	}
	files, err := s.GitHub.AdoptionFiles(r.Context(), p.TenantID, in)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		fw, err := zw.Create(f.Path)
		if err != nil {
			s.Internal(w, r, err)
			return
		}
		_, _ = fw.Write([]byte(f.Content))
	}
	if err := zw.Close(); err != nil {
		s.Internal(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="pipeline-`+safeName(in.ApplicationID)+`.zip"`)
	_, _ = w.Write(buf.Bytes())
}

func safeName(s string) string {
	if len(s) > 8 {
		s = s[:8]
	}
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, strings.ToLower(s))
}

// polAdoptionPR crea un ramo, vi scrive i file della pipeline e apre la pull request di adozione (201). Non fa
// commit sul ramo principale e non unisce niente. Serve poter configurare DevSecOps.
func (s *Server) polAdoptionPR(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in ghconn.AdoptionInput
	if !shared.DecodeJSON(w, r, &in) || !s.requireConfigure(w, r, p) {
		return
	}
	pr, err := s.GitHub.OpenAdoptionPR(r.Context(), ghActor(r, p), in)
	if err != nil {
		s.ghError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, pr)
}

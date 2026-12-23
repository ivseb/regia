package devsecops

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
)

func (s *Server) postureRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/posture", shared.InTenant(s.posture))
	mux.HandleFunc("GET /api/v1/devsecops/fleet", shared.InTenant(s.fleet))
	mux.HandleFunc("GET /api/v1/devsecops/posture/library", shared.InTenant(s.postureLibrary))
	mux.HandleFunc("GET /api/v1/devsecops/posture/monthly", shared.InTenant(s.postureMonthly))
	mux.HandleFunc("PUT /api/v1/devsecops/posture/monthly", shared.InTenant(s.postureSetMonthly))
	mux.HandleFunc("POST /api/v1/devsecops/posture/asks", shared.InTenant(s.postureAsk))
	mux.HandleFunc("POST /api/v1/devsecops/posture/asks/{id}/answer", shared.InTenant(s.postureAnswer))
	mux.HandleFunc("GET /api/v1/devsecops/actions", shared.InTenant(s.actions))
	mux.HandleFunc("POST /api/v1/devsecops/actions/decisions", shared.InTenant(s.actionSetAside))
	mux.HandleFunc("POST /api/v1/devsecops/actions/{id}/steps", shared.InTenant(s.actionStep))
	mux.HandleFunc("POST /api/v1/devsecops/posture/installs/{id}/seen", shared.InTenant(s.postureSeen))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/closures/{kind}/{id}/decision", shared.InTenant(s.vulnConfirmClosure))
	mux.HandleFunc("POST /api/v1/devsecops/vuln/exceptions/{id}/decision", shared.InTenant(s.vulnDecideException))
}

// posture restituisce la sintesi della sicurezza. Si restringe con `area`, `supplier` («-» per ciò che si sviluppa in casa), `days` (il periodo) e `application`; `scope=all` guarda tutte le applicazioni invece delle sole importanti, `mine=1` quelle dei team di chi chiede. Chi non legge le vulnerabilità ha solo quelle di cui è referente.
func (s *Server) posture(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := devsecops.PostureFilter{Area: q.Get("area"), Supplier: q.Get("supplier"), Everything: q.Get("scope") == "all", Application: q.Get("application"), Mine: q.Get("mine") == "1"}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if v := q.Get("days"); v != "" {
			var err error
			if f.Days, err = strconv.Atoi(v); err != nil || f.Days <= 0 {
				return nil, engine.InvalidValue("days", "il periodo è un numero di giorni")
			}
		}
		if f.Area != "" && !engine.IsUUID(f.Area) {
			return nil, engine.InvalidValue("area", "area sconosciuta")
		}
		return s.DevSecOps.SecurityPosture(r.Context(), tx, shared.ActorOf(r, p), f)
	})
}

// fleet restituisce le applicazioni con da dove si raggiungono, che cosa correggere ed entro quando, e come stanno in ogni ambiente, dalla più urgente. `application` ne chiede una sola, `mine=1` quelle dei team di chi chiede: chi non legge le vulnerabilità ha solo quelle di cui è referente.
func (s *Server) fleet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := devsecops.PostureFilter{Everything: true, Application: q.Get("application"), Mine: q.Get("mine") == "1"}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Applications(r.Context(), tx, shared.ActorOf(r, p), f)
	})
}

// postureLibrary dice dove si usa una libreria (`q`, parte del nome; `version` esatta facoltativa) e quali applicazioni non hanno un inventario che permetta di dirlo.
func (s *Server) postureLibrary(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.WhereIsLibrary(r.Context(), tx, shared.ActorOf(r, p), q.Get("q"), q.Get("version"))
	})
}

// postureAsk manda una domanda a chi risponde dell'applicazione; ripetuta senza risposta è un sollecito, al massimo uno al giorno.
func (s *Server) postureAsk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.SecurityAskInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.AskOwner(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

type postureAnswerIn struct {
	Answer string `json:"answer"`
}

type postureSeenIn struct {
	Note string `json:"note"`
}

// postureAnswer registra la risposta a una domanda della sicurezza e avvisa chi l'ha fatta.
func (s *Server) postureAnswer(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in postureAnswerIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !engine.IsUUID(r.PathValue("id")) {
			return nil, engine.ErrNotFound
		}
		return okOut{OK: true}, s.DevSecOps.Answer(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Answer)
	})
}

// actions restituisce ciò che è stato chiesto sulle applicazioni e com'è andata: le richieste della sicurezza, i rischi da accettare, i problemi dichiarati non contare e ciò che si è fatto partire negli ultimi 30 giorni. `application` ne guarda una sola, `mine=1` quelle dei team di chi chiede: chi non legge le vulnerabilità ha solo quelle di cui è referente.
func (s *Server) actions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := devsecops.PostureFilter{Everything: true, Application: q.Get("application"), Mine: q.Get("mine") == "1"}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Actions(r.Context(), tx, shared.ActorOf(r, p), f)
	})
}

// actionSetAside dice di non correggere adesso i problemi gravi di una libreria (o di un `problem`): `accept` chiede di accettare il rischio fino a `until`, `not_ours` dichiara che qui non contano (`justification`). `pending` dice se deve ancora rispondere qualcun altro.
func (s *Server) actionSetAside(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.SetAsideInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.SetAside(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// actionStep fa avanzare una richiesta della sicurezza. Chi risponde dell'applicazione: `take` la prende in carico, `done` è fatta, `time` chiede più tempo (`until`, `note`). La sicurezza: `grant` e `refuse` rispondono sul tempo, `seen` prende atto della risposta, `withdraw` la ritira. Che sia corretta lo dice il controllo successivo, che la chiude o la rimanda indietro.
func (s *Server) actionStep(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ActionStepInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !engine.IsUUID(r.PathValue("id")) {
			return nil, engine.ErrNotFound
		}
		return okOut{OK: true}, s.DevSecOps.ActionStep(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// postureSeen registra che la sicurezza ha preso visione di una versione uscita senza il via libera.
func (s *Server) postureSeen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in postureSeenIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !engine.IsUUID(r.PathValue("id")) {
			return nil, engine.ErrNotFound
		}
		return okOut{OK: true}, s.DevSecOps.SeenInstall(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

// vulnDecideException risponde a chi chiede di accettare un rischio. Chi accetta può anticipare la scadenza con `until`, mai allungarla; chi rifiuta spiega perché.
func (s *Server) vulnDecideException(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.WaiverAnswerInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !engine.IsUUID(r.PathValue("id")) {
			return nil, engine.ErrNotFound
		}
		return s.DevSecOps.DecideWaiver(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// postureMonthly dice se chi guarda riceve il report ogni mese, e con quali filtri.
func (s *Server) postureMonthly(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.MonthlyReport(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// postureSetMonthly accende o spegne l'avviso mensile del report, con i filtri di `query`.
func (s *Server) postureSetMonthly(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.MonthlySubscription
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return okOut{OK: true}, s.DevSecOps.SetMonthlyReport(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

type closureDecisionIn struct {
	Accept bool   `json:"accept"`
	Note   string `json:"note"`
}

// vulnConfirmClosure registra la risposta della seconda persona su un «non ci riguarda» (`statement`) o un falso positivo (`false_positive`): se conferma il problema smette di contare, altrimenti resta da correggere e il motivo è obbligatorio.
func (s *Server) vulnConfirmClosure(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in closureDecisionIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return okOut{OK: true}, s.DevSecOps.ConfirmClosure(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("kind"), r.PathValue("id"), in.Accept, in.Note)
	})
}

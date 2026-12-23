package devsecops

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai/reach"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) reachRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/reach", shared.InTenant(s.reachMap))
	mux.HandleFunc("GET /api/v1/devsecops/reach/missing", shared.InTenant(s.reachMissing))
	mux.HandleFunc("POST /api/v1/devsecops/reach/missing", shared.InTenant(s.reachDescribe))
	mux.HandleFunc("POST /api/v1/devsecops/reach/differences", shared.InTenant(s.reachSettle))
	mux.HandleFunc("GET /api/v1/devsecops/reach/sheet", shared.InTenant(s.reachSheet))
	mux.HandleFunc("POST /api/v1/devsecops/reach/sheet", shared.InTenant(s.reachFillSheet))
	mux.HandleFunc("GET /api/v1/devsecops/platforms", shared.InTenant(s.platformList))
	mux.HandleFunc("POST /api/v1/devsecops/platforms", shared.InTenant(s.platformSave))
	mux.HandleFunc("PUT /api/v1/devsecops/platforms/{id}", shared.InTenant(s.platformSave))
	mux.HandleFunc("DELETE /api/v1/devsecops/platforms/{id}", shared.InTenant(s.platformArchive))
	mux.HandleFunc("POST /api/v1/devsecops/platforms/{id}/merge", shared.InTenant(s.platformMerge))
	mux.HandleFunc("GET /api/v1/devsecops/protections", shared.InTenant(s.protectionList))
	mux.HandleFunc("POST /api/v1/devsecops/protections", shared.InTenant(s.protectionSave))
	mux.HandleFunc("PUT /api/v1/devsecops/protections/{id}", shared.InTenant(s.protectionSave))
	mux.HandleFunc("DELETE /api/v1/devsecops/protections/{id}", shared.InTenant(s.protectionArchive))
	mux.HandleFunc("POST /api/v1/devsecops/protections/{id}/verify", shared.InTenant(s.protectionVerify))
	mux.HandleFunc("POST /api/v1/devsecops/protections/{id}/blocks", shared.InTenant(s.protectionBlock))
	mux.HandleFunc("POST /api/v1/ai/reach-advice", shared.InTenant(s.aiReachAdvice))
}

type savedOut struct {
	ID string `json:"id"`
}

type countOut struct {
	Count int `json:"count"`
}

// reachMap restituisce ciò che si raggiunge da Internet: le applicazioni da cui si può entrare con quelle a cui portano, le altre con un problema grave, e quanto è urgente ognuna con il perché. Accetta i filtri della sintesi (`area`, `supplier`, `scope=all`, `mine=1`) e `platform`, il nome di una piattaforma.
func (s *Server) reachMap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := devsecops.PostureFilter{Area: q.Get("area"), Supplier: q.Get("supplier"), Everything: q.Get("scope") == "all", Mine: q.Get("mine") == "1"}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if f.Area != "" && !engine.IsUUID(f.Area) {
			return nil, engine.InvalidValue("area", "area sconosciuta")
		}
		return s.DevSecOps.ReachableFromInternet(r.Context(), tx, shared.ActorOf(r, p), f, q.Get("platform"))
	})
}

// reachMissing elenca le installazioni di cui non si sa da dove si raggiungono o dove girano, raggruppate con una proposta da confermare. Guarda la produzione; `scope=all` tutti gli ambienti.
func (s *Server) reachMissing(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.ToDescribe(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("scope") == "all")
	})
}

// reachDescribe descrive più installazioni insieme: da dove si raggiungono (solo dove manca) e su quale piattaforma girano.
func (s *Server) reachDescribe(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.DescribeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		n, err := s.DevSecOps.Describe(r.Context(), tx, shared.ActorOf(r, p), in)
		return countOut{Count: n}, err
	})
}

// reachSettle risponde a ciò che la pipeline dice di diverso su dove gira un'applicazione o da dove si raggiunge: con `accept` vale quello che dice la pipeline, altrimenti resta com'è finché la pipeline non dice altro. `key` è quella della differenza mostrata: le installazioni per cui nel frattempo è cambiata si saltano.
func (s *Server) reachSettle(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.SettleInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		n, err := s.DevSecOps.Settle(r.Context(), tx, shared.ActorOf(r, p), in)
		return countOut{Count: n}, err
	})
}

// platformMerge unisce una piattaforma a un'altra (`into`): sono la stessa con due nomi. Ciò che ci gira e le protezioni passano all'altra, e il nome tolto resta valido per le pipeline.
func (s *Server) platformMerge(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.MergeInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return okOut{OK: true}, s.DevSecOps.MergePlatform(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// reachSheet dà le righe del foglio di calcolo da compilare: ogni installazione visibile con ciò che si sa già.
func (s *Server) reachSheet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Sheet(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// Un foglio con il massimo delle righe ammesse sta largo in questo limite.
const maxSheetBody = 8 << 20

// reachFillSheet legge le righe del foglio compilato e dice che cosa cambierebbe, quali righe non si possono usare e quali piattaforme nascerebbero. Con `confirm` lo scrive. Una cella vuota non cambia niente.
func (s *Server) reachFillSheet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.SheetInput
	if !shared.DecodeJSONLimit(w, r, &in, maxSheetBody) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.FillFromSheet(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// platformList elenca le piattaforme su cui girano le applicazioni, con quante ne ospita ognuna.
func (s *Server) platformList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Platforms(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// platformSave crea una piattaforma o, con l'identificativo nel percorso, la cambia.
func (s *Server) platformSave(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.PlatformInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		id, err := s.DevSecOps.SavePlatform(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
		return savedOut{ID: id}, err
	})
}

// platformArchive toglie una piattaforma dagli elenchi, se non ci gira più niente.
func (s *Server) platformArchive(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return okOut{OK: true}, s.DevSecOps.ArchivePlatform(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// protectionList elenca ciò che sta davanti alle applicazioni, dice se oggi vale e quali problemi ferma.
func (s *Server) protectionList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.DevSecOps.Protections(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// protectionSave crea una protezione o, con l'identificativo nel percorso, la cambia, e ricalcola le scadenze che ne dipendono.
func (s *Server) protectionSave(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.ProtectionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		id, err := s.DevSecOps.SaveProtection(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
		return savedOut{ID: id}, err
	})
}

// protectionArchive toglie una protezione: i rischi accettati che contavano su di lei tornano da decidere.
func (s *Server) protectionArchive(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return okOut{OK: true}, s.DevSecOps.ArchiveProtection(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// protectionVerify registra che la protezione è stata provata, e come.
func (s *Server) protectionVerify(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.VerifyInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return okOut{OK: true}, s.DevSecOps.VerifyProtection(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// protectionBlock dice che la protezione ferma un problema (`stops`), o che non lo ferma più.
func (s *Server) protectionBlock(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.BlockInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return okOut{OK: true}, s.DevSecOps.SetBlock(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

type reachAdviceIn struct {
	Application string `json:"application"`
}

// aiReachAdvice fa spiegare all'AI, in parole semplici, che cosa rischia un'applicazione e da dove partire. I fatti li raccoglie il server con la visibilità di chi chiede; non escono indirizzi né nomi di persone.
func (s *Server) aiReachAdvice(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in reachAdviceIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var facts reach.Facts
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Member: p.MemberID}, func(tx pgx.Tx) error {
		if s.DevSecOps == nil {
			return engine.ErrNotFound
		}
		a, leads, err := s.DevSecOps.ReachOf(r.Context(), tx, shared.ActorOf(r, p), in.Application)
		if err != nil {
			return err
		}
		facts = reachFacts(a, leads)
		return nil
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	res, err := reach.Explain(r.Context(), s.Assistant, s.DB, p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), facts)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

func reachFacts(a *devsecops.ReachApp, leads []string) reach.Facts {
	f := reach.Facts{Application: a.Application.Title, Reach: a.Reach, Unknown: a.Unknown, Data: a.Data, Important: a.Application.Important,
		Priority: a.Priority, Why: a.Why, Grave: a.Grave, Platforms: a.Platforms, Protections: a.Protections, Idle: a.Idle, Via: a.Via, LeadsTo: leads,
		Supplier: a.Application.Supplier}
	for _, p := range a.Problems {
		f.Problems = append(f.Problems, reach.Problem{Name: p.CVE, Summary: p.Summary, Component: p.Package, FixedIn: p.FixedIn, Exploited: p.Kev, Shielded: p.Shielded, Open: p.Open})
	}
	return f
}

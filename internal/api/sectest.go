package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/requirements"
	"regia/internal/modules/sectest"
	"regia/internal/platform/auth"
)

// Test di sicurezza pianificati (docs/security-testing.md): pentest, DAST, revisione del codice, audit; lista di
// controllo della preparazione, rilievi in blocco, verifica in blocco dei requisiti coperti, scadenze secondo la
// criticità. Fa parte del modulo «devsecops».
//
//	POST /api/v1/security-tests                        richiede un test (nasce «Richiesto»)
//	GET  /api/v1/security-tests?application=&kind=&stage=&project=
//	GET  /api/v1/security-tests/due?within=60&kind=    scaduti e in scadenza per applicazione
//	POST /api/v1/security-tests/book                   prenota dal elenco delle scadenze
//	GET|PUT /api/v1/security-tests/config              lista di partenza, anticipo, preavviso e cadenza
//	POST /api/v1/security-tests/setup                  prepara il tipo in un tenant esistente
//	GET|PUT /api/v1/security-tests/{ref}               dettaglio e modifica (esito, rapporto, finestra…)
//	POST /api/v1/security-tests/{ref}/transitions      cambio di fase {to, comment}
//	GET|POST /api/v1/security-tests/{ref}/checklist    voci della preparazione (POST aggiunge una voce)
//	PUT  /api/v1/security-tests/{ref}/checklist/{n}    spunta o cambia una voce
//	DELETE /api/v1/security-tests/{ref}/checklist/{n}  toglie una voce
//	GET|POST /api/v1/security-tests/{ref}/findings     rilievi (POST: più rilievi in una volta)
//	POST /api/v1/security-tests/{ref}/verify           verifica in blocco dei requisiti coperti (anche dry_run)
//	POST /api/v1/elements/{ref}/requirements/bulk      azioni in blocco sui requisiti: accept | ready

// Sectest è il servizio dei test di sicurezza (per il job di cadenza in cmd/regia).
func (s *Server) Sectest() *sectest.Service { return s.sec }

func (s *Server) sectestInit(o Options) {
	if o.Engine == nil || s.req == nil || s.dso == nil {
		return
	}
	s.sec = sectest.Register(o.Engine, s.req, s.dso)
}

func (s *Server) sectestRoutes(mux *http.ServeMux) {
	const base = "/api/v1/security-tests"
	mux.HandleFunc("POST "+base, inTenant(s.secCreate))
	mux.HandleFunc("GET "+base, inTenant(s.secList))
	mux.HandleFunc("GET "+base+"/due", inTenant(s.secDue))
	mux.HandleFunc("POST "+base+"/book", inTenant(s.secBook))
	mux.HandleFunc("GET "+base+"/config", inTenant(s.secConfig))
	mux.HandleFunc("PUT "+base+"/config", inTenant(s.secSaveConfig))
	mux.HandleFunc("POST "+base+"/setup", inTenant(s.secSetup))
	mux.HandleFunc("GET "+base+"/{ref}", inTenant(s.secGet))
	mux.HandleFunc("PUT "+base+"/{ref}", inTenant(s.secUpdate))
	mux.HandleFunc("PATCH "+base+"/{ref}", inTenant(s.secUpdate))
	mux.HandleFunc("POST "+base+"/{ref}/transitions", inTenant(s.secTransition))
	mux.HandleFunc("GET "+base+"/{ref}/checklist", inTenant(s.secChecklist))
	mux.HandleFunc("POST "+base+"/{ref}/checklist", inTenant(s.secChecklistAdd))
	mux.HandleFunc("PUT "+base+"/{ref}/checklist/{n}", inTenant(s.secChecklistItem))
	mux.HandleFunc("DELETE "+base+"/{ref}/checklist/{n}", inTenant(s.secChecklistRemove))
	mux.HandleFunc("GET "+base+"/{ref}/findings", inTenant(s.secFindings))
	mux.HandleFunc("POST "+base+"/{ref}/findings", inTenant(s.secAddFindings))
	mux.HandleFunc("POST "+base+"/{ref}/verify", inTenant(s.secVerify))
	mux.HandleFunc("POST /api/v1/elements/{ref}/requirements/bulk", inTenant(s.requirementsBulk))
}

func (s *Server) secCreate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sectest.CreateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*sectest.View, error) {
		return s.sec.Create(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) secList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := sectest.ListFilter{Application: q.Get("application"), Kind: q.Get("kind"), Stage: q.Get("stage"), Project: q.Get("project")}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.sec.List(r.Context(), tx, actorOf(r, p), f)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) secDue(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	within, err := strconv.Atoi(r.URL.Query().Get("within"))
	if err != nil {
		within = 60
	}
	kind := r.URL.Query().Get("kind")
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.sec.Due(r.Context(), tx, actorOf(r, p), within, kind)
		return map[string]any{"items": items, "within": within}, err
	})
}

func (s *Server) secBook(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sectest.BookInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*sectest.View, error) {
		return s.sec.Book(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) secConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sectest.Config, error) {
		return s.sec.Config(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) secSaveConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sectest.ConfigInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sectest.Config, error) {
		return s.sec.SaveConfig(langCtx(r.Context(), tx, p), tx, actorOf(r, p), in)
	})
}

func (s *Server) secSetup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]bool, error) {
		return s.sec.Setup(langCtx(r.Context(), tx, p), tx, actorOf(r, p))
	})
}

func (s *Server) secGet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sectest.View, error) {
		return s.sec.View(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) secUpdate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sectest.UpdateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sectest.View, error) {
		return s.sec.Update(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) secTransition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		To       string `json:"to"`
		Comment  string `json:"comment"`
		Override bool   `json:"override"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*sectest.View, error) {
		ctx := langCtx(r.Context(), tx, p)
		v, err := s.sec.View(ctx, tx, actorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if _, err := s.eng.Transition(ctx, tx, actorOf(r, p), v.ID, in.To, in.Comment, engine.TransitionOpts{Override: in.Override}); err != nil {
			return nil, err
		}
		return s.sec.View(ctx, tx, actorOf(r, p), v.ID)
	})
}

func (s *Server) secChecklist(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.sec.Checklist(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) secChecklistAdd(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in sectest.ChecklistInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		items, err := s.sec.AddChecklistItem(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) secChecklistRemove(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		validationProblem(w, r, "n", "il numero della voce non è valido")
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.sec.RemoveChecklistItem(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), n)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) secChecklistItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		validationProblem(w, r, "n", "il numero della voce non è valido")
		return
	}
	var in sectest.ChecklistInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.sec.UpdateChecklistItem(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), n, in)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) secFindings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.sec.Findings(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

// secAddFindings accetta un elenco di rilievi, nudo ([{…}]) oppure in {"findings": [{…}]}.
func (s *Server) secAddFindings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var raw json.RawMessage
	if !decodeJSON(w, r, &raw) {
		return
	}
	var list []sectest.FindingInput
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var err error
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '[' {
		err = dec.Decode(&list)
	} else {
		var wrap struct {
			Findings []sectest.FindingInput `json:"findings"`
		}
		if err = dec.Decode(&wrap); err == nil {
			list = wrap.Findings
		}
	}
	if err != nil {
		validationProblem(w, r, "findings", "elenco dei rilievi non valido: "+err.Error())
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*sectest.FindingsResult, error) {
		return s.sec.AddFindings(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), list)
	})
}

// secVerify: l'anteprima (dry_run) non scrive niente.
func (s *Server) secVerify(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.BulkVerifyInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.DryRun {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		quiet(r)
	}
	tenantJSON(s, w, r, p, in.DryRun, http.StatusOK, func(tx pgx.Tx) (*requirements.BulkResult, error) {
		return s.req.VerifyFromSecurityTest(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) requirementsBulk(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in requirements.BulkActionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.DryRun {
		// È un'anteprima: nulla cambia, non si avvisano le pagine aperte (events.go).
		quiet(r)
	}
	tenantJSON(s, w, r, p, in.DryRun, http.StatusOK, func(tx pgx.Tx) (*requirements.BulkResult, error) {
		return s.req.BulkAction(langCtx(r.Context(), tx, p), tx, actorOf(r, p), r.PathValue("ref"), in)
	})
}

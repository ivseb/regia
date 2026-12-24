package setup

import (
	"context"
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	responsibilitieshttp "regia/internal/api/responsibilities"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/setup"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Primo avvio guidato (migrazione 0061).
//
//	GET    /api/v1/setup                                      i passi di «Inizia da qui», con lo stato calcolato
//	POST   /api/v1/setup/close    DELETE ...                 richiude / riapre la pagina
//	POST   /api/v1/setup/steps/{key}/reviewed  DELETE ...      mette da parte un passo («va bene così») / lo riprende
//	GET    /api/v1/setup/start     POST ...                    la scelta di partenza (setup_start.go)
//	POST   /api/v1/setup/test-run                             la prova con una richiesta finta (setup_trial.go)
//	GET    /api/v1/setup/models                              i modelli per tipo di azienda
//	GET    /api/v1/setup/models/{key}                        anteprima: cosa crea, senza scrivere
//	POST   /api/v1/setup/models/{key}                        applica il modello
//	GET    /api/v1/setup/applied                            cosa è applicato e in che stato
//	GET    /api/v1/setup/applied/processes/{key}             anteprima del ripristino di un processo
//	POST   /api/v1/setup/applied/processes/{key}/restore  riporta il processo al pacchetto di partenza
//	POST   /api/v1/setup/applied/catalogs/{key}/verify   conferma che i testi sono stati verificati
//
// Tutto richiede tenant.admin: i passi sono per chi configura l'organizzazione.
func (s *Server) setupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/setup/assignments", shared.SessionTenant(shared.InternalOnly(s.launchTasks)))
	mux.HandleFunc("POST /api/v1/setup/assignments", shared.SessionTenant(shared.InternalOnly(s.launchTasks)))
	mux.HandleFunc("POST /api/v1/setup/test-run", shared.Can(rbac.TenantAdmin, s.launchTest))
	s.startRoutes(mux)
	s.copyRoutes(mux)
	mux.HandleFunc("GET /api/v1/setup", shared.Can(rbac.TenantAdmin, s.setupSteps))
	mux.HandleFunc("POST /api/v1/setup/steps/{key}/reviewed", shared.Can(rbac.TenantAdmin, s.setupReviewed(true)))
	mux.HandleFunc("DELETE /api/v1/setup/steps/{key}/reviewed", shared.Can(rbac.TenantAdmin, s.setupReviewed(false)))
	mux.HandleFunc("POST /api/v1/setup/close", shared.Can(rbac.TenantAdmin, s.setupClose(true)))
	mux.HandleFunc("DELETE /api/v1/setup/close", shared.Can(rbac.TenantAdmin, s.setupClose(false)))
	mux.HandleFunc("GET /api/v1/setup/models", shared.Can(rbac.TenantAdmin, s.setupModels))
	mux.HandleFunc("GET /api/v1/setup/models/{key}", shared.Can(rbac.TenantAdmin, s.setupPreview))
	mux.HandleFunc("POST /api/v1/setup/models/{key}", shared.Can(rbac.TenantAdmin, s.setupApply))
	mux.HandleFunc("GET /api/v1/setup/applied", shared.Can(rbac.TenantAdmin, s.setupApplied))
	mux.HandleFunc("GET /api/v1/setup/applied/processes/{key}", shared.Can(rbac.TenantAdmin, s.setupRestorePreview))
	mux.HandleFunc("POST /api/v1/setup/applied/processes/{key}/restore", shared.Can(rbac.TenantAdmin, s.setupRestore))
	mux.HandleFunc("POST /api/v1/setup/applied/catalogs/{key}/verify", shared.Can(rbac.TenantAdmin, s.setupVerify))
}

// Passi che si ricordano senza un oggetto da contare.
const (
	stepStart = "start" // la scelta di partenza, anche «da vuoto»
	stepTrial = "trial" // la prova con una richiesta finta
)

// skippableSteps sono i passi che si possono mettere da parte: chi configura decide che va bene così.
var skippableSteps = []string{"modules", "team", "advice", "bodies", "budget", "regulations", "code"}

// setupStep è un passo della checklist; lo stato lo calcola il sistema da ciò che c'è nel tenant.
type setupStep struct {
	Key string `json:"key"`
	// Done: il passo è fatto (o non serve, con NotNeeded, o è stato messo da parte, con Skipped).
	Done      bool `json:"done"`
	NotNeeded bool `json:"not_needed,omitempty"`
	// Skipped: non è fatto, ma qualcuno ha detto che va bene così.
	Skipped bool `json:"skipped,omitempty"`
	// Count: quanti oggetti lo riguardano (persone, team, organi da completare…), per la frase sotto il titolo.
	Count int `json:"count"`
	// Reason: perché un passo con oggetti già presenti resta da fare, quando «non c'è ancora niente» sarebbe falso:
	// uncovered_roles (ci sono colleghi, ma qualche azione non ha nessuno che la faccia), unstaffed (organi senza
	// membri), unassigned (pareri che nessuna unità dà ancora), unverified (norme con testi che nessuno ha verificato).
	Reason string `json:"reason,omitempty"`
}

type setupState struct {
	Steps  []setupStep `json:"steps"`
	Done   int         `json:"done"`
	Total  int         `json:"total"`
	Closed bool        `json:"closed"`
	// Start: come è partita l'organizzazione, con le parole della domanda iniziale (regulated, standard, team, empty);
	// chi ha applicato un modello fuori da quelle scelte vede la sua chiave. Vuoto = non si è ancora scelto.
	Start string `json:"start"`
	// Fresh: organizzazione appena nata e senza scelta di partenza: la pagina comincia dalla domanda.
	Fresh bool `json:"fresh"`
	// Model: il modello applicato per ultimo (vuoto = nessuno).
	Model string `json:"model"`
	// RoleGaps: azioni che fermano il lavoro di un modulo acceso e che nessuno, a parte
	// l'amministratore, può fare («Chi fa cosa»). Tengono aperto il passo «Persone».
	RoleGaps int `json:"role_gaps"`
}

// setupBuilder raccoglie lo stato condiviso dai passi della configurazione guidata mentre si calcolano.
type setupBuilder struct {
	ctx      context.Context
	tx       pgx.Tx
	off      map[string]bool
	out      *setupState
	reviewed []string
}

// add aggiunge un passo; reason vale solo se il passo resta da fare.
func (b *setupBuilder) add(key string, count int, done, notNeeded bool, reason string) {
	st := setupStep{Key: key, Count: count, Done: done || notNeeded, NotNeeded: notNeeded}
	if !st.Done && slices.Contains(b.reviewed, key) {
		st.Done, st.Skipped = true, true
	}
	if !st.Done {
		st.Reason = reason
	}
	b.out.Steps = append(b.out.Steps, st)
}

func (s *Server) computeSetup(ctx context.Context, tx pgx.Tx, tenantID string) (*setupState, error) {
	off, err := s.ModulesOff(ctx, tenantID)
	if err != nil {
		off = map[string]bool{}
	}
	out := &setupState{Steps: []setupStep{}}
	b := &setupBuilder{ctx: ctx, tx: tx, off: off, out: out}
	if out.Model, err = setup.LastAppliedModel(ctx, tx); err != nil {
		return nil, err
	}
	if b.reviewed, err = setup.ReviewedSteps(ctx, tx); err != nil {
		return nil, err
	}
	applied, err := setup.AppliedModelKeys(ctx, tx)
	if err != nil {
		return nil, err
	}
	out.Start = startedWith(applied, out.Model, slices.Contains(b.reviewed, stepStart))
	if err := b.peopleSteps(); err != nil {
		return nil, err
	}
	if err := b.governanceSteps(); err != nil {
		return nil, err
	}
	for _, st := range out.Steps {
		out.Total++
		if st.Done {
			out.Done++
		}
	}
	out.Closed, err = setup.IsClosed(ctx, tx)
	return out, err
}

// peopleSteps calcola i passi da «Punto di partenza» a «Divisioni e team», nell'ordine in cui compaiono.
func (b *setupBuilder) peopleSteps() error {
	ctx, tx, out := b.ctx, b.tx, b.out
	people, err := setup.MembersAndInvitations(ctx, tx)
	if err != nil {
		return err
	}
	teams, err := setup.ActiveTeams(ctx, tx)
	if err != nil {
		return err
	}
	work, err := setup.HasWork(ctx, tx)
	if err != nil {
		return err
	}
	// Un'organizzazione che lavora già non deve scegliere da dove partire: il passo è fatto anche senza modello.
	out.Fresh = out.Start == "" && people <= 1 && teams == 0 && !work
	b.add(stepStart, 0, !out.Fresh, false, "")

	n, err := setup.ModuleRows(ctx, tx)
	if err != nil {
		return err
	}
	b.add("modules", len(shared.ModuleDefs)-len(b.off), n > 0 || out.Start != "", false, "")

	// Persone: fatto quando c'è qualcuno oltre a chi configura e, nei moduli accesi, ogni azione che
	// ferma il lavoro ha almeno una persona con il ruolo («Chi fa cosa», who_does_what.go).
	cov, err := responsibilitieshttp.DutiesCoverage(ctx, tx, b.off)
	if err != nil {
		return err
	}
	out.RoleGaps = responsibilitieshttp.BlockingGaps(cov)
	reason := ""
	if people > 1 {
		reason = "uncovered_roles"
	}
	b.add("people", people-1, people > 1 && out.RoleGaps == 0, false, reason)
	reason = ""
	if teams == 0 {
		drawn, err := setup.HasDepartments(ctx, tx)
		if err != nil {
			return err
		}
		if drawn {
			reason = "no_teams"
		}
	}
	b.add("team", teams, teams > 0, false, reason)
	return nil
}

// adviceStep ricorda i pareri senza un'unità; chi non ne chiede non vede il passo.
func (b *setupBuilder) adviceStep() error {
	needed, unassigned, err := setup.AdviceAreas(b.ctx, b.tx)
	if err != nil || needed == 0 || b.off["demand"] {
		return err
	}
	reason, count := "", needed
	if unassigned > 0 {
		reason, count = "unassigned", unassigned
	}
	b.add("advice", count, unassigned == 0, false, reason)
	return nil
}

// governanceSteps calcola i passi da «Chi dà i pareri» alla prova finale.
func (b *setupBuilder) governanceSteps() error {
	ctx, tx, off := b.ctx, b.tx, b.off
	if err := b.adviceStep(); err != nil {
		return err
	}
	bodies, err := setup.ActiveBodies(ctx, tx)
	if err != nil {
		return err
	}
	unstaffed, err := setup.BodiesToStaff(ctx, tx)
	if err != nil {
		return err
	}
	reason, count := "", bodies
	if unstaffed > 0 {
		reason, count = "unstaffed", unstaffed
	}
	b.add("bodies", count, bodies > 0 && unstaffed == 0, off["demand"], reason)

	n, err := setup.OpenFiscalYears(ctx, tx)
	if err != nil {
		return err
	}
	b.add("budget", n, n > 0, off["demand"], "")

	if n, err = setup.PublishedFrameworks(ctx, tx); err != nil {
		return err
	}
	unverified, err := setup.UnverifiedFrameworks(ctx, tx)
	if err != nil {
		return err
	}
	reason, count = "", n
	if unverified > 0 {
		reason, count = "unverified", unverified
	}
	b.add("regulations", count, n > 0 && unverified == 0, off["grc"], reason)

	// Codice: fatto quando c'è un'integrazione attiva con GitHub, Gitea o GitLab.
	if n, err = setup.CodeIntegrations(ctx, tx); err != nil {
		return err
	}
	b.add("code", n, n > 0, off["devsecops"], "")

	// Prova: riuscita, oppure superata dai fatti perché ci sono già richieste vere. Non si mette da parte: è lì che si
	// vede se ciò che si è configurato regge.
	if n, err = setup.BusinessRequests(ctx, tx); err != nil {
		return err
	}
	b.add(stepTrial, n, n > 0 || slices.Contains(b.reviewed, stepTrial), off["demand"], "")
	return nil
}

// setupSteps restituisce i passi di «Inizia da qui» con lo stato calcolato da ciò che c'è nell'organizzazione; riservato a chi amministra.
func (s *Server) setupSteps(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*setupState, error) {
		return s.computeSetup(r.Context(), tx, p.TenantID)
	})
}

// setupClose chiude «Inizia da qui» (POST) o lo riapre (DELETE) per l'organizzazione e risponde con lo stato aggiornato dei passi; riservato a chi amministra.
func (s *Server) setupClose(closed bool) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*setupState, error) {
			ctx := r.Context()
			if err := setup.SetClosed(ctx, tx, closed, p.MemberID); err != nil {
				return nil, err
			}
			return s.computeSetup(ctx, tx, p.TenantID)
		})
	}
}

// setupAudit registra nel registro di audit un'azione del primo avvio.
func setupAudit(ctx context.Context, tx pgx.Tx, r *http.Request, p *auth.Principal, action string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "setup",
		ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r)}, payload)
}

// setupReviewed mette da parte un passo («va bene così», POST) o lo riprende (DELETE): messo da parte conta come fatto.
func (s *Server) setupReviewed(on bool) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		step := r.PathValue("key")
		if !slices.Contains(skippableSteps, step) {
			s.EngineError(w, r, engine.InvalidCode("validation.setup.step_invalid", "key", "questo passo non si può mettere da parte"))
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*setupState, error) {
			ctx := r.Context()
			if err := setup.SetStepReviewed(ctx, tx, step, p.MemberID, on); err != nil {
				return nil, err
			}
			if err := setupAudit(ctx, tx, r, p, "setup.step.review", stepReviewPayload{Step: step, Reviewed: on}); err != nil {
				return nil, err
			}
			return s.computeSetup(ctx, tx, p.TenantID)
		})
	}
}

package setup

import (
	"context"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	processmaphttp "regia/internal/api/processmap"
	"regia/internal/api/shared"
	"regia/internal/modules/setup"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Incoerenze da sistemare, per area. La guida è una sola, «Inizia da qui»
// (setup.go): i suoi passi sono l'unico elenco e l'unico conteggio. Questo endpoint non è più una
// seconda guida, ma dà alla guida le incoerenze trovate nei dati veri del tenant (team senza membri,
// processi non pubblicati, spazi senza responsabile...), mostrate sotto il passo che le riguarda.
//
//	GET /api/v1/setup/path   le tappe, con conteggi e incoerenze (tenant.admin)
func (s *Server) pathRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/setup/path", shared.Can(rbac.TenantAdmin, s.setupPath))
}

// issuePath è un'incoerenza trovata: il codice sceglie la frase, Count dice quante volte.
type issuePath struct {
	Code  string `json:"code"`
	Count int    `json:"count"`
}

type pathModule struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

// stagePath: Status è done | partial | todo. Optional: la tappa non conta nel progresso.
type stagePath struct {
	Key       string         `json:"key"`
	Status    string         `json:"status"`
	Optional  bool           `json:"optional,omitempty"`
	NotNeeded bool           `json:"not_needed,omitempty"`
	Counts    map[string]int `json:"counts"`
	Issues    []issuePath    `json:"issues"`
	Modules   []pathModule   `json:"modules,omitempty"`
}

type pathState struct {
	Tappe []stagePath `json:"stages"`
	Done  int         `json:"done"`
	Total int         `json:"total"`
	// Fresh: organizzazione appena nata (una persona, nessun team, nessun modello): si parte dalla scelta del modello.
	Fresh  bool   `json:"fresh"`
	Model  string `json:"model"`
	Closed bool   `json:"closed"`
	// Next: la prima tappa non fatta e non facoltativa.
	Next string `json:"next"`
}

// statusFor dà lo stato di una tappa: nessun oggetto = da fare; oggetti con incoerenze = parziale.
func statusFor(count int, issues []issuePath) string {
	if count == 0 {
		return "todo"
	}
	for _, i := range issues {
		if i.Count > 0 {
			return "partial"
		}
	}
	return "done"
}

func keepIssues(in ...issuePath) []issuePath {
	out := []issuePath{}
	for _, i := range in {
		if i.Count > 0 {
			out = append(out, i)
		}
	}
	return out
}

func (s *Server) computePath(ctx context.Context, tx pgx.Tx, tenantID string) (*pathState, error) {
	off, err := s.ModulesOff(ctx, tenantID)
	if err != nil {
		off = map[string]bool{}
	}
	av, err := s.computeSetup(ctx, tx, tenantID)
	if err != nil {
		return nil, err
	}
	out := &pathState{Tappe: []stagePath{}, Model: av.Model, Closed: av.Closed}

	// 1. Organizzazione e persone.
	people, err := setup.StandardMembers(ctx, tx)
	if err != nil {
		return nil, err
	}
	invited, err := setup.Invitations(ctx, tx)
	if err != nil {
		return nil, err
	}
	units, err := setup.OrgUnits(ctx, tx)
	if err != nil {
		return nil, err
	}
	t1 := stagePath{Key: "people", Counts: map[string]int{"people": people, "invited": invited, "units": units},
		Issues: keepIssues(issuePath{Code: "uncovered_roles", Count: av.RoleGaps})}
	switch {
	case people+invited > 1 && av.RoleGaps > 0:
		t1.Status = "partial"
	case people+invited > 1:
		t1.Status = "done"
	case av.Steps[0].Done:
		t1.Status = "partial"
	default:
		t1.Status = "todo"
	}
	out.Tappe = append(out.Tappe, t1)

	// 2. Team.
	teams, err := setup.ActiveTeams(ctx, tx)
	if err != nil {
		return nil, err
	}
	noMembers, err := setup.TeamsWithoutMembers(ctx, tx)
	if err != nil {
		return nil, err
	}
	noSpace, err := setup.TeamsWithoutSpace(ctx, tx)
	if err != nil {
		return nil, err
	}
	t2 := stagePath{Key: "team", Counts: map[string]int{"teams": teams},
		Issues: keepIssues(issuePath{"team_without_members", noMembers}, issuePath{"team_without_space", noSpace})}
	t2.Status = statusFor(teams, t2.Issues)
	out.Tappe = append(out.Tappe, t2)

	// Mappa dei processi: serve a processi, valutazioni e approvazioni (incoerenze tra regole e configurazione).
	mp, err := processmaphttp.LoadMap(ctx, tx)
	if err != nil {
		return nil, err
	}
	referenced := map[string]bool{}
	missingReview, missingApproval := 0, 0
	for _, p := range mp.Processes {
		for _, ph := range p.Phases {
			for _, it := range ph.Items {
				switch it.Kind {
				case "review":
					referenced[it.Key] = true
					if it.Missing {
						missingReview++
					}
				case "approval":
					if it.Missing {
						missingApproval++
					}
				}
			}
		}
	}

	// 3. Tipi di richiesta e processi.
	published := len(mp.Processes)
	custom, err := setup.PublishedVersionsAfterFirst(ctx, tx)
	if err != nil {
		return nil, err
	}
	types, err := setup.ElementTypes(ctx, tx)
	if err != nil {
		return nil, err
	}
	t3 := stagePath{Key: "processes", NotNeeded: off["demand"],
		Counts: map[string]int{"processes": published, "types": types, "custom": custom},
		Issues: keepIssues(issuePath{"process_not_published", len(mp.Unpublished)})}
	t3.Status = statusFor(published, t3.Issues)
	if t3.Status == "done" && custom == 0 && av.Model == "" {
		// Solo i processi di partenza: vanno bene, ma non sono stati ancora adattati.
		t3.Status = "partial"
		t3.Issues = append(t3.Issues, issuePath{"starter_process", published})
	}
	out.Tappe = append(out.Tappe, t3)

	// 4. Valutazioni e approvazioni.
	rteams, err := setup.ActiveReviewTeams(ctx, tx)
	if err != nil {
		return nil, err
	}
	rtypes, err := setup.ActiveReviewTypes(ctx, tx)
	if err != nil {
		return nil, err
	}
	policies, err := setup.ActivePolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	emptyTeams, err := setup.ReviewTeamsWithoutMembers(ctx, tx)
	if err != nil {
		return nil, err
	}
	keys, err := setup.RequestReviewTypeKeys(ctx, tx)
	if err != nil {
		return nil, err
	}
	unused := 0
	for _, k := range keys {
		if !referenced[k] {
			unused++
		}
	}
	t4 := stagePath{Key: "assessments", NotNeeded: off["demand"],
		Counts: map[string]int{"review_teams": rteams, "review_types": rtypes, "policies": policies},
		Issues: keepIssues(issuePath{"assessment_team_without_members", emptyTeams},
			issuePath{"assessment_without_rule", unused},
			issuePath{"missing_assessment_rule", missingReview},
			issuePath{"approval_without_policy", missingApproval})}
	t4.Status = statusFor(rtypes+policies, t4.Issues)
	if t4.Status == "todo" && rteams > 0 {
		t4.Status = "partial"
	}
	out.Tappe = append(out.Tappe, t4)

	// 5. Spazi di lavoro.
	spaces, err := setup.ActiveSpaces(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Due cose diverse, ognuna con la sua pagina: gli spazi di documentazione senza
	// responsabile si sistemano in «Documenti»; gli spazi di consegna dei team prendono il referente del team,
	// che si sceglie nella pagina dei team. Gli altri spazi (portafoglio, conformità…) nascono con un responsabile.
	noLead, err := setup.KnowledgeSpacesWithoutLead(ctx, tx)
	if err != nil {
		return nil, err
	}
	noContact, err := setup.DeliveryTeamsWithoutLead(ctx, tx)
	if err != nil {
		return nil, err
	}
	t5 := stagePath{Key: "spaces", Counts: map[string]int{"spaces": spaces},
		Issues: keepIssues(issuePath{"space_without_owner", noLead}, issuePath{"team_space_without_contact", noContact})}
	t5.Status = statusFor(spaces, t5.Issues)
	out.Tappe = append(out.Tappe, t5)

	// 6. Moduli facoltativi: non contano nel progresso, ma si vede cosa è acceso.
	t6 := stagePath{Key: "modules", Optional: true, Counts: map[string]int{}, Issues: []issuePath{}, Modules: []pathModule{}}
	on := 0
	for _, m := range shared.ModuleDefs {
		if m.Key == "demand" || m.Key == "work" {
			continue
		}
		e := !off[m.Key]
		if e {
			on++
		}
		t6.Modules = append(t6.Modules, pathModule{Key: m.Key, Name: m.Name, Enabled: e})
	}
	t6.Counts["enabled"], t6.Counts["total"] = on, len(t6.Modules)
	configured, err := setup.ModuleRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	if configured > 0 || av.Model != "" {
		t6.Status = "done"
	} else {
		t6.Status = "todo"
	}
	out.Tappe = append(out.Tappe, t6)

	for _, t := range out.Tappe {
		if t.Optional || t.NotNeeded {
			continue
		}
		out.Total++
		if t.Status == "done" {
			out.Done++
		} else if out.Next == "" {
			out.Next = t.Key
		}
	}
	out.Fresh = people+invited <= 1 && teams == 0 && av.Model == ""
	return out, nil
}

func (s *Server) setupPath(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*pathState, error) {
		return s.computePath(r.Context(), tx, p.TenantID)
	})
}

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

	t1, members, err := pathPeopleStage(ctx, tx, av)
	if err != nil {
		return nil, err
	}
	out.Tappe = append(out.Tappe, t1)

	t2, teams, err := pathTeamStage(ctx, tx)
	if err != nil {
		return nil, err
	}
	out.Tappe = append(out.Tappe, t2)

	// Mappa dei processi: serve a processi, valutazioni e approvazioni (incoerenze tra regole e configurazione).
	mp, err := processmaphttp.LoadMap(ctx, tx)
	if err != nil {
		return nil, err
	}
	refs := mapReferences{referenced: map[string]bool{}}
	for _, p := range mp.Processes {
		for _, ph := range p.Phases {
			for _, it := range ph.Items {
				refs.note(it.Kind, it.Key, it.Missing)
			}
		}
	}

	t3, err := pathProcessStage(ctx, tx, len(mp.Processes), len(mp.Unpublished), av, off)
	if err != nil {
		return nil, err
	}
	out.Tappe = append(out.Tappe, t3)

	t4, err := pathAssessmentStage(ctx, tx, refs, off)
	if err != nil {
		return nil, err
	}
	out.Tappe = append(out.Tappe, t4)

	t5, err := pathSpaceStage(ctx, tx)
	if err != nil {
		return nil, err
	}
	out.Tappe = append(out.Tappe, t5)

	t6, err := pathModuleStage(ctx, tx, av, off)
	if err != nil {
		return nil, err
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
	out.Fresh = members <= 1 && teams == 0 && av.Model == ""
	return out, nil
}

// pathPeopleStage calcola la tappa «Organizzazione e persone»; restituisce anche persone più inviti, che servono a stabilire se l'organizzazione è appena nata.
func pathPeopleStage(ctx context.Context, tx pgx.Tx, av *setupState) (stagePath, int, error) {
	people, err := setup.StandardMembers(ctx, tx)
	if err != nil {
		return stagePath{}, 0, err
	}
	invited, err := setup.Invitations(ctx, tx)
	if err != nil {
		return stagePath{}, 0, err
	}
	units, err := setup.OrgUnits(ctx, tx)
	if err != nil {
		return stagePath{}, 0, err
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
	return t1, people + invited, nil
}

// pathTeamStage calcola la tappa «Team»; restituisce anche il numero di team attivi.
func pathTeamStage(ctx context.Context, tx pgx.Tx) (stagePath, int, error) {
	teams, err := setup.ActiveTeams(ctx, tx)
	if err != nil {
		return stagePath{}, 0, err
	}
	noMembers, err := setup.TeamsWithoutMembers(ctx, tx)
	if err != nil {
		return stagePath{}, 0, err
	}
	noSpace, err := setup.TeamsWithoutSpace(ctx, tx)
	if err != nil {
		return stagePath{}, 0, err
	}
	t2 := stagePath{Key: "team", Counts: map[string]int{"teams": teams},
		Issues: keepIssues(issuePath{"team_without_members", noMembers}, issuePath{"team_without_space", noSpace})}
	t2.Status = statusFor(teams, t2.Issues)
	return t2, teams, nil
}

// mapReferences riassume ciò che la mappa dei processi dice delle valutazioni e delle approvazioni.
type mapReferences struct {
	referenced      map[string]bool
	missingReview   int
	missingApproval int
}

// note conta una voce della mappa dei processi tra quelle richiamate o mancanti.
func (r *mapReferences) note(kind, key string, missing bool) {
	switch kind {
	case "review":
		r.referenced[key] = true
		if missing {
			r.missingReview++
		}
	case "approval":
		if missing {
			r.missingApproval++
		}
	}
}

// pathProcessStage calcola la tappa «Tipi di richiesta e processi».
func pathProcessStage(ctx context.Context, tx pgx.Tx, published, unpublished int, av *setupState, off map[string]bool) (stagePath, error) {
	custom, err := setup.PublishedVersionsAfterFirst(ctx, tx)
	if err != nil {
		return stagePath{}, err
	}
	types, err := setup.ElementTypes(ctx, tx)
	if err != nil {
		return stagePath{}, err
	}
	t3 := stagePath{Key: "processes", NotNeeded: off["demand"],
		Counts: map[string]int{"processes": published, "types": types, "custom": custom},
		Issues: keepIssues(issuePath{"process_not_published", unpublished})}
	t3.Status = statusFor(published, t3.Issues)
	if t3.Status == "done" && custom == 0 && av.Model == "" {
		// Solo i processi di partenza: vanno bene, ma non sono stati ancora adattati.
		t3.Status = "partial"
		t3.Issues = append(t3.Issues, issuePath{"starter_process", published})
	}
	return t3, nil
}

// pathAssessmentStage calcola la tappa «Valutazioni e approvazioni».
func pathAssessmentStage(ctx context.Context, tx pgx.Tx, refs mapReferences, off map[string]bool) (stagePath, error) {
	rteams, err := setup.ActiveReviewTeams(ctx, tx)
	if err != nil {
		return stagePath{}, err
	}
	rtypes, err := setup.ActiveReviewTypes(ctx, tx)
	if err != nil {
		return stagePath{}, err
	}
	policies, err := setup.ActivePolicies(ctx, tx)
	if err != nil {
		return stagePath{}, err
	}
	emptyTeams, err := setup.ReviewTeamsWithoutMembers(ctx, tx)
	if err != nil {
		return stagePath{}, err
	}
	keys, err := setup.RequestReviewTypeKeys(ctx, tx)
	if err != nil {
		return stagePath{}, err
	}
	unused := 0
	for _, k := range keys {
		if !refs.referenced[k] {
			unused++
		}
	}
	t4 := stagePath{Key: "assessments", NotNeeded: off["demand"],
		Counts: map[string]int{"review_teams": rteams, "review_types": rtypes, "policies": policies},
		Issues: keepIssues(issuePath{"assessment_team_without_members", emptyTeams},
			issuePath{"assessment_without_rule", unused},
			issuePath{"missing_assessment_rule", refs.missingReview},
			issuePath{"approval_without_policy", refs.missingApproval})}
	t4.Status = statusFor(rtypes+policies, t4.Issues)
	if t4.Status == "todo" && rteams > 0 {
		t4.Status = "partial"
	}
	return t4, nil
}

// pathSpaceStage calcola la tappa «Spazi di lavoro».
func pathSpaceStage(ctx context.Context, tx pgx.Tx) (stagePath, error) {
	spaces, err := setup.ActiveSpaces(ctx, tx)
	if err != nil {
		return stagePath{}, err
	}
	// Due cose diverse, ognuna con la sua pagina: gli spazi di documentazione senza
	// responsabile si sistemano in «Documenti»; gli spazi di consegna dei team prendono il referente del team,
	// che si sceglie nella pagina dei team. Gli altri spazi (portafoglio, conformità…) nascono con un responsabile.
	noLead, err := setup.KnowledgeSpacesWithoutLead(ctx, tx)
	if err != nil {
		return stagePath{}, err
	}
	noContact, err := setup.DeliveryTeamsWithoutLead(ctx, tx)
	if err != nil {
		return stagePath{}, err
	}
	t5 := stagePath{Key: "spaces", Counts: map[string]int{"spaces": spaces},
		Issues: keepIssues(issuePath{"space_without_owner", noLead}, issuePath{"team_space_without_contact", noContact})}
	t5.Status = statusFor(spaces, t5.Issues)
	return t5, nil
}

// pathModuleStage calcola la tappa dei moduli facoltativi: non conta nel progresso, ma mostra cosa è acceso.
func pathModuleStage(ctx context.Context, tx pgx.Tx, av *setupState, off map[string]bool) (stagePath, error) {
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
		return stagePath{}, err
	}
	if configured > 0 || av.Model != "" {
		t6.Status = "done"
	} else {
		t6.Status = "todo"
	}
	return t6, nil
}

// setupPath restituisce le tappe della guida con i conteggi e le incoerenze trovate nei dati dell'organizzazione (team senza membri, processi non pubblicati, spazi senza responsabile…).
func (s *Server) setupPath(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*pathState, error) {
		return s.computePath(r.Context(), tx, p.TenantID)
	})
}

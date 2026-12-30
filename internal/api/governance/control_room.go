package governance

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	financehttp "regia/internal/api/finance"
	portfoliohttp "regia/internal/api/portfolio"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/governance"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/planning"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// controlRoomRow arricchisce una riga della graduatoria: sponsor, unità, rischio di esecuzione, sforzo per team.
type controlRoomRow struct {
	Sponsor string                `json:"sponsor"`
	Unit    string                `json:"unit"`
	Risk    []string              `json:"risk"` // late | unplanned | no_estimate | no_score
	Efforts []planning.TeamEffort `json:"efforts"`
}

type controlRoomOut struct {
	Dependencies map[string][]string `json:"dependencies"`
	ReleaseDates map[string]string   `json:"release_dates"`
	Actual       map[string]string   `json:"actual"`
	Ranking      *portfolio.Ranking  `json:"ranking"`
	// BudgetOrigin: allocation | fiscal_year | plafond (proposto, non ancora collegato) | simulation | manual | none | area_none (un'area senza un budget visibile).
	BudgetOrigin string                            `json:"budget_origin"`
	Plafond      *controlRoomCeiling               `json:"ceiling"`
	Rows         map[string]*controlRoomRow        `json:"rows"`
	Windows      map[string]planning.RequestWindow `json:"windows"`
	Weeks        []string                          `json:"weeks"`
	Teams        []planning.TeamCapacity           `json:"teams"`
	Scenarios    []portfolio.Scenario              `json:"scenarios"`
}

// getCab restituisce la sala di controllo del portafoglio: classifica, date di rilascio, capacità dei team e scenari, per il budget indicato.
func (s *Server) getCab(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	budget, ok := portfoliohttp.BudgetParam(w, r)
	if !ok {
		return
	}
	financehttp.BudgetJSON(&financehttp.Server{State: s.State}, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*controlRoomOut, error) {
		return s.controlRoom(r, p, tx, budget)
	})
}

// controlRoom compone la cabina: graduatoria, finestre di pianificazione, carico dei team e rischi per riga.
func (s *Server) controlRoom(r *http.Request, p *auth.Principal, tx pgx.Tx, budget *int64) (*controlRoomOut, error) {
	ctx, actor := r.Context(), shared.ActorOf(r, p)
	pl, err := portfolio.PlafondOf(ctx, tx)
	if err != nil {
		return nil, err
	}
	rk, err := (&portfoliohttp.Server{State: s.State}).RankingScoped(r, p, tx, budget)
	if err != nil {
		return nil, err
	}
	out := &controlRoomOut{Plafond: pl, Rows: map[string]*controlRoomRow{}, Windows: map[string]planning.RequestWindow{}}
	if rk, err = s.chooseBudgetOrigin(r, p, tx, budget, pl, rk, out); err != nil {
		return nil, err
	}
	out.Ranking = rk
	ids := make([]string, len(rk.Items))
	for i, it := range rk.Items {
		ids[i] = it.ID
	}
	wins, err := s.Planning.Roadmap(ctx, tx, actor, false)
	if err != nil {
		return nil, err
	}
	for _, w := range wins {
		out.Windows[w.ID] = w
	}
	load, err := s.Planning.PortfolioLoad(ctx, tx, actor, ids)
	if err != nil {
		return nil, err
	}
	out.Weeks, out.Teams = load.Weeks, load.Teams
	ex, err := portfolio.RequestUnitSponsors(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for _, e := range ex {
		out.Rows[e.ID] = &controlRoomRow{Unit: e.Unit, Sponsor: e.Sponsor, Risk: []string{}, Efforts: []planning.TeamEffort{}}
	}
	fillControlRoomRows(out, rk, load)
	// Il perimetro è lo stesso insieme di richieste leggibili restituito dalla graduatoria.
	if out.Dependencies, err = portfolio.RequestDependencies(ctx, tx, ids); err != nil {
		return nil, err
	}
	if out.ReleaseDates, err = portfolio.PlannedReleaseDates(ctx, tx, ids); err != nil {
		return nil, err
	}
	if out.Actual, err = portfolio.FirstProductionDays(ctx, tx, ids); err != nil {
		return nil, err
	}
	if out.Scenarios, err = s.Portfolio.Scenarios(ctx, tx); err != nil {
		return nil, err
	}
	return out, nil
}

// chooseBudgetOrigin decide da dove viene il budget della graduatoria; senza collegamenti usa il plafond e ricalcola la graduatoria.
func (s *Server) chooseBudgetOrigin(r *http.Request, p *auth.Principal, tx pgx.Tx, budget *int64, pl *controlRoomCeiling, rk *portfolio.Ranking, out *controlRoomOut) (*portfolio.Ranking, error) {
	switch {
	case budget != nil:
		out.BudgetOrigin = "simulation"
	case rk.BudgetSource.Kind == "allocation":
		out.BudgetOrigin = "allocation"
	case rk.Scope != nil:
		out.BudgetOrigin = "area_none" // il budget dell'azienda non è quello dell'area
	case rk.BudgetSource.Kind == "fiscal_year":
		out.BudgetOrigin = "fiscal_year"
	case rk.BudgetSource.Kind == "manual":
		out.BudgetOrigin = "manual"
	case pl != nil:
		// Nessun collegamento e nessun valore a mano: il plafond dell'esercizio in corso, o del prossimo, è la base, senza
		// aspettare che qualcuno lo attivi. Il collegamento resta una scelta (pulsante nella pagina).
		base := max(pl.ResidualCents, 0) // la linea di taglio non ha un budget negativo
		var err error
		if rk, err = (&portfoliohttp.Server{State: s.State}).RankingScopedIn(r, p, tx, &base, pl.ID); err != nil {
			return nil, err
		}
		out.BudgetOrigin = "ceiling"
	default:
		out.BudgetOrigin = "none"
	}
	return rk, nil
}

// fillControlRoomRows completa ogni riga con lo sforzo per team e i rischi di esecuzione (non pianificata, in ritardo, senza stima o punteggio).
func fillControlRoomRows(out *controlRoomOut, rk *portfolio.Ranking, load *planning.PortfolioLoad) {
	for _, it := range rk.Items {
		row := out.Rows[it.ID]
		if row == nil {
			row = &controlRoomRow{Risk: []string{}}
			out.Rows[it.ID] = row
		}
		if ef := load.Requests[it.ID]; ef != nil {
			row.Efforts = ef
		} else if row.Efforts == nil {
			row.Efforts = []planning.TeamEffort{}
		}
		win, planned := out.Windows[it.ID]
		planned = planned && win.Start != nil && win.End != nil
		if !planned {
			row.Risk = append(row.Risk, "unplanned")
		} else if win.RegulatoryDeadline != nil && *win.End > *win.RegulatoryDeadline {
			row.Risk = append(row.Risk, "late")
		}
		if it.EstimateCents == nil {
			row.Risk = append(row.Risk, "no_estimate")
		}
		if it.Score == nil {
			row.Risk = append(row.Risk, "no_score")
		}
	}
}

// saveScenario salva uno scenario di portafoglio.
func (s *Server) saveScenario(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in portfolio.ScenarioInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*portfolio.Scenario, error) {
		return s.Portfolio.SaveScenario(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// deleteScenario elimina uno scenario di portafoglio.
func (s *Server) deleteScenario(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Portfolio.DeleteScenario(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// Le voci della seduta portano valutazioni e requisiti letti dal modulo.
type (
	sessionReview       = portfolio.MeetingReview
	sessionRequirements = portfolio.MeetingRequirements
	controlRoomCeiling  = portfolio.Plafond
)

type sessionItem struct {
	governance.Item
	Position     *int                `json:"position"`
	Reviews      []sessionReview     `json:"reviews"`
	Requirements sessionRequirements `json:"requirements"`
}

type sessionPackage struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Body        string        `json:"body"`
	ScheduledAt string        `json:"scheduled_at"`
	Status      string        `json:"status"`
	Location    string        `json:"location"`
	CanManage   bool          `json:"can_manage"`
	Items       []sessionItem `json:"items"`
	Total       int64         `json:"total_cents"`
}

func (s *Server) sessionOf(r *http.Request, p *auth.Principal, tx pgx.Tx) (*governance.Meeting, *sessionPackage, error) {
	ctx, actor := r.Context(), shared.ActorOf(r, p)
	m, err := s.GovernanceService.Meeting(ctx, tx, actor, r.PathValue("id"))
	if err != nil {
		return nil, nil, err
	}
	pk := &sessionPackage{ID: m.ID, Title: m.Title, Body: m.Body, ScheduledAt: m.ScheduledAt.Format("2006-01-02T15:04:05Z07:00"),
		Status: m.Status, Location: m.Location, CanManage: m.CanManage, Items: []sessionItem{}}
	ids := make([]string, len(m.Items))
	for i, it := range m.Items {
		ids[i] = it.ElementID
	}
	rk, err := s.Portfolio.Ranking(ctx, tx, actor, nil)
	if err != nil {
		return nil, nil, err
	}
	pos := map[string]int{}
	for _, it := range rk.Items {
		pos[it.ID] = it.Position
	}
	rev, err := portfolio.MeetingReviewsOf(ctx, tx, ids)
	if err != nil {
		return nil, nil, err
	}
	req, err := portfolio.MeetingRequirementsOf(ctx, tx, ids)
	if err != nil {
		return nil, nil, err
	}
	for _, it := range m.Items {
		si := sessionItem{Item: it, Reviews: rev[it.ElementID], Requirements: req[it.ElementID]}
		if si.Reviews == nil {
			si.Reviews = []sessionReview{}
		}
		if n, ok := pos[it.ElementID]; ok {
			si.Position = &n
		}
		if it.AmountCents != nil {
			pk.Total += *it.AmountCents
		}
		pk.Items = append(pk.Items, si)
	}
	return m, pk, nil
}

// getSessionPackage restituisce il pacchetto di una seduta del portafoglio con i suoi punti e i requisiti.
func (s *Server) getSessionPackage(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*sessionPackage, error) {
		_, pk, err := s.sessionOf(r, p, tx)
		return pk, err
	})
}

// eurIT scrive un importo come «1.234.500 €».
func eurIT(c int64) string {
	n := c / 100
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	if neg {
		s = "-" + s
	}
	return s + " €"
}

func cell(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "|", "/"), "\n", " ") }

// minutesBody scrive il verbale in Markdown dalla seduta: presenze, quorum, tabella delle decisioni.
func minutesBody(m *governance.Meeting, pk *sessionPackage) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Verbale — %s\n\n", m.Title)
	fmt.Fprintf(&b, "%s · seduta del %s", m.Body, m.ScheduledAt.Format("02/01/2006 15:04"))
	if m.Location != "" {
		fmt.Fprintf(&b, " · %s", m.Location)
	}
	b.WriteString("\n\n## Presenze\n\n")
	writeMinutesAttendance(&b, m)
	b.WriteString("\n## Ordine del giorno e decisioni\n\n| # | Richiesta | Importo | Punteggio | Posizione | Decisione |\n|---|---|---|---|---|---|\n")
	for i, it := range pk.Items {
		amount, score, pos, outcome := "—", "—", "—", "non discussa"
		if it.AmountCents != nil {
			amount = eurIT(*it.AmountCents)
		}
		if it.Score != nil {
			score = fmt.Sprintf("%.1f", *it.Score)
		}
		if it.Position != nil {
			pos = fmt.Sprint(*it.Position)
		}
		if it.Outcome != nil {
			outcome = governance.Outcomes[*it.Outcome]
		}
		fmt.Fprintf(&b, "| %d | %s %s | %s | %s | %s | %s |\n", i+1, it.Key, cell(it.Title), amount, score, pos, outcome)
	}
	for _, it := range pk.Items {
		if it.Outcome == nil {
			continue
		}
		writeMinutesDecision(&b, it)
	}
	b.WriteString("\n")
	if m.Chair != nil {
		fmt.Fprintf(&b, "Il presidente: %s\n\n", *m.Chair)
	}
	if m.Secretary != nil {
		fmt.Fprintf(&b, "Il segretario: %s\n", *m.Secretary)
	}
	return b.String()
}

// writeMinutesAttendance scrive presenti, assenti e quorum.
func writeMinutesAttendance(b *strings.Builder, m *governance.Meeting) {
	var present, absent []string
	for _, a := range m.Attendance {
		if a.Present {
			present = append(present, a.Name)
		} else {
			absent = append(absent, a.Name)
		}
	}
	none := func(xs []string) string {
		if len(xs) == 0 {
			return "nessuno"
		}
		return strings.Join(xs, ", ")
	}
	fmt.Fprintf(b, "- Presenti: %s\n- Assenti: %s\n", none(present), none(absent))
	verdict := "raggiunto"
	if !m.Quorum.Reached {
		verdict = "non raggiunto"
	}
	fmt.Fprintf(b, "- Quorum: %d votanti presenti su %d, richiesti %d: %s\n", m.Quorum.Present, m.Quorum.Voting, m.Quorum.Required, verdict)
}

// writeMinutesDecision scrive la sezione di un punto deciso: valutazioni, requisiti, condizioni e motivazione.
func writeMinutesDecision(b *strings.Builder, it sessionItem) {
	fmt.Fprintf(b, "\n### %s %s\n\nDecisione: %s.\n", it.Key, it.Title, governance.Outcomes[*it.Outcome])
	for _, rv := range it.Reviews {
		label := "in corso"
		if rv.Outcome != nil {
			label = *rv.Outcome
		}
		fmt.Fprintf(b, "\n- Valutazione %s: %s", rv.Type, label)
	}
	if it.Requirements.Total > 0 {
		fmt.Fprintf(b, "\n- Requisiti: %d verificati su %d", it.Requirements.Verified, it.Requirements.Total)
	}
	if it.Conditions != nil && *it.Conditions != "" {
		fmt.Fprintf(b, "\n\nCondizioni: %s", *it.Conditions)
	}
	if it.Note != nil && *it.Note != "" {
		fmt.Fprintf(b, "\n\nMotivazione e note: %s", *it.Note)
	}
	b.WriteString("\n")
}

type minutesIn struct {
	Space string `json:"space"` // spazio di Knowledge (vuoto = il primo in cui si può scrivere)
}

type minutesOut struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Space   string `json:"space"`
	Created bool   `json:"created"`
	Linked  int    `json:"linked"`
}

// generateMinutes crea (una volta sola per seduta) la pagina del verbale in Knowledge e la collega alle
// richieste decise. Riusa le API di Knowledge: creazione della pagina e relazione «documenta».
func (s *Server) generateMinutes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in minutesIn
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*minutesOut, error) {
		ctx, actor := r.Context(), shared.ActorOf(r, p)
		m, pk, err := s.sessionOf(r, p, tx)
		if err != nil {
			return nil, err
		}
		if !m.CanManage && !actor.Has(rbac.PortfolioAdmin) {
			return nil, engine.ErrForbidden
		}
		decided := 0
		for _, it := range pk.Items {
			if it.Outcome != nil {
				decided++
			}
		}
		if decided == 0 {
			return nil, engine.InvalidCode("validation.portfolio.minutes_no_decisions", "id", "nessun punto ha una decisione: il verbale si genera dopo le decisioni")
		}
		space, err := s.minutesSpace(ctx, tx, actor, in.Space)
		if err != nil {
			return nil, err
		}
		title := fmt.Sprintf("Verbale — %s — %s", m.Title, m.ScheduledAt.Format("02/01/2006"))
		out := &minutesOut{Title: title, Space: space.Key}
		out.Key, err = portfolio.PageRefByTitle(ctx, tx, space.Key, title, knowledge.TypePage)
		if err != nil && err != pgx.ErrNoRows {
			return nil, err
		}
		if err == pgx.ErrNoRows {
			if err := s.createMinutesPage(ctx, tx, actor, m, pk, out, decided); err != nil {
				return nil, err
			}
		}
		// Collega (anche a una pagina già generata: le decisioni nuove si aggiungono) le richieste decise.
		for _, it := range pk.Items {
			if it.Outcome == nil {
				continue
			}
			if _, err := s.Knowledge.Link(ctx, tx, actor, out.Key, it.ElementID); err != nil {
				return nil, err
			}
			out.Linked++
		}
		return out, nil
	})
}

// minutesSpace sceglie lo spazio di Knowledge in cui l'attore può scrivere (quello indicato, o il primo).
func (s *Server) minutesSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, want string) (*knowledge.Space, error) {
	spaces, err := s.Knowledge.Spaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var space *knowledge.Space
	for i := range spaces {
		if spaces[i].Rights.Write && (want == "" || spaces[i].Key == want) {
			space = &spaces[i]
			break
		}
	}
	if space == nil {
		return nil, engine.InvalidCode("validation.portfolio.minutes_no_space", "space", "nessuno spazio di Knowledge in cui puoi scrivere")
	}
	return space, nil
}

// createMinutesPage crea la pagina del verbale in Knowledge e ne scrive la traccia nel registro.
func (s *Server) createMinutesPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *governance.Meeting, pk *sessionPackage, out *minutesOut, decided int) error {
	pv, err := s.Knowledge.CreatePage(ctx, tx, actor, out.Space, knowledge.CreateInput{Title: out.Title, Body: minutesBody(m, pk), Note: "Generato dalla cabina di portafoglio"})
	if err != nil {
		return err
	}
	out.Key, out.Created = pv.Page.Key, true
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "portfolio.minutes.generate", EntityType: "meeting", EntityID: m.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, minutesAudit{Page: pv.Page.Key, Decisions: decided})
}

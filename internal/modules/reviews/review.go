package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/calendar"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// orgCal è il calendario predefinito dell'organizzazione (chiusure e festività comprese): le
// scadenze degli SLA si contano in giorni lavorativi di quel calendario. Va letto prima di
// aprire un cursore sulla stessa transazione. In caso di errore vale il calendario integrato.
func orgCal(ctx context.Context, tx pgx.Tx) *calendar.Calendar {
	set, err := calendar.Load(ctx, tx)
	if err != nil {
		return calendar.Default
	}
	return set.Default()
}

// reviewRow è la riga di ext_review con i dati di tipo e team che servono al modulo.
type reviewRow struct {
	ID, Key, Title  string
	TypeID, TypeKey string
	TypeName, Scope string
	UnitID, Team    string
	LeadID          *string
	SLADays         int
	Deciders        string
	Outcomes        []Outcome
	TemplateID      string
	// RequestID è l'oggetto principale: la richiesta, oppure il progetto (OnProject);
	// ImpactID l'oggetto per applicazione: l'impatto, oppure il work package.
	RequestID         string
	ImpactID          *string
	OnProject         bool
	Mandatory         bool
	Stage             string
	Answers           map[string]storedAnswer
	SubmittedAt       *time.Time
	DueOn, PausedOn   *time.Time
	CompileDueOn      *time.Time // termine di chi compila
	Outcome           *string
	OutcomeLabel      *string
	OutcomePolarity   *string
	DecisionNote      string
	DecidedAt         *time.Time
	DecidedBy         *string
	SupersededBy      *string
	OpenedByRule      *string
	RequiredMissing   int
	EscalationDays    *int
	CompileDays       *int
	ReminderDays      int
	RemindedAt        *time.Time
	OverdueNotifiedAt *time.Time
	EscalatedAt       *time.Time
	ElementStateCat   string
	ElementState      string
	ElementCreatedAt  time.Time
	ElementVersion    int
	ElementProcessVer *string
	SupersededByKey   *string
	DecidedByName     *string
	// AnswersClose: com'è andata la chiusura dalle risposte; vuoto se decide una persona (answers_close.go).
	AnswersClose string
}

// storedAnswer è la risposta corrente: valore, chi, quando, origine (manual | prefill | ai).
type storedAnswer struct {
	V   any       `json:"v"`
	By  *string   `json:"by"`
	At  time.Time `json:"at"`
	Src string    `json:"src"`
	// AI: la risposta viene da una proposta dell'AI accettata (o cambiata e accettata) da By.
	AI *AnswerAI `json:"ai,omitempty"`
}

// AnswerAI è l'origine di una risposta accettata da una proposta dell'AI.
type AnswerAI struct {
	Proposal string `json:"proposal"`
	Edited   bool   `json:"edited,omitempty"`
}

// reviewRowOf traduce la riga letta dal database; i due elenchi JSON (esiti e risposte correnti) si decodificano qui.
func reviewRowOf(x reviewsql.ReviewByIDRow) (*reviewRow, error) {
	r := &reviewRow{ID: x.ID, Key: sqlval.Deref(x.Ref), Title: x.Title, TypeID: x.TypeID, TypeKey: x.TypeKey, TypeName: x.TypeName,
		Scope: x.Scope, UnitID: x.UnitID, Team: x.Team, LeadID: x.LeadID, SLADays: int(x.SlaDays), Deciders: x.Deciders,
		TemplateID: x.TemplateID, RequestID: sqlval.Deref(x.RequestID), ImpactID: x.ImpactID, OnProject: x.OnProject,
		Mandatory: x.Mandatory, Stage: x.Stage, SubmittedAt: x.SubmittedAt, DueOn: x.DueOn, PausedOn: x.PausedOn, CompileDueOn: x.CompileDueOn, CompileDays: intOf(x.CompileDays),
		Outcome: x.Outcome, OutcomeLabel: x.OutcomeLabel, OutcomePolarity: x.OutcomePolarity, DecisionNote: x.DecisionNote,
		DecidedAt: x.DecidedAt, DecidedBy: x.DecidedBy, SupersededBy: x.SupersededBy, OpenedByRule: x.OpenedByRule,
		RequiredMissing: int(x.RequiredMissing), ReminderDays: int(x.ReminderDays), RemindedAt: x.RemindedAt,
		OverdueNotifiedAt: x.OverdueNotifiedAt, EscalatedAt: x.EscalatedAt, ElementStateCat: x.ElementStateCat,
		ElementState: x.ElementState, ElementCreatedAt: x.ElementCreatedAt, ElementVersion: int(x.ElementVersion),
		EscalationDays: intOf(x.EscalationDays), ElementProcessVer: x.ElementProcessVer, SupersededByKey: x.SupersededByKey, DecidedByName: x.DecidedByName, AnswersClose: x.AnswersClose}
	if err := json.Unmarshal(x.Outcomes, &r.Outcomes); err != nil {
		return nil, err
	}
	r.Answers = map[string]storedAnswer{}
	if len(x.Answers) > 0 {
		if err := json.Unmarshal(x.Answers, &r.Answers); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// reviewResult traduce l'esito di una lettura per chiave: nessuna riga vuol dire valutazione inesistente (o riservata).
func reviewResult(x reviewsql.ReviewByIDRow, err error) (*reviewRow, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return reviewRowOf(x)
}

// loadReview legge la valutazione; lock = blocca la riga per le modifiche.
func (s *Service) loadReview(ctx context.Context, tx pgx.Tx, id string, lock bool) (*reviewRow, error) {
	q := reviewsql.New(tx)
	if lock {
		x, err := q.ReviewByIDForUpdate(ctx, id)
		return reviewResult(reviewsql.ReviewByIDRow(x), err)
	}
	x, err := q.ReviewByID(ctx, id)
	return reviewResult(x, err)
}

// resolve trova la valutazione per chiave (DEM-30) o id, verificando che l'attore la veda.
func (s *Service) resolve(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, lock bool) (*engine.Element, *reviewRow, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, nil, err
	}
	if el.TypeKey != TypeKey {
		return nil, nil, engine.ErrNotFound
	}
	r, err := s.loadReview(ctx, tx, el.ID, lock)
	return el, r, err
}

func (r *reviewRow) answerValues() map[string]any {
	out := make(map[string]any, len(r.Answers))
	for k, a := range r.Answers {
		out[k] = a.V
	}
	return out
}

// contextFacts sono i fatti su cui si valutano condizioni e precompilazioni: quelli
// dell'oggetto valutato (impatto o richiesta, work package o progetto) e, per un impatto,
// anche quelli della richiesta con il prefisso "richiesta." (per un work package quelli del
// progetto con il prefisso "progetto.").
func (s *Service) contextFacts(ctx context.Context, tx pgx.Tx, r *reviewRow) (engine.Facts, error) {
	sys := reader("")
	req, err := s.eng.Get(ctx, tx, sys, r.RequestID)
	if err != nil {
		return nil, err
	}
	rf, err := s.eng.ElementFacts(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if r.ImpactID == nil {
		return rf, nil
	}
	imp, err := s.eng.Get(ctx, tx, sys, *r.ImpactID)
	if err != nil {
		return nil, err
	}
	f, err := s.eng.ElementFacts(ctx, tx, imp)
	if err != nil {
		return nil, err
	}
	prefix := "richiesta."
	if r.OnProject {
		prefix = "progetto."
	}
	for k, v := range rf {
		f[prefix+k] = v
	}
	return f, nil
}

func (s *Service) evaluate(ctx context.Context, tx pgx.Tx, r *reviewRow) (*Evaluation, *Definition, error) {
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return nil, nil, err
	}
	f, err := s.contextFacts(ctx, tx, r)
	if err != nil {
		return nil, nil, err
	}
	return Evaluate(def, f, r.answerValues()), def, nil
}

// ---------------------------------------------------------------------------
// Apertura

// setRole assegna un ruolo sulla valutazione senza la notifica generica dei ruoli: il
// modulo manda le sue (valutazione aperta, sezione assegnata).
func setRole(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, role, memberID, groupID string) error {
	n, err := reviewsql.New(tx).AssignRole(ctx, reviewsql.AssignRoleParams{ElementID: elementID, Role: role,
		MemberID: sqlval.OptionalString(memberID), GroupID: sqlval.OptionalString(groupID)})
	if err != nil || n == 0 {
		return err
	}
	return engine.AddActivity(ctx, tx, elementID, actor.MemberID, "stakeholder", role,
		struct {
			MemberID string `json:"member_id"`
			GroupID  string `json:"group_id"`
		}{memberID, groupID}, nil)
}

type holder struct{ member, group *string }

// owners: i titolari del primo ruolo di owner_roles presente sull'impatto o sulla richiesta.
func ownersFor(ctx context.Context, tx pgx.Tx, roles []string, elements ...string) ([]holder, error) {
	for _, role := range roles {
		for _, id := range elements {
			if id == "" {
				continue
			}
			rows, err := reviewsql.New(tx).RoleHolders(ctx, reviewsql.RoleHoldersParams{ElementID: id, Role: role})
			if err != nil {
				return nil, err
			}
			var hs []holder
			for _, h := range rows {
				hs = append(hs, holder{member: h.MemberID, group: h.GroupID})
			}
			if len(hs) > 0 {
				return hs, nil
			}
		}
	}
	return nil, nil
}

var analystRoles = []string{"demand_manager", "pmo", "project_manager", "architect", "technical_analyst"}

func (s *Service) canOpen(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element, typ *ReviewType) (bool, error) {
	if engine.WritesOn(actor, req.UnitID, req.SharedWrite) {
		return true, nil
	}
	if ok, err := engine.HasRole(ctx, tx, req.ID, actor.MemberID, analystRoles); err != nil || ok {
		return ok, err
	}
	if typ == nil {
		return false, nil
	}
	return inUnit(ctx, tx, typ.UnitID, actor.MemberID)
}

// inUnit: la persona è membro in corso di validità dell'unità che valuta.
func inUnit(ctx context.Context, tx pgx.Tx, unitID, memberID string) (bool, error) {
	if memberID == "" || unitID == "" {
		return false, nil
	}
	return reviewsql.New(tx).UnitHasMember(ctx, reviewsql.UnitHasMemberParams{UnitID: unitID, MemberID: memberID})
}

// unitMembers: le persone attive che valutano per conto dell'unità.
func unitMembers(ctx context.Context, tx pgx.Tx, unitID string) ([]string, error) {
	if unitID == "" {
		return nil, nil
	}
	return reviewsql.New(tx).UnitMembers(ctx, unitID)
}

// setUnitRole assegna all'unità un ruolo sulla valutazione.
func setUnitRole(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, role, unitID string) error {
	if unitID == "" {
		return nil
	}
	n, err := reviewsql.New(tx).AssignUnitRole(ctx, reviewsql.AssignUnitRoleParams{ElementID: elementID, Role: role, UnitID: unitID})
	if err != nil || n == 0 {
		return err
	}
	return engine.AddActivity(ctx, tx, elementID, actor.MemberID, "stakeholder", role, struct {
		UnitID string `json:"unit_id"`
	}{unitID}, nil)
}

// ---------------------------------------------------------------------------
// Permessi sulla valutazione

type perms struct {
	conflict, independent bool
	member                string
	// admin: chi guarda amministra l'organizzazione e può tutto, d'ufficio (engine.ActsAsAdmin).
	admin       bool
	owner       bool
	team        bool
	lead        bool
	sections    []string // sezioni assegnate all'attore
	assignments map[string]string
}

func (s *Service) permsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow) (*perms, error) {
	p := &perms{member: actor.MemberID, assignments: map[string]string{}, admin: engine.ActsAsAdmin(actor)}
	var err error
	if p.owner, err = engine.HasRole(ctx, tx, r.ID, actor.MemberID, []string{RoleOwner}); err != nil {
		return nil, err
	}
	if p.team, err = inUnit(ctx, tx, r.UnitID, actor.MemberID); err != nil {
		return nil, err
	}
	rules, e := rbac.Governance(ctx, tx)
	if e != nil {
		return nil, e
	}
	p.independent = rules.IndependentReviews
	if p.independent {
		if p.conflict, err = compiledBy(ctx, tx, r, p); err != nil {
			return nil, err
		}
	}
	p.lead = r.LeadID != nil && *r.LeadID == actor.MemberID
	rows, err := reviewsql.New(tx).SectionAssignments(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range rows {
		p.assignments[a.SectionKey] = a.MemberID
		if a.MemberID == actor.MemberID {
			p.sections = append(p.sections, a.SectionKey)
		}
	}
	return p, nil
}

// compiledBy dice se la persona ha compilato la valutazione che dovrebbe decidere. Le risposte che spettano al team
// fanno parte dell'esame: darle non toglie a chi valuta il diritto di decidere.
func compiledBy(ctx context.Context, tx pgx.Tx, r *reviewRow, p *perms) (bool, error) {
	if p.owner {
		return true, nil
	}
	def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return false, err
	}
	for key, answer := range r.Answers {
		if answer.By == nil || *answer.By != p.member || answer.Src == "prefill" {
			continue
		}
		if _, sec := def.question(key); sec == nil || sec.FilledBy != "team" {
			return true, nil
		}
	}
	return false, nil
}

// canAnswer: mentre si compila (o durante i chiarimenti) rispondono chi avvia il
// questionario, chi ha la sezione assegnata e il team (che può correggere); durante
// l'esame solo il team. Una volta inviata, conclusa o annullata nessuno.
func (p *perms) canAnswer(stage, section string, teamOnly bool) bool {
	if p.ownAnswer(stage, section, teamOnly) {
		return true
	}
	// Chi amministra compila d'ufficio finché la valutazione è aperta (anche inviata, in attesa del team).
	return p.admin && stage != StageConcluded && stage != StageCancelled
}

// ownAnswer: risponde per il proprio ruolo (senza i poteri d'ufficio).
func (p *perms) ownAnswer(stage, section string, teamOnly bool) bool {
	switch stage {
	case StageCompile, StageClarification:
		if teamOnly {
			return p.team || slices.Contains(p.sections, section)
		}
		return p.owner || p.team || slices.Contains(p.sections, section)
	case StageExam:
		return p.team
	}
	return false
}

func (p *perms) canDecide(r *reviewRow) bool { return p.ownDecide(r) || p.admin }

// ownDecide: decide per il proprio ruolo (senza i poteri d'ufficio).
func (p *perms) ownDecide(r *reviewRow) bool {
	if p.independent && p.conflict {
		return false
	}
	if r.Deciders == DecidersLead {
		return p.lead
	}
	return p.team || p.lead
}

package reviews

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/calendar"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Ref è un riferimento leggibile a un elemento.
type Ref struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

// Info sono i dati della valutazione per la pagina di compilazione ed esame.
type Info struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Title     string `json:"title"`
	TypeKey   string `json:"type_key"`
	TypeName  string `json:"type_name"`
	Scope     string `json:"scope"`
	Mandatory bool   `json:"mandatory"`
	TeamID    string `json:"team_id"`
	Team      string `json:"team"`
	Deciders  string `json:"deciders"`
	Stage     string `json:"stage"`
	Request   Ref    `json:"request"`
	Impact    *Ref   `json:"impact"`
	// OnProject: Request è il progetto e Impact il work package.
	OnProject       bool       `json:"on_project"`
	Application     *string    `json:"application"`
	SubmittedAt     *time.Time `json:"submitted_at"`
	DueOn           *string    `json:"due_on"`
	Paused          bool       `json:"paused"`
	LateDays        int        `json:"late_days"`
	Outcome         *string    `json:"outcome"`
	OutcomeLabel    *string    `json:"outcome_label"`
	OutcomePolarity *string    `json:"outcome_polarity"`
	DecisionNote    string     `json:"decision_note"`
	DecidedAt       *time.Time `json:"decided_at"`
	DecidedBy       *string    `json:"decided_by"`
	SupersededBy    *string    `json:"superseded_by"`
	OpenedByRule    *string    `json:"opened_by_rule"`
	TemplateKey     string     `json:"template_key"`
	TemplateVersion int        `json:"template_version"`
	TemplateCurrent *int       `json:"template_current_version"`
}

// AnswerView è una risposta corrente con chi l'ha data.
type AnswerView struct {
	Value  any       `json:"value"`
	By     *string   `json:"by"`
	At     time.Time `json:"at"`
	Source string    `json:"source"` // manual | prefill | ai
	// AI: accettata da una proposta dell'AI (Edited: cambiata prima di accettarla).
	AI *AnswerAI `json:"ai,omitempty"`
}

// Assignment è una sezione assegnata.
type Assignment struct {
	Section  string `json:"section"`
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
}

// Attachment è un allegato della valutazione (per le domande di tipo allegato).
type Attachment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Can dice cosa può fare l'attore.
type Can struct {
	Conflict    bool     `json:"conflict,omitempty"`
	AnswerAll   bool     `json:"answer_all"` // tutte le sezioni
	Sections    []string `json:"sections"`   // sezioni assegnate a lui (se non tutte)
	Assign      bool     `json:"assign"`
	Prescribe   bool     `json:"prescribe"`
	Decide      bool     `json:"decide"`
	IsTeam      bool     `json:"is_team"`
	IsOwner     bool     `json:"is_owner"`
	ReadOnlyWhy string   `json:"read_only_reason,omitempty"`
	// Who: chi agisce nello stadio attuale, in parole («il team Sicurezza: Giulia Sala»), per spiegare a chi
	// non può agire chi lo fa.
	Who string `json:"who,omitempty"`
	// ByAdmin: chi guarda amministra l'organizzazione e i suoi poteri qui vengono solo da quello: agisce
	// d'ufficio al posto di Who (o del team, per l'esito). La scheda lo avvisa.
	ByAdmin bool `json:"by_admin,omitempty"`
	// TeamWho: il team che esamina e decide, in parole (per «decidi d'ufficio al posto di …»).
	TeamWho string `json:"team_who,omitempty"`
	// ClearRevisit: può togliere il segno «da rivedere» (con una nota).
	ClearRevisit bool `json:"clear_revisit,omitempty"`
	// Dispute: può aprire il disaccordo sull'esito. DecideDispute: è il livello sopra che lo decide (disagreement.go).
	Dispute       bool `json:"dispute,omitempty"`
	DecideDispute bool `json:"decide_dispute,omitempty"`
}

// View è tutto ciò che serve alla pagina della valutazione.
type View struct {
	Review        Info                    `json:"review"`
	Element       *engine.Element         `json:"element"`
	Transitions   []engine.TransitionView `json:"transitions"`
	Phases        []engine.State          `json:"phases"`
	Process       *engine.ProcessRef      `json:"process"`
	Stakeholders  []engine.Stakeholder    `json:"stakeholders"`
	Template      *Definition             `json:"template"`
	Answers       map[string]AnswerView   `json:"answers"`
	Facts         engine.Facts            `json:"facts"`
	Evaluation    *Evaluation             `json:"evaluation"`
	Assignments   []Assignment            `json:"assignments"`
	Prescriptions []Prescription          `json:"prescriptions"`
	// Requisiti proposti dalle regole del questionario: diventano requisiti alla chiusura.
	RequirementProposals []RequirementProposal `json:"requirement_proposals"`
	Outcomes             []Outcome             `json:"outcomes"`
	Attachments          []Attachment          `json:"attachments"`
	Can                  Can                   `json:"can"`
	// Highlights: le domande da guardare con attenzione, «score» (cambiano il punteggio) e
	// «rules» (generano prescrizioni o requisiti).
	Highlights map[string][]string `json:"highlights"`
	// AIProposals: le proposte dell'AI in attesa, solo quelle chieste da chi guarda.
	AIProposals []AIProposal `json:"ai_proposals"`
	// Dossier: per ogni domanda legata a un dato del dossier, il dato con la sua fonte e la differenza dalla risposta.
	Dossier map[string]DossierEntry `json:"dossier"`
	// Revisit: la valutazione conclusa usava un dato che poi è cambiato (nil se non c'è niente da rivedere).
	Revisit *Revisit `json:"revisit"`
	// CatalogProposals: le voci del catalogo accese dalle risposte, che alla conclusione diventano requisiti.
	CatalogProposals []CatalogProposal `json:"catalog_proposals"`
	// Dispute: il disaccordo sull'esito, aperto o deciso (nil se non c'è mai stato).
	Dispute *Dispute `json:"dispute"`
}

// CatalogProposal è una regola che accende voci di un catalogo di requisiti per riferimento.
type CatalogProposal struct {
	RuleKey   string   `json:"rule_key"`
	Catalog   string   `json:"catalog"`
	Baselines []string `json:"baselines"`
	Items     []string `json:"items"`
}

func catalogProposals(ctx context.Context, tx pgx.Tx, reviewID string) ([]CatalogProposal, error) {
	rows, err := reviewsql.New(tx).CatalogProposals(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	return convertRows(rows, func(r reviewsql.CatalogProposalsRow) CatalogProposal { return CatalogProposal(r) }), nil
}

// View restituisce la valutazione con questionario, risposte, valutazione delle condizioni,
// prescrizioni e permessi dell'attore.
func (s *Service) View(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
	}
	v := &View{Element: el, Outcomes: r.Outcomes}
	if err := s.fillTransitions(ctx, tx, actor, el, v); err != nil {
		return nil, err
	}
	if v.Phases, v.Process, err = s.eng.Phases(ctx, tx, el); err != nil {
		return nil, err
	}
	if v.Stakeholders, err = engine.Stakeholders(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	def, version, err := loadTemplateVersion(ctx, tx, r.TemplateID)
	if err != nil {
		return nil, err
	}
	v.Template = def
	if v.Facts, err = s.contextFacts(ctx, tx, r); err != nil {
		return nil, err
	}
	v.Evaluation = Evaluate(def, v.Facts, r.answerValues())
	info, err := s.reviewInfo(ctx, tx, r, version)
	if err != nil {
		return nil, err
	}
	v.Review = info

	q := reviewsql.New(tx)
	// Risposte con il nome di chi ha risposto.
	if v.Answers, err = answerViews(ctx, q, r); err != nil {
		return nil, err
	}
	assignments, err := q.SectionAssignmentsWithNames(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	v.Assignments = convertRows(assignments, func(a reviewsql.SectionAssignmentsWithNamesRow) Assignment { return Assignment(a) })
	if v.Prescriptions, err = prescriptions(ctx, tx, r.ID); err != nil {
		return nil, err
	}
	if v.RequirementProposals, err = requirementProposals(ctx, tx, r.ID); err != nil {
		return nil, err
	}
	attachments, err := q.ReviewAttachments(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	v.Attachments = convertRows(attachments, func(a reviewsql.ReviewAttachmentsRow) Attachment { return Attachment(a) })
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	v.Can = canOf(p, r, def)
	if err := s.fillActors(ctx, tx, p, r, v); err != nil {
		return nil, err
	}
	v.Highlights = def.Highlights()
	if v.AIProposals, err = aiProposals(ctx, tx, r.ID, actor.MemberID); err != nil {
		return nil, err
	}
	if v.Dossier, err = s.viewDossier(ctx, tx, r, def); err != nil {
		return nil, err
	}
	if v.CatalogProposals, err = catalogProposals(ctx, tx, r.ID); err != nil {
		return nil, err
	}
	if err := s.fillConcluded(ctx, tx, p, r, v); err != nil {
		return nil, err
	}
	return v, nil
}

// fillTransitions elenca i passaggi disponibili; chi amministra vede anche quelli riservati agli altri ruoli («Invia al team», «Prendi in carico») e li forza d'ufficio con la motivazione (engine/reserved.go).
func (s *Service) fillTransitions(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, v *View) error {
	var err error
	if v.Transitions, err = s.eng.Available(ctx, tx, actor, el); err != nil {
		return err
	}
	// Chi amministra vede anche i passaggi riservati agli altri ruoli («Invia al team», «Prendi in carico»):
	// li forza d'ufficio con la motivazione (engine/reserved.go).
	if engine.ActsAsAdmin(actor) {
		held, err := s.eng.Reserved(ctx, tx, actor, el)
		if err != nil {
			return err
		}
		for _, h := range held {
			if h.Override {
				v.Transitions = append(v.Transitions, h)
			}
		}
	}
	return nil
}

// reviewInfo compone la testata della valutazione: stato, scadenza, ritardo, richiesta, impatto o work package e applicazione.
func (s *Service) reviewInfo(ctx context.Context, tx pgx.Tx, r *reviewRow, version int) (Info, error) {
	info := Info{ID: r.ID, Key: r.Key, Title: r.Title, TypeKey: r.TypeKey, TypeName: r.TypeName, Scope: r.Scope, Mandatory: r.Mandatory,
		TeamID: r.UnitID, Team: r.Team, Deciders: r.Deciders, Stage: r.Stage, SubmittedAt: r.SubmittedAt, Paused: r.PausedOn != nil,
		Outcome: r.Outcome, OutcomeLabel: r.OutcomeLabel, OutcomePolarity: r.OutcomePolarity, DecisionNote: r.DecisionNote,
		DecidedAt: r.DecidedAt, DecidedBy: r.DecidedByName, SupersededBy: r.SupersededByKey, OpenedByRule: r.OpenedByRule,
		TemplateVersion: version, OnProject: r.OnProject}
	if r.DueOn != nil {
		d := r.DueOn.Format(time.DateOnly)
		info.DueOn = &d
		if r.Stage == StageSubmitted || r.Stage == StageExam {
			info.LateDays = orgCal(ctx, tx).Late(*r.DueOn, s.today())
		}
	}
	q := reviewsql.New(tx)
	req, err := q.RequestRef(ctx, reviewsql.RequestRefParams{RequestID: r.RequestID, TemplateID: r.TemplateID})
	if err != nil {
		return info, err
	}
	info.Request, info.TemplateKey = Ref{ID: req.ID, Key: req.Key, Title: req.Title}, req.TemplateKey
	if req.TemplateCurrent != nil {
		current := int(*req.TemplateCurrent)
		info.TemplateCurrent = &current
	}
	if r.ImpactID != nil && r.OnProject {
		wp, err := q.WorkPackageRef(ctx, *r.ImpactID)
		if err != nil {
			return info, err
		}
		info.Impact, info.Application = &Ref{ID: wp.ID, Key: wp.Key, Title: wp.Title}, wp.Application
	} else if r.ImpactID != nil {
		imp, err := q.ImpactRef(ctx, *r.ImpactID)
		if err != nil {
			return info, err
		}
		info.Impact, info.Application = &Ref{ID: imp.ID, Key: imp.Key, Title: imp.Title}, &imp.Application
	}
	return info, nil
}

// answerViews traduce le risposte con il nome di chi ha risposto.
func answerViews(ctx context.Context, q *reviewsql.Queries, r *reviewRow) (map[string]AnswerView, error) {
	out := map[string]AnswerView{}
	ids := []string{}
	for _, a := range r.Answers {
		if a.By != nil {
			ids = append(ids, *a.By)
		}
	}
	names := map[string]string{}
	if len(ids) > 0 {
		rows, err := q.MemberNames(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, m := range rows {
			names[m.ID] = m.DisplayName
		}
	}
	for k, a := range r.Answers {
		av := AnswerView{Value: a.V, At: a.At, Source: a.Src, AI: a.AI}
		if a.By != nil {
			n := names[*a.By]
			av.By = &n
		}
		out[k] = av
	}
	return out, nil
}

// canOf dice che cosa può fare chi guarda, secondo la fase della valutazione e i suoi ruoli.
func canOf(p *perms, r *reviewRow, def *Definition) Can {
	can := Can{Conflict: p.independent && p.conflict && (p.team || p.lead), IsTeam: p.team || p.lead, IsOwner: p.owner, Sections: []string{}}
	switch r.Stage {
	case StageCompile, StageClarification:
		canWhileCompiling(&can, p, def)
	case StageExam:
		can.AnswerAll = p.team
		can.Assign = p.owner || p.team
		can.Prescribe = p.team || p.canDecide(r)
		can.Decide = p.canDecide(r)
	case StageSubmitted:
		can.Assign = p.owner || p.team
		can.ReadOnlyWhy = "inviata al team: in attesa della presa in carico"
	case StageConcluded:
		can.ReadOnlyWhy = "valutazione conclusa"
	case StageCancelled:
		can.ReadOnlyWhy = "valutazione annullata"
	}
	if r.Stage == StageExam && !p.team && !p.admin && can.ReadOnlyWhy == "" {
		can.ReadOnlyWhy = "in esame dal team " + r.Team
	}
	return can
}

// canWhileCompiling dice quali sezioni può compilare chi guarda mentre il questionario si compila o si chiariscono i dubbi.
func canWhileCompiling(can *Can, p *perms, def *Definition) {
	can.AnswerAll = p.owner || p.team
	if p.owner && !p.team && slices.ContainsFunc(def.Sections, func(s Section) bool { return s.FilledBy == "team" }) {
		// Ci sono sezioni solo del team: chi ha avviato il questionario compila le altre.
		can.AnswerAll = false
		for _, s := range def.Sections {
			if s.FilledBy != "team" || slices.Contains(p.sections, s.Key) {
				can.Sections = append(can.Sections, s.Key)
			}
		}
	} else if !can.AnswerAll {
		can.Sections = append(can.Sections, p.sections...)
	}
	can.Assign = p.owner || p.team
}

// fillActors indica chi agisce nella fase e, per chi amministra, che agirebbe d'ufficio.
func (s *Service) fillActors(ctx context.Context, tx pgx.Tx, p *perms, r *reviewRow, v *View) error {
	// Chi agisce, e l'amministratore che lo fa d'ufficio.
	if r.Stage != StageConcluded && r.Stage != StageCancelled {
		who, err := s.stageActors(ctx, tx, r)
		if err != nil {
			return err
		}
		team, err := s.teamActors(ctx, tx, r)
		if err != nil {
			return err
		}
		v.Can.Who, v.Can.TeamWho = who.Who, team.Who
		if p.admin {
			own := p.owner || p.team || p.lead || len(p.sections) > 0
			v.Can.ByAdmin = !own
			v.Can.AnswerAll, v.Can.Sections, v.Can.Assign = true, []string{}, true
			if r.Stage == StageExam {
				v.Can.Prescribe, v.Can.Decide = true, true
			}
			if r.Stage == StageSubmitted {
				v.Can.ReadOnlyWhy = ""
			}
		}
	}
	return nil
}

// viewDossier risolve i dati del dossier a cui sono legate le domande, con i nomi nella lingua di chi guarda.
func (s *Service) viewDossier(ctx context.Context, tx pgx.Tx, r *reviewRow, def *Definition) (map[string]DossierEntry, error) {
	out := map[string]DossierEntry{}
	if !def.hasDossier() {
		return out, nil
	}
	ts, err := s.dossierTargets(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	out = resolveDossier(def, ts, r.Answers)
	lang := i18n.Lang(ctx)
	for k, e := range out {
		if a := appDatumOf(e.Key); a != nil {
			e.Name = i18n.Name(lang, a.Name)
			out[k] = e
		}
	}
	return out, nil
}

// fillConcluded aggiunge a una valutazione conclusa il «da rivedere» e il disaccordo sull'esito, con ciò che chi guarda può farne.
func (s *Service) fillConcluded(ctx context.Context, tx pgx.Tx, p *perms, r *reviewRow, v *View) error {
	var err error
	if r.Stage == StageConcluded && r.SupersededBy == nil {
		if v.Revisit, err = revisitOf(ctx, tx, r.ID); err != nil {
			return err
		}
		v.Can.ClearRevisit = v.Revisit != nil && (p.team || p.lead || p.owner || p.admin)
	}
	if r.Stage == StageConcluded {
		if v.Dispute, err = s.disputeOf(ctx, tx, r); err != nil {
			return err
		}
		if v.Can.Dispute, err = s.canDispute(ctx, tx, p, r, v.Dispute); err != nil {
			return err
		}
		if v.Dispute != nil && v.Dispute.Open && decidesDispute(p, r) {
			// Il livello sopra decide e, per farlo, rivede anche le prescrizioni.
			v.Can.DecideDispute, v.Can.Prescribe = true, true
			v.Dispute.ByAdmin = p.member != disputeLead(r) && disputeLead(r) != ""
		}
	}
	return nil
}

// Summary è una valutazione negli elenchi (dettaglio della richiesta, inbox).
type Summary struct {
	DisputeOpen     bool       `json:"dispute_open,omitempty"`
	ID              string     `json:"id"`
	Key             string     `json:"key"`
	Title           string     `json:"title"`
	TypeKey         string     `json:"type_key"`
	TypeName        string     `json:"type_name"`
	Scope           string     `json:"scope"`
	Mandatory       bool       `json:"mandatory"`
	Team            string     `json:"team"`
	Stage           string     `json:"stage"`
	State           string     `json:"state"`
	StateCategory   string     `json:"state_category"`
	RequestKey      string     `json:"request_key"`
	RequestTitle    string     `json:"request_title"`
	ImpactKey       *string    `json:"impact_key"`
	Application     *string    `json:"application"`
	DueOn           *time.Time `json:"-"`
	Due             *string    `json:"due_on"`
	Paused          bool       `json:"paused"`
	LateDays        int        `json:"late_days"`
	OutcomeLabel    *string    `json:"outcome_label"`
	OutcomePolarity *string    `json:"outcome_polarity"`
	RequiredTotal   int        `json:"required_total"`
	RequiredMissing int        `json:"required_missing"`
	Superseded      bool       `json:"superseded"`
	CreatedAt       time.Time  `json:"created_at"`
	Role            string     `json:"role,omitempty"` // inbox: compile | team
	// OnProject: la valutazione è di un progetto (request_* sono il progetto, impact_key il work package).
	OnProject bool `json:"on_project"`
}

// summariesOf traduce le righe degli elenchi e calcola i giorni di ritardo.
func (s *Service) summariesOf(rows []reviewsql.SummariesOfSubjectRow, cal *calendar.Calendar) []Summary {
	today := s.today()
	// I giorni di ritardo si contano giorno per giorno: pochi valori diversi per molte righe.
	late := map[time.Time]int{}
	return convertRows(rows, func(r reviewsql.SummariesOfSubjectRow) Summary {
		x := Summary{ID: r.ID, Key: sqlval.Deref(r.Key), Title: r.Title, TypeKey: r.TypeKey, TypeName: r.TypeName, Scope: r.Scope,
			Mandatory: r.Mandatory, Team: r.Team, Stage: r.Stage, State: sqlval.Deref(r.State), StateCategory: sqlval.Deref(r.StateCategory),
			RequestKey: sqlval.Deref(r.RequestKey), RequestTitle: r.RequestTitle, ImpactKey: r.ImpactKey, Application: r.Application,
			DueOn: r.DueOn, Paused: isTrue(r.Paused), OutcomeLabel: r.OutcomeLabel, OutcomePolarity: r.OutcomePolarity,
			RequiredTotal: int(r.RequiredTotal), RequiredMissing: int(r.RequiredMissing), Superseded: isTrue(r.Superseded),
			CreatedAt: r.CreatedAt, OnProject: isTrue(r.OnProject), DisputeOpen: isTrue(r.DisputeOpen)}
		if x.DueOn != nil {
			d := x.DueOn.Format(time.DateOnly)
			x.Due = &d
			if x.Stage == StageSubmitted || x.Stage == StageExam {
				n, ok := late[*x.DueOn]
				if !ok {
					n = cal.Late(*x.DueOn, today)
					late[*x.DueOn] = n
				}
				x.LateDays = n
			}
		}
		return x
	})
}

// TypeOption è un tipo che l'attore può aprire a mano.
type TypeOption struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Scope     string `json:"scope"`
	Team      string `json:"team"`
	Mandatory bool   `json:"mandatory"`
}

// ImpactOption è un impatto della richiesta (per aprire una valutazione per applicazione).
type ImpactOption struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Application string `json:"application"`
}

// ElementReviews è la sezione "Valutazioni" del dettaglio di una richiesta o di un impatto.
type ElementReviews struct {
	Items   []Summary      `json:"items"`
	Types   []TypeOption   `json:"types"`   // tipi apribili a mano dall'attore
	Impacts []ImpactOption `json:"impacts"` // per i tipi con ambito impatto (solo sulla richiesta)
	// Facts: i fatti che le condizioni dei gate leggono; i nomi li decide il nucleo, non c'è un elenco fisso.
	Facts map[string]any `json:"facts"` // conteggi per i gate
}

// ForElement elenca le valutazioni di una richiesta (comprese quelle dei suoi impatti) o
// di un impatto, con i tipi che l'attore può aprire.
func (s *Service) ForElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ElementReviews, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out := &ElementReviews{Items: []Summary{}, Types: []TypeOption{}, Impacts: []ImpactOption{}, Facts: map[string]any{}}
	var req *engine.Element
	switch el.TypeKey {
	case RequestType, ProjectType:
		req = el
	case ImpactType, WorkPackageType:
		if req, err = s.eng.Get(ctx, tx, reader(actor.MemberID), sqlval.Deref(el.ParentID)); err != nil {
			return nil, err
		}
	default:
		return nil, engine.ErrNotFound
	}
	cal := orgCal(ctx, tx)
	rows, err := reviewsql.New(tx).SummariesOfSubject(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out.Items = s.summariesOf(rows, cal)
	f := engine.Facts{}
	count := func() error { return s.counts(ctx, tx, el.ID, f) }
	if el.TypeKey == ProjectType {
		// Anche le due parti per i cancelli: il progetto nell'insieme e i work package.
		count = func() error { return s.projectFacts(ctx, tx, el, f) }
	}
	if err := count(); err != nil {
		return nil, err
	}
	addFacts(out.Facts, f)
	if req.StateCategory == "done" || req.StateCategory == "cancelled" {
		return out, nil
	}
	if out.Types, err = s.openableTypes(ctx, tx, actor, el, req); err != nil {
		return nil, err
	}
	if el.TypeKey == RequestType {
		impacts, err := reviewsql.New(tx).ImpactOptions(ctx, el.ID)
		if err != nil {
			return nil, err
		}
		out.Impacts = convertRows(impacts, func(r reviewsql.ImpactOptionsRow) ImpactOption { return ImpactOption(r) })
	}
	if el.TypeKey == ProjectType {
		// Per i tipi con ambito work package: i work package aperti, con l'applicazione se c'è.
		workPackages, err := reviewsql.New(tx).WorkPackageOptions(ctx, el.ID)
		if err != nil {
			return nil, err
		}
		out.Impacts = convertRows(workPackages, func(r reviewsql.WorkPackageOptionsRow) ImpactOption { return ImpactOption(r) })
	}
	return out, nil
}

// openableTypes elenca i tipi che chi guarda può aprire a mano su questo elemento: con permesso generale sulla richiesta o come membro del team del tipo.
func (s *Service) openableTypes(ctx context.Context, tx pgx.Tx, actor engine.Actor, el, req *engine.Element) ([]TypeOption, error) {
	out := []TypeOption{}
	types, err := s.Types(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	general, err := s.canOpen(ctx, tx, actor, req, nil)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		if t.Archived || t.TemplateIDCu == nil || !slices.Contains(scopesOn(el.TypeKey), t.Scope) ||
			(el.TypeKey == ImpactType && t.Scope == ScopeRequest) {
			continue
		}
		ok := general
		if !ok {
			if ok, err = inUnit(ctx, tx, t.UnitID, actor.MemberID); err != nil {
				return nil, err
			}
		}
		if ok {
			out = append(out, TypeOption{Key: t.Key, Name: t.Name, Scope: t.Scope, Team: t.Unit, Mandatory: t.Mandatory})
		}
	}
	return out, nil
}

// addFacts porta i fatti dei gate nella forma della risposta: un valore solo resta scalare.
func addFacts(out map[string]any, f engine.Facts) {
	for k, v := range f {
		if len(v) == 1 {
			out[k] = v[0]
		} else {
			out[k] = v
		}
	}
}

// Inbox sono le valutazioni che riguardano l'attore: da compilare (chi avvia il
// questionario o ha una sezione assegnata) e da esaminare (il suo team), per scadenza.
type Inbox struct {
	Compile []Summary `json:"compile"`
	Team    []Summary `json:"team"`
	// Revisit: valutazioni concluse del suo team che usavano un dato del dossier poi cambiato.
	Revisit []Summary `json:"revisit"`
	// Dispute: valutazioni con un disaccordo sull'esito che aspetta la sua decisione (disagreement.go).
	Dispute []Summary `json:"dispute"`
	// More: la coda ha altre voci oltre le prime InboxLimit (le più urgenti).
	More bool `json:"more"`
}

// InboxLimit: voci per coda se il client non chiede altro. Con 1.200 valutazioni in coda la
// risposta pesava 800 KB e 110 ms (benchmark 2026-11-24): si mostrano le più urgenti e
// l'interfaccia chiede il resto (limit) quando More è vero. InboxMax è il tetto della richiesta.
const (
	InboxLimit = 300
	InboxMax   = 5000
)

func (s *Service) Inbox(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Inbox, error) {
	return s.InboxN(ctx, tx, actor, InboxLimit)
}

// InboxN è Inbox con il numero di voci per coda (0 = InboxLimit).
func (s *Service) InboxN(ctx context.Context, tx pgx.Tx, actor engine.Actor, limit int) (*Inbox, error) {
	out := &Inbox{Compile: []Summary{}, Team: []Summary{}, Revisit: []Summary{}, Dispute: []Summary{}}
	if actor.MemberID == "" {
		return out, nil
	}
	if limit <= 0 {
		limit = InboxLimit
	}
	limit = min(limit, InboxMax)
	q := reviewsql.New(tx)
	// Ogni coda chiede una voce in più del limite: se arriva, ce ne sono altre (More).
	max := int32(limit) + 1
	var err error
	var more bool
	// Da compilare: questionari avviati o con una sezione assegnata (l'indice delle code è nella migrazione 0043).
	out.Compile, more, err = s.inboxQueue(ctx, tx, limit, func() ([]string, error) {
		return q.InboxCompileIDs(ctx, reviewsql.InboxCompileIDsParams{MemberID: actor.MemberID, MaxRows: max})
	})
	if err != nil {
		return nil, err
	}
	out.More = more
	// Da esaminare: i team di cui l'attore è responsabile o membro del gruppo. Senza team niente query.
	teams, err := q.TeamsOfMember(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	if len(teams) > 0 {
		out.Team, more, err = s.inboxQueue(ctx, tx, limit, func() ([]string, error) {
			return q.InboxTeamIDs(ctx, reviewsql.InboxTeamIDsParams{Teams: teams, MaxRows: max})
		})
		if err != nil {
			return nil, err
		}
		out.More = out.More || more
		out.Revisit, more, err = s.inboxQueue(ctx, tx, limit, func() ([]string, error) {
			return q.InboxRevisitIDs(ctx, reviewsql.InboxRevisitIDsParams{Teams: teams, MaxRows: max})
		})
		if err != nil {
			return nil, err
		}
		out.More = out.More || more
	}
	// Disaccordi da decidere: quelli dei team di cui l'attore è responsabile, se non ha deciso lui l'esito; a chi
	// amministra l'organizzazione quelli senza un livello sopra (l'esito l'ha dato il responsabile, o il team non ne ha uno).
	out.Dispute, more, err = s.inboxQueue(ctx, tx, limit, func() ([]string, error) {
		return q.InboxDisputeIDs(ctx, reviewsql.InboxDisputeIDsParams{MemberID: actor.MemberID, IsAdmin: engine.ActsAsAdmin(actor), MaxRows: max})
	})
	if err != nil {
		return nil, err
	}
	out.More = out.More || more
	tagRole(out.Dispute, "dispute")
	tagRole(out.Revisit, "revisit")
	tagRole(out.Compile, "compile")
	tagRole(out.Team, "team")
	return out, nil
}

func tagRole(items []Summary, role string) {
	for i := range items {
		items[i].Role = role
	}
}

// inboxQueue legge una coda: prima gli id delle più urgenti (solo ext_review, ordinata come
// l'indice delle code), poi il dettaglio con i join per quelle sole. Per scadenza, poi per
// creazione (gli id degli elementi sono ordinati nel tempo).
func (s *Service) inboxQueue(ctx context.Context, tx pgx.Tx, limit int, ids func() ([]string, error)) ([]Summary, bool, error) {
	list, err := ids()
	if err != nil || len(list) == 0 {
		return []Summary{}, false, err
	}
	more := len(list) > limit
	if more {
		list = list[:limit]
	}
	rows, err := reviewsql.New(tx).SummariesByIDs(ctx, list)
	if err != nil {
		return nil, false, err
	}
	return s.summariesOf(convertRows(rows, func(r reviewsql.SummariesByIDsRow) reviewsql.SummariesOfSubjectRow {
		return reviewsql.SummariesOfSubjectRow(r)
	}), orgCal(ctx, tx)), more, nil
}

// isTrue legge un booleano che le query con join laterali restituiscono come puntatore.
func isTrue(b *bool) bool { return b != nil && *b }

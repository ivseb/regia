package reviews

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	rows, err := tx.Query(ctx, `select rule_key, catalog_key, baselines, items from review_catalog_proposals
		where review_id = $1 order by created_at, rule_key`, reviewID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[CatalogProposal])
	if out == nil {
		out = []CatalogProposal{}
	}
	return out, err
}

// View restituisce la valutazione con questionario, risposte, valutazione delle condizioni,
// prescrizioni e permessi dell'attore.
func (s *Service) View(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
	}
	v := &View{Element: el, Outcomes: r.Outcomes}
	if v.Transitions, err = s.eng.Available(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	// Chi amministra vede anche i passaggi riservati agli altri ruoli («Invia al team», «Prendi in carico»):
	// li forza d'ufficio con la motivazione (engine/reserved.go).
	if engine.ActsAsAdmin(actor) {
		held, err := s.eng.Reserved(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		for _, h := range held {
			if h.Override {
				v.Transitions = append(v.Transitions, h)
			}
		}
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
	if err := tx.QueryRow(ctx, `select e.id, e.ref, e.title, q.key,
		(select c.version from questionnaire_templates c where c.key = q.key and c.status = 'published')
		from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		join questionnaire_templates q on q.id = $2
		where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1`, r.RequestID, r.TemplateID).
		Scan(&info.Request.ID, &info.Request.Key, &info.Request.Title, &info.TemplateKey, &info.TemplateCurrent); err != nil {
		return nil, err
	}
	if r.ImpactID != nil && r.OnProject {
		imp := Ref{}
		var app *string
		if err := tx.QueryRow(ctx, `select e.id, e.ref, e.title, ap.title
			from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
			left join ext_work_package x on x.tenant_id = e.tenant_id and x.element_id = e.id
			left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
			where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1`, *r.ImpactID).Scan(&imp.ID, &imp.Key, &imp.Title, &app); err != nil {
			return nil, err
		}
		info.Impact, info.Application = &imp, app
	} else if r.ImpactID != nil {
		imp := Ref{}
		var app string
		if err := tx.QueryRow(ctx, `select e.id, e.ref, e.title, ap.title
			from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
			join ext_impact x on x.tenant_id = e.tenant_id and x.element_id = e.id
			join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
			where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $1`, *r.ImpactID).Scan(&imp.ID, &imp.Key, &imp.Title, &app); err != nil {
			return nil, err
		}
		info.Impact, info.Application = &imp, &app
	}
	v.Review = info

	// Risposte con il nome di chi ha risposto.
	v.Answers = map[string]AnswerView{}
	ids := []string{}
	for _, a := range r.Answers {
		if a.By != nil {
			ids = append(ids, *a.By)
		}
	}
	names := map[string]string{}
	if len(ids) > 0 {
		rows, err := tx.Query(ctx, "select id::text, display_name from members where id::text = any($1)", ids)
		if err != nil {
			return nil, err
		}
		var id, name string
		if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error { names[id] = name; return nil }); err != nil {
			return nil, err
		}
	}
	for k, a := range r.Answers {
		av := AnswerView{Value: a.V, At: a.At, Source: a.Src, AI: a.AI}
		if a.By != nil {
			n := names[*a.By]
			av.By = &n
		}
		v.Answers[k] = av
	}
	rows, err := tx.Query(ctx, `select a.section_key, a.member_id::text, m.display_name from questionnaire_assignments a
		join members m on m.tenant_id = a.tenant_id and m.id = a.member_id where a.review_id = $1 order by a.section_key`, r.ID)
	if err != nil {
		return nil, err
	}
	if v.Assignments, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Assignment]); err != nil {
		return nil, err
	}
	if v.Prescriptions, err = prescriptions(ctx, tx, r.ID); err != nil {
		return nil, err
	}
	if v.RequirementProposals, err = requirementProposals(ctx, tx, r.ID); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `select id::text, name, size_bytes from attachments where element_id = $1 and removed_at is null order by created_at`, r.ID)
	if err != nil {
		return nil, err
	}
	if v.Attachments, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Attachment]); err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	v.Can = Can{Conflict: p.independent && p.conflict && (p.team || p.lead), IsTeam: p.team || p.lead, IsOwner: p.owner, Sections: []string{}}
	switch r.Stage {
	case StageCompile, StageClarification:
		v.Can.AnswerAll = p.owner || p.team
		if p.owner && !p.team && slices.ContainsFunc(def.Sections, func(s Section) bool { return s.FilledBy == "team" }) {
			// Ci sono sezioni solo del team: chi ha avviato il questionario compila le altre.
			v.Can.AnswerAll = false
			for _, s := range def.Sections {
				if s.FilledBy != "team" || slices.Contains(p.sections, s.Key) {
					v.Can.Sections = append(v.Can.Sections, s.Key)
				}
			}
		} else if !v.Can.AnswerAll {
			v.Can.Sections = append(v.Can.Sections, p.sections...)
		}
		v.Can.Assign = p.owner || p.team
	case StageExam:
		v.Can.AnswerAll = p.team
		v.Can.Assign = p.owner || p.team
		v.Can.Prescribe = p.team || p.canDecide(r)
		v.Can.Decide = p.canDecide(r)
	case StageSubmitted:
		v.Can.Assign = p.owner || p.team
		v.Can.ReadOnlyWhy = "inviata al team: in attesa della presa in carico"
	case StageConcluded:
		v.Can.ReadOnlyWhy = "valutazione conclusa"
	case StageCancelled:
		v.Can.ReadOnlyWhy = "valutazione annullata"
	}
	if r.Stage == StageExam && !p.team && !p.admin && v.Can.ReadOnlyWhy == "" {
		v.Can.ReadOnlyWhy = "in esame dal team " + r.Team
	}
	// Chi agisce, e l'amministratore che lo fa d'ufficio.
	if r.Stage != StageConcluded && r.Stage != StageCancelled {
		who, err := s.stageActors(ctx, tx, r)
		if err != nil {
			return nil, err
		}
		team, err := s.teamActors(ctx, tx, r)
		if err != nil {
			return nil, err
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
	v.Highlights = def.Highlights()
	if v.AIProposals, err = aiProposals(ctx, tx, r.ID, actor.MemberID); err != nil {
		return nil, err
	}
	v.Dossier = map[string]DossierEntry{}
	if def.hasDossier() {
		ts, err := s.dossierTargets(ctx, tx, r)
		if err != nil {
			return nil, err
		}
		v.Dossier = resolveDossier(def, ts, r.Answers)
		lang := i18n.Lang(ctx)
		for k, e := range v.Dossier {
			if a := appDatumOf(e.Key); a != nil {
				e.Name = i18n.Name(lang, a.Name)
				v.Dossier[k] = e
			}
		}
	}
	if v.CatalogProposals, err = catalogProposals(ctx, tx, r.ID); err != nil {
		return nil, err
	}
	if r.Stage == StageConcluded && r.SupersededBy == nil {
		if v.Revisit, err = revisitOf(ctx, tx, r.ID); err != nil {
			return nil, err
		}
		v.Can.ClearRevisit = v.Revisit != nil && (p.team || p.lead || p.owner || p.admin)
	}
	if r.Stage == StageConcluded {
		if v.Dispute, err = s.disputeOf(ctx, tx, r); err != nil {
			return nil, err
		}
		if v.Can.Dispute, err = s.canDispute(ctx, tx, p, r, v.Dispute); err != nil {
			return nil, err
		}
		if v.Dispute != nil && v.Dispute.Open && decidesDispute(p, r) {
			// Il livello sopra decide e, per farlo, rivede anche le prescrizioni.
			v.Can.DecideDispute, v.Can.Prescribe = true, true
			v.Dispute.ByAdmin = p.member != disputeLead(r) && disputeLead(r) != ""
		}
	}
	return v, nil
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

// Con le politiche di visibilità, un confronto diretto con coalesce può costringere
// Postgres a rileggere gli elementi dell'intera organizzazione per ogni valutazione.
// OFFSET 0 conserva le chiavi calcolate come colonne. Le letture laterali per chiave
// primaria restano puntuali anche quando la coda contiene solo poche valutazioni.
var selectSummary = `
	select e.id, e.ref, e.title, rt.key, rt.name, rt.scope, x.mandatory, t.name, x.stage,
	       coalesce(o.name, ''), coalesce(o.category, ''), re.ref, re.title,
	       case when ie.id is null then null else ie.ref end, ap.title,
	       x.due_on, x.paused_on is not null, x.outcome_label, x.outcome_polarity, x.required_total, x.required_missing,
	       x.superseded_by is not null, e.created_at, x.project_id is not null, ` + disputeOpenSQL("x") + `
	from ext_review x
	join lateral (select e.id,e.ref,e.title,e.space_id,e.state_id,e.created_at,e.number,e.tenant_id from elements e
		where e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) limit 1) e on true
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	join review_types rt on rt.tenant_id = x.tenant_id and rt.id = x.review_type_id
	join org_units t on t.tenant_id = x.tenant_id and t.id = x.unit_id
	cross join lateral (select coalesce(x.request_id, x.project_id) as id offset 0) re_key
	join lateral (select re.id,re.ref,re.title,re.space_id,re.tenant_id from elements re
		where (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) and re.tenant_id = x.tenant_id and re.id = re_key.id limit 1) re on true
	join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
	cross join lateral (select coalesce(x.impact_id, x.work_package_id) as id offset 0) ie_key
	left join lateral (select ie.id,ie.ref,ie.number,ie.space_id,ie.tenant_id from elements ie
		where (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id)) and ie.tenant_id = x.tenant_id and ie.id = ie_key.id limit 1) ie on true
	left join spaces is_ on is_.tenant_id = ie.tenant_id and is_.id = ie.space_id
	left join ext_impact xi on xi.tenant_id = x.tenant_id and xi.element_id = x.impact_id
	left join ext_work_package xw on xw.tenant_id = x.tenant_id and xw.element_id = x.work_package_id
	cross join lateral (select coalesce(xi.application_id, xw.application_id) as id offset 0) ap_key
	left join lateral (select ap.title from elements ap
		where (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = ap_key.id limit 1) ap on true`

func (s *Service) scanSummaries(rows pgx.Rows, cal *calendar.Calendar) ([]Summary, error) {
	today := s.today()
	// I giorni di ritardo si contano giorno per giorno: pochi valori diversi per molte righe.
	late := map[time.Time]int{}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Summary, error) {
		var x Summary
		err := r.Scan(&x.ID, &x.Key, &x.Title, &x.TypeKey, &x.TypeName, &x.Scope, &x.Mandatory, &x.Team, &x.Stage,
			&x.State, &x.StateCategory, &x.RequestKey, &x.RequestTitle, &x.ImpactKey, &x.Application,
			&x.DueOn, &x.Paused, &x.OutcomeLabel, &x.OutcomePolarity, &x.RequiredTotal, &x.RequiredMissing,
			&x.Superseded, &x.CreatedAt, &x.OnProject, &x.DisputeOpen)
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
		return x, err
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
	Facts   map[string]any `json:"facts"`   // conteggi per i gate
}

// ForElement elenca le valutazioni di una richiesta (comprese quelle dei suoi impatti) o
// di un impatto, con i tipi che l'attore può aprire.
func (s *Service) ForElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ElementReviews, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out := &ElementReviews{Items: []Summary{}, Types: []TypeOption{}, Impacts: []ImpactOption{}, Facts: map[string]any{}}
	var where string
	var req *engine.Element
	col := map[string]string{RequestType: "request_id", ImpactType: "impact_id", ProjectType: "project_id", WorkPackageType: "work_package_id"}[el.TypeKey]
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
	where = ` where x.` + col + ` = $1`
	cal := orgCal(ctx, tx)
	rows, err := tx.Query(ctx, selectSummary+where+` order by x.superseded_by is not null, coalesce(ie.number, 0), rt.name, e.number desc`, el.ID)
	if err != nil {
		return nil, err
	}
	if out.Items, err = s.scanSummaries(rows, cal); err != nil {
		return nil, err
	}
	f := engine.Facts{}
	count := func() error { return s.counts(ctx, tx, col, el.ID, f) }
	if el.TypeKey == ProjectType {
		// Anche le due parti per i cancelli: il progetto nell'insieme e i work package.
		count = func() error { return s.projectFacts(ctx, tx, el, f) }
	}
	if err := count(); err != nil {
		return nil, err
	}
	for k, v := range f {
		if len(v) == 1 {
			out.Facts[k] = v[0]
		} else {
			out.Facts[k] = v
		}
	}
	if req.StateCategory == "done" || req.StateCategory == "cancelled" {
		return out, nil
	}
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
			out.Types = append(out.Types, TypeOption{Key: t.Key, Name: t.Name, Scope: t.Scope, Team: t.Unit, Mandatory: t.Mandatory})
		}
	}
	if el.TypeKey == RequestType {
		rows, err := tx.Query(ctx, `select e.id, e.ref, ap.title from scope_impacts x
			join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
			left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
			join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
			where x.request_id = $1 and coalesce(o.category, '') <> 'cancelled' order by e.number`, el.ID)
		if err != nil {
			return nil, err
		}
		if out.Impacts, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ImpactOption]); err != nil {
			return nil, err
		}
	}
	if el.TypeKey == ProjectType {
		// Per i tipi con ambito work package: i work package aperti, con l'applicazione se c'è.
		rows, err := tx.Query(ctx, `select e.id, e.ref, coalesce(ap.title, e.title) from ext_work_package x
			join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
			left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
			left join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
			where x.project_id = $1 and coalesce(o.category, '') <> 'cancelled' order by e.number`, el.ID)
		if err != nil {
			return nil, err
		}
		if out.Impacts, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ImpactOption]); err != nil {
			return nil, err
		}
	}
	return out, nil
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
	var more bool
	var err error
	// Da compilare: questionari avviati o con una sezione assegnata (l'indice delle code è nella migrazione 0043).
	out.Compile, more, err = s.inboxQueue(ctx, tx, limit, `x.stage in ('compile','clarification')`+subjectOpen+`
		  and (exists (select 1 from questionnaire_assignments qa where qa.review_id = x.element_id and qa.member_id = $1)
		       or exists (select 1 from role_assignments sh join roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id
		                  where sh.element_id = x.element_id and ro.key = 'review_owner'
		                    and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, $1)))`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out.More = more
	// Da esaminare: i team di cui l'attore è responsabile o membro del gruppo. Senza team niente query.
	rows, err := tx.Query(ctx, `select u.id::text from org_units u
		where not u.archived and (u.manager_id = $1 or unit_has_member(u.id, $1))
		  and exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id)`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	teams, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if len(teams) > 0 {
		out.Team, more, err = s.inboxQueue(ctx, tx, limit, `x.stage in ('submitted','exam','clarification') and x.unit_id = any($1::uuid[])`+subjectOpen, teams)
		if err != nil {
			return nil, err
		}
		out.More = out.More || more
		out.Revisit, more, err = s.inboxQueue(ctx, tx, limit, `x.stage = 'concluded' and x.revisit_at is not null and x.unit_id = any($1::uuid[])`, teams)
		if err != nil {
			return nil, err
		}
		out.More = out.More || more
	}
	// Disaccordi da decidere: quelli dei team di cui l'attore è responsabile, se non ha deciso lui l'esito; a chi
	// amministra l'organizzazione quelli senza un livello sopra (l'esito l'ha dato il responsabile, o il team non ne ha uno).
	out.Dispute, more, err = s.inboxQueue(ctx, tx, limit, `x.stage = 'concluded' and `+disputeOpenSQL("x")+subjectOpen+`
		  and ((x.decided_by is distinct from $1
		        and exists (select 1 from org_units dt where dt.tenant_id = x.tenant_id and dt.id = x.unit_id and dt.manager_id = $1))
		    or ($2 and not exists (select 1 from org_units dt where dt.tenant_id = x.tenant_id and dt.id = x.unit_id
		        and dt.manager_id is not null and dt.manager_id is distinct from x.decided_by)))`, actor.MemberID, engine.ActsAsAdmin(actor))
	if err != nil {
		return nil, err
	}
	out.More = out.More || more
	for i := range out.Dispute {
		out.Dispute[i].Role = "dispute"
	}
	for i := range out.Revisit {
		out.Revisit[i].Role = "revisit"
	}
	for i := range out.Compile {
		out.Compile[i].Role = "compile"
	}
	for i := range out.Team {
		out.Team[i].Role = "team"
	}
	return out, nil
}

// subjectOpen: una valutazione aspetta qualcuno finché la richiesta o il progetto che la chiede è aperto. Chiusi o
// annullati (resolved_at pieno) non chiedono più niente; se si riaprono, la valutazione torna in coda.
const subjectOpen = ` and not exists (select 1 from elements su where su.tenant_id = x.tenant_id
		and su.id = coalesce(x.request_id, x.project_id) and su.resolved_at is not null)`

// inboxQueue legge una coda: prima gli id delle più urgenti (solo ext_review, ordinata come
// l'indice delle code), poi il dettaglio con i join per quelle sole. Per scadenza, poi per
// creazione (gli id degli elementi sono ordinati nel tempo).
func (s *Service) inboxQueue(ctx context.Context, tx pgx.Tx, limit int, where string, args ...any) ([]Summary, bool, error) {
	rows, err := tx.Query(ctx, `select x.element_id::text from ext_review x
		where x.superseded_by is null and `+where+`
		  and exists (select 1 from elements e where e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))
		order by x.due_on nulls last, x.element_id limit `+fmt.Sprint(limit+1), args...)
	if err != nil {
		return nil, false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(ids) == 0 {
		return []Summary{}, false, err
	}
	more := len(ids) > limit
	if more {
		ids = ids[:limit]
	}
	cal := orgCal(ctx, tx)
	rows, err = tx.Query(ctx, selectSummary+` where x.element_id = any($1::uuid[]) order by x.due_on nulls last, x.element_id`, ids)
	if err != nil {
		return nil, false, err
	}
	out, err := s.scanSummaries(rows, cal)
	if out == nil {
		out = []Summary{}
	}
	return out, more, err
}

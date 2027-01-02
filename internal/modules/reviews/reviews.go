// Package reviews sono le valutazioni con questionari del ciclo di vita della richiesta:
// team valutatori con SLA ed escalation, tipi di
// valutazione per richiesta o per impatto, modelli di questionario versionati con
// condizioni, precompilazioni e regole di derivazione, la valutazione come elemento
// "review" con il suo processo, la storia delle risposte e le prescrizioni proposte.
//
// Nessun contenuto è nel codice: team, tipi, modelli e processo arrivano dal pacchetto
// di partenza (starter/) e si modificano per tenant.
package reviews

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/modules"
	"regia/internal/platform/sqlval"
)

const (
	// TypeKey è il tipo di elemento «valutazione».
	TypeKey = "review"
	// SpaceKey è lo spazio «DEM» delle richieste, dove stanno anche le valutazioni.
	SpaceKey = "DEM" // le valutazioni stanno nello spazio delle richieste, come gli impatti
	// RequestType è il tipo della richiesta che si valuta.
	RequestType = "business_request"
	// ImpactType è il tipo dell'impatto che si valuta, per i tipi con ambito impatto.
	ImpactType = "impact"
	// Valutazioni sul progetto (docs/development/project-assessments.md).
	ProjectType = "project"
	// WorkPackageType è il tipo di elemento del work package, valutabile come il progetto.
	WorkPackageType = "work_package"

	// Ambiti dei tipi di valutazione.
	ScopeRequest = "request"
	// ScopeImpact: il tipo di valutazione si apre per ogni impatto della richiesta.
	ScopeImpact = "impact"
	// ScopeProject: il tipo di valutazione si apre sul progetto.
	ScopeProject = "project"
	// ScopeWorkPackage: il tipo di valutazione si apre sul work package.
	ScopeWorkPackage = "work_package"

	// Ruoli sulla valutazione.
	RoleOwner = "review_owner" // avvia e invia il questionario (PM, referente)
	// RoleCompiler è il ruolo di chi compila le sezioni del questionario che gli sono assegnate.
	RoleCompiler = "review_compiler" // compila le sezioni assegnate
	// RoleTeam è il ruolo assegnato al gruppo del team valutatore.
	RoleTeam = "reviewer" // il gruppo del team valutatore
	// RoleLead è il ruolo del responsabile del team valutatore.
	RoleLead = "review_lead" // il responsabile del team valutatore

	// Azioni delle regole di processo registrate dal modulo.
	ActionOpen = "open_review" // apre le valutazioni di un tipo (per la richiesta o per ogni impatto)
	// ActionSync è l'azione di processo che, su un impatto nuovo, riapplica le regole open_review della fase
	// in cui si trova la richiesta.
	ActionSync = "sync_reviews" // su un impatto nuovo: riapplica le regole open_review della fase della richiesta
	// ActionStage è l'azione di processo che porta la valutazione da uno stadio all'altro (compile, submitted,
	// exam, clarification, cancelled); la conclusione non passa da qui.
	ActionStage = "review_stage" // sulla valutazione: compile, submitted, exam, clarification, cancelled
)

// Stadi della valutazione (ext_review.stage).
const (
	StageCompile       = "compile"
	StageSubmitted     = "submitted"
	StageExam          = "exam"
	StageClarification = "clarification"
	StageConcluded     = "concluded"
	StageCancelled     = "cancelled"
)

var stages = []string{StageCompile, StageSubmitted, StageExam, StageClarification, StageCancelled}

// Service è il modulo. Now si può sostituire nei test per gli SLA.
type Service struct {
	eng *engine.Service
	Now func() time.Time
}

// Register collega il modulo al motore: fatti per i gate e azioni delle regole.
func Register(eng *engine.Service) *Service {
	s := &Service{eng: eng, Now: time.Now}
	eng.Facts(RequestType, s.requestFacts)
	eng.Facts(ImpactType, s.impactFacts)
	eng.Facts(TypeKey, s.reviewFacts)
	eng.Facts(ProjectType, s.projectFacts)
	eng.Facts(WorkPackageType, s.workPackageFacts)
	eng.OnFieldsChanged(s.onFieldsChanged)           // «da rivedere»: un dato del dossier cambia dopo la conclusione (dossier.go)
	eng.OnApplicationChanged(s.onApplicationChanged) // lo stesso per i dati dell'applicazione
	eng.OnVariantChanged(s.onVariantChanged)         // valutazioni che la nuova variante non chiede: non più necessarie (variant.go)
	eng.OnTransition(s.closeByAnswers)               // appena inviata, la valutazione che nessuno decide si chiude da sola (answers_close.go)
	eng.OnReviewSettings(engine.ReviewSettingsFuncs{Check: s.checkSettings, Apply: s.applySettings})
	eng.GateItems(s.gateItems) // chi sblocca il cancello delle valutazioni (ufficio.go)
	eng.Action(ActionOpen, s.actionOpen, s.checkOpen)
	eng.Action(ActionSync, s.actionSync)
	eng.Action(ActionStage, s.actionStage, checkStage)
	// Le valutazioni si leggono dalle richieste e dai progetti: senza nessuno dei due resterebbero aperte per nessuno.
	eng.ActionModule(modules.Demand, ActionOpen)
	eng.ActionModule(modules.Projects, ActionOpen)
	// Descrizioni per l'editor visuale dei processi.
	eng.DescribeAction(engine.ActionSchema{Kind: ActionOpen, Name: "Apri una valutazione",
		Description: "Apre una valutazione del tipo indicato: per la richiesta o il progetto, oppure una per ogni impatto o work package che soddisfa la condizione.",
		Fields: []engine.ActionField{
			{Key: "ref", Name: "Tipo di valutazione (chiave)", Kind: "text", Required: true,
				Help: "La chiave del tipo, da Configurazione → Valutazioni → Tipi (es. security_review)."},
			{Key: "when", Name: "Solo per gli impatti o i work package con", Kind: "text",
				Help: "Condizione sui fatti di ciascun impatto o work package, per i tipi con ambito impatto o work package (es. criticality: alta, critica)."},
		}})
	eng.DescribeAction(engine.ActionSchema{Kind: ActionSync, Name: "Allinea le valutazioni del nuovo impatto",
		Description: "Su un impatto creato dopo l'apertura delle valutazioni, applica le regole «apri una valutazione» della fase della richiesta.",
		Fields:      []engine.ActionField{}})
	eng.DescribeAction(engine.ActionSchema{Kind: ActionStage, Name: "Imposta lo stadio della valutazione",
		Description: "Usata dal processo delle valutazioni: compile, submitted, exam, clarification, cancelled.",
		Fields:      []engine.ActionField{{Key: "ref", Name: "Stadio", Kind: "text", Required: true}}})
	return s
}

type cachedTemplate struct {
	def     *Definition
	version int
}

var templateCache sync.Map // id della versione pubblicata → cachedTemplate

// ---------------------------------------------------------------------------
// Azioni delle regole

func (s *Service) checkOpen(ctx context.Context, tx pgx.Tx, a engine.Action) ([]string, error) {
	if a.Ref == "" {
		return []string{"indica in \"ref\" la chiave del tipo di valutazione"}, nil
	}
	scope, err := reviewsql.New(tx).TypeScope(ctx, a.Ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return []string{fmt.Sprintf("tipo di valutazione %q inesistente", a.Ref)}, nil
	}
	if err != nil {
		return nil, err
	}
	if (scope == ScopeRequest || scope == ScopeProject) && a.When != "" {
		return []string{"\"when\" dell'azione vale solo per i tipi con ambito impatto o work package: usa il \"when\" della regola"}, nil
	}
	// Il tipo di valutazione deve potersi aprire sugli elementi del processo.
	if typ := engine.RuleType(ctx); typ != "" && !slices.Contains(scopesOn(typ), scope) {
		return []string{engine.RuleProblem("validation.rule.review_scope",
			fmt.Sprintf("il tipo di valutazione %q (ambito %s) non si apre sugli elementi di questo processo", a.Ref, scope))}, nil
	}
	return nil, nil
}

// scopesOn: gli ambiti dei tipi di valutazione che si aprono dalle regole del processo di un tipo.
// Sulla richiesta e sull'impatto quelli della richiesta, sul progetto e sul work package quelli
// del progetto; su altri tipi nessuno (open_review non vi ha effetto).
func scopesOn(typeKey string) []string {
	switch typeKey {
	case RequestType, ImpactType:
		return []string{ScopeRequest, ScopeImpact}
	case ProjectType, WorkPackageType:
		return []string{ScopeProject, ScopeWorkPackage}
	}
	return nil
}

// onProjectScope dice se un ambito sta sul progetto (progetto o work package).
func onProjectScope(scope string) bool { return scope == ScopeProject || scope == ScopeWorkPackage }

func checkStage(_ context.Context, _ pgx.Tx, a engine.Action) ([]string, error) {
	if !slices.Contains(stages, a.Ref) {
		return []string{fmt.Sprintf("stadio %q non ammesso (%s)", a.Ref, strings.Join(stages, ", "))}, nil
	}
	return nil, nil
}

// actionOpen apre le valutazioni del tipo indicato.
//   - Sulla richiesta: per la richiesta (ambito richiesta) o per ogni impatto non annullato che
//     soddisfa "when" (ambito impatto). Su un impatto: solo per quell'impatto.
//   - Sul progetto: per il progetto (ambito progetto) o per ogni work package non annullato che
//     soddisfa "when" (ambito work package). Su un work package: solo per quello, oppure per il
//     suo progetto (ambito progetto).
//
// Una valutazione già aperta non si riapre.
func (s *Service) actionOpen(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	typ, err := s.reviewType(ctx, tx, a.Ref)
	if errors.Is(err, engine.ErrNotFound) {
		return "tipo di valutazione " + a.Ref + " inesistente", nil
	}
	if err != nil {
		return "", err
	}
	if typ.Archived {
		return "tipo di valutazione " + typ.Name + " archiviato", nil
	}
	if !slices.Contains(scopesOn(el.TypeKey), typ.Scope) {
		if scopesOn(el.TypeKey) == nil {
			return "open_review vale solo su richieste, impatti, progetti e work package", nil
		}
		return "il tipo di valutazione " + typ.Name + " non si apre su questo elemento (ambito " + typ.Scope + ")", nil
	}
	perItem := typ.Scope == ScopeImpact || typ.Scope == ScopeWorkPackage
	rootID, items, msg, err := s.openTargets(ctx, tx, el, perItem)
	if err != nil || msg != "" {
		return msg, err
	}
	sys := reader(actor.MemberID)
	req, err := s.eng.Get(ctx, tx, sys, rootID)
	if err != nil {
		return "", err
	}
	opened, msg, err := s.openForItems(ctx, tx, actor, typ, req, a, items, perItem)
	if err != nil || msg != "" {
		return msg, err
	}
	if len(opened) == 0 {
		return "", engine.ErrNoEffect
	}
	return typ.Name + ": " + strings.Join(opened, ", "), nil
}

// openTargets dice su quale richiesta o progetto si apre la valutazione e, per i tipi per impatto o work package, su quali elementi; un messaggio non vuoto spiega perché non c'è niente da aprire.
func (s *Service) openTargets(ctx context.Context, tx pgx.Tx, el *engine.Element, perItem bool) (string, []string, string, error) {
	var rootID string
	var err error
	var items []string
	switch el.TypeKey {
	case RequestType, ProjectType:
		rootID = el.ID
		if perItem {
			if el.TypeKey == ProjectType {
				items, err = reviewsql.New(tx).ReviewParentWorkPackageIDs(ctx, el.ID)
			} else {
				items, err = reviewsql.New(tx).ReviewParentImpactIDs(ctx, el.ID)
			}
			if err != nil {
				return "", nil, "", err
			}
		}
	default: // impatto o work package
		if el.ParentID == nil {
			return "", nil, "elemento senza richiesta o progetto", nil
		}
		rootID = *el.ParentID
		if perItem {
			items = []string{el.ID}
		}
	}
	return rootID, items, "", nil
}

// openForItems apre la valutazione per la richiesta o il progetto, oppure per ogni impatto o work package su cui la condizione della regola è vera; restituisce le chiavi aperte.
func (s *Service) openForItems(ctx context.Context, tx pgx.Tx, actor engine.Actor, typ *ReviewType, req *engine.Element, a engine.Action, items []string, perItem bool) ([]string, string, error) {
	sys := reader(actor.MemberID)
	var opened []string
	var err error
	if !perItem {
		r, err := s.open(ctx, tx, actor, typ, req, nil, a.Ref, true)
		if err != nil {
			return nil, "", err
		}
		if r != nil {
			opened = append(opened, r.Key)
		}
	} else {
		var c engine.Condition
		if a.When != "" {
			if c, err = engine.ParseCondition(a.When); err != nil {
				return nil, "condizione non valida: " + err.Error(), nil
			}
		}
		for _, id := range items {
			imp, err := s.eng.Get(ctx, tx, sys, id)
			if err != nil {
				return nil, "", err
			}
			if !c.Empty() {
				f, err := s.eng.ElementFacts(ctx, tx, imp)
				if err != nil {
					return nil, "", err
				}
				if !c.Eval(f) {
					continue
				}
			}
			r, err := s.open(ctx, tx, actor, typ, req, imp, a.Ref, true)
			if err != nil {
				return nil, "", err
			}
			if r != nil {
				opened = append(opened, r.Key)
			}
		}
	}
	return opened, "", nil
}

// actionSync: un impatto nuovo su una richiesta già entrata in una fase con regole
// open_review riceve le valutazioni di quelle regole.
func (s *Service) actionSync(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, _ engine.Action) (string, error) {
	if el.TypeKey != ImpactType || el.ParentID == nil {
		return "", engine.ErrNoEffect
	}
	req, err := s.eng.Get(ctx, tx, reader(actor.MemberID), *el.ParentID)
	if err != nil {
		return "", err
	}
	if req.StateCategory == "done" || req.StateCategory == "cancelled" {
		return "", engine.ErrNoEffect
	}
	if err := s.eng.RerunRules(ctx, tx, actor, req, "enter:"+req.State, ActionOpen); err != nil {
		return "", err
	}
	return "", engine.ErrNoEffect
}

// actionStage muove lo stadio della valutazione: le fasi del processo restano
// configurabili, il modulo sa solo cosa fare entrando in ciascuno stadio.
func (s *Service) actionStage(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != TypeKey {
		return "review_stage vale solo sulle valutazioni", nil
	}
	r, err := s.loadReview(ctx, tx, el.ID, true)
	if err != nil {
		return "", err
	}
	if r.Stage == StageConcluded && r.AnswersClose != "" {
		// Riaperta dopo essersi chiusa da sola: da qui in poi vale come una qualsiasi.
		if err := reviewsql.New(tx).SetAnswersClose(ctx, reviewsql.SetAnswersCloseParams{ElementID: el.ID}); err != nil {
			return "", err
		}
	}
	if (a.Ref == StageSubmitted || a.Ref == StageExam) && closesByAnswers(r) {
		// Nessun termine e nessun avviso al team: la chiude, o gliela consegna, closeByAnswers.
		if err := reviewsql.New(tx).SubmitReviewToAnswers(ctx, reviewsql.SubmitReviewToAnswersParams{ElementID: el.ID, Stage: a.Ref}); err != nil {
			return "", err
		}
		return "", engine.ErrNoEffect
	}
	today := s.today()
	note := ""
	switch a.Ref {
	case StageSubmitted:
		if note, err = s.submitToTeam(ctx, tx, actor, r, today); err != nil {
			return "", err
		}
	case StageExam:
		if err := s.resume(ctx, tx, r, a.Ref, today); err != nil {
			return "", err
		}
	case StageClarification, StageCompile:
		// Lo SLA si ferma mentre il team aspetta i compilatori.
		if err := reviewsql.New(tx).PauseReviewStage(ctx, reviewsql.PauseReviewStageParams{ElementID: el.ID, Stage: a.Ref, Today: today,
			CompileDueOn: s.compileDue(ctx, tx, r.CompileDays)}); err != nil {
			return "", err
		}
		if a.Ref == StageClarification {
			if err := s.notifyOwners(ctx, tx, actor, r, "clarification"); err != nil {
				return "", err
			}
		}
	case StageCancelled:
		if err := reviewsql.New(tx).CancelReview(ctx, el.ID); err != nil {
			return "", err
		}
		if err := s.requestActivity(ctx, tx, actor, r, "cancelled", r.head()); err != nil {
			return "", err
		}
	default:
		return "stadio " + a.Ref + " non ammesso", nil
	}
	if note == "" {
		return "", engine.ErrNoEffect
	}
	return note, nil
}

// submitToTeam consegna la valutazione al team: al primo invio parte il suo termine, poi riprende da dove si era fermato.
func (s *Service) submitToTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, today time.Time) (string, error) {
	note := ""
	if r.SubmittedAt == nil {
		due := orgCal(ctx, tx).AddWorkdays(today, r.SLADays)
		if err := reviewsql.New(tx).SubmitReview(ctx, reviewsql.SubmitReviewParams{ElementID: r.ID, Stage: StageSubmitted, DueOn: due}); err != nil {
			return "", err
		}
		note = "scadenza " + due.Format(time.DateOnly)
	} else if err := s.resume(ctx, tx, r, StageSubmitted, today); err != nil {
		return "", err
	}
	return note, s.notifyTeam(ctx, tx, actor, r, "submitted")
}

// resume riprende lo SLA dopo una sospensione: la scadenza slitta dei giorni lavorativi
// passati in attesa dei compilatori.
func (s *Service) resume(ctx context.Context, tx pgx.Tx, r *reviewRow, stage string, today time.Time) error {
	if r.PausedOn != nil && r.DueOn != nil {
		cal := orgCal(ctx, tx)
		n := cal.Late(*r.PausedOn, today)
		due := cal.AddWorkdays(*r.DueOn, n)
		return reviewsql.New(tx).ResumeReviewShifted(ctx, reviewsql.ResumeReviewShiftedParams{ElementID: r.ID, Stage: stage, DueOn: due, PausedDays: int32(n), RestartAlerts: n > 0})
	}
	return reviewsql.New(tx).ResumeReview(ctx, reviewsql.ResumeReviewParams{ElementID: r.ID, Stage: stage})
}

// compileDue è il giorno entro cui chi compila deve finire, contando da oggi; nil se il tipo non dà un termine.
func (s *Service) compileDue(ctx context.Context, tx pgx.Tx, days *int) *time.Time {
	if days == nil {
		return nil
	}
	due := orgCal(ctx, tx).AddWorkdays(s.today(), *days)
	return &due
}

func (s *Service) today() time.Time {
	t := s.Now().UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// ---------------------------------------------------------------------------
// Fatti per le condizioni

// counts conta le valutazioni attive (non annullate, non sostituite da una nuova) di una richiesta (comprese
// quelle dei suoi impatti), di un impatto, di un progetto o di un work package. Una valutazione conclusa con un
// disaccordo sull'esito ancora da decidere conta come aperta (disagreement.go).
func (s *Service) counts(ctx context.Context, tx pgx.Tx, id string, f engine.Facts) error {
	c, err := reviewsql.New(tx).ReviewCounts(ctx, reviewsql.ReviewCountsParams{Subject: id, Today: s.today()})
	if err != nil {
		return err
	}
	f.Set("assessments", int(c.Total))
	f.Set("open_assessments", int(c.Open))
	f.Set("open_mandatory_assessments", int(c.MandatoryOpen))
	f.Set("unfavorable_assessments", int(c.Negative))
	f.Set("late_assessments", int(c.Late))
	f.Set("directives", int(c.Prescriptions))
	vals := make([]any, len(c.Teams))
	for i, t := range c.Teams {
		vals[i] = t
	}
	f.Set("reviewer_teams", vals...)
	return nil
}

func (s *Service) requestFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	if err := s.counts(ctx, tx, el.ID, f); err != nil {
		return err
	}
	return s.revisitFacts(ctx, tx, el.ID, f)
}

func (s *Service) impactFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	if err := s.counts(ctx, tx, el.ID, f); err != nil {
		return err
	}
	return s.revisitFacts(ctx, tx, el.ID, f)
}

// projectFacts: le valutazioni del progetto, comprese quelle dei suoi work package (come la
// richiesta con i suoi impatti), più le due parti separate per i cancelli: quelle del progetto
// nell'insieme e quelle dei work package.
func (s *Service) projectFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	if err := s.counts(ctx, tx, el.ID, f); err != nil {
		return err
	}
	c, err := reviewsql.New(tx).ProjectReviewCounts(ctx, el.ID)
	if err != nil {
		return err
	}
	f.Set("open_mandatory_project_assessments", int(c.ProjectOpen))
	f.Set("unfavorable_project_assessments", int(c.ProjectNegative))
	f.Set("open_mandatory_work_package_assessments", int(c.WorkPackageOpen))
	f.Set("unfavorable_work_package_assessments", int(c.WorkPackageNegative))
	return s.revisitFacts(ctx, tx, el.ID, f)
}

// workPackageFacts: le valutazioni del work package e, per le condizioni delle regole che le
// aprono, criticità e funzione critica dell'applicazione che tocca.
func (s *Service) workPackageFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	if err := s.counts(ctx, tx, el.ID, f); err != nil {
		return err
	}
	if err := s.revisitFacts(ctx, tx, el.ID, f); err != nil {
		return err
	}
	a, err := reviewsql.New(tx).WorkPackageApplicationFacts(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	f.Set("application", &a.Title)
	if a.Criticality != nil {
		f.Set("criticality", *a.Criticality, critNames[*a.Criticality])
	}
	if a.SupportsCriticalFunction != nil {
		f.Set("critical_function", *a.SupportsCriticalFunction)
	}
	f.Set("data_classification", a.DataClassification)
	return nil
}

var critNames = map[string]string{"low": "bassa", "medium": "media", "high": "alta", "critical": "critica"}

func derefOr(p *string, def string) string {
	if p == nil || *p == "" {
		return def
	}
	return *p
}

// reviewFacts: stadio, esito, team, tipo, domande obbligatorie mancanti (calcolate sulle
// risposte e sui fatti correnti), prescrizioni accettate, ritardo.
func (s *Service) reviewFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	r, err := s.loadReview(ctx, tx, el.ID, false)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	f.Set("stage", r.Stage)
	f.Set("scope", r.Scope)
	f.Set("mandatory", r.Mandatory)
	f.Set("team", r.Team)
	f.Set("assessment_type", r.TypeKey, r.TypeName)
	if r.Outcome != nil {
		f.Set("outcome", *r.Outcome, sqlval.Deref(r.OutcomeLabel))
	}
	if r.DueOn != nil {
		f.Set("due_date", *r.DueOn)
		f.Set("days_late", orgCal(ctx, tx).Late(*r.DueOn, s.today()))
	}
	ev, def, err := s.evaluate(ctx, tx, r)
	if err != nil {
		return err
	}
	f.Set("missing_questions", len(def.missingOf(ev, false)))
	f.Set("mandatory_questions", ev.Required)
	accepted, err := reviewsql.New(tx).AcceptedPrescriptionCount(ctx, el.ID)
	if err != nil {
		return err
	}
	f.Set("directives", int(accepted))
	return nil
}

// reader è un attore di sola lettura per i caricamenti interni del modulo. Il motore usa
// l'id del membro per le bozze: senza un membro vale l'uuid nullo, che non ne ha.
func reader(memberID string) engine.Actor {
	if memberID == "" {
		memberID = "00000000-0000-0000-0000-000000000000"
	}
	return engine.Actor{MemberID: memberID, Permissions: []string{"element.read"}}
}

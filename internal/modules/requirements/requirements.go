// Package requirements sono i requisiti del ciclo di vita della richiesta: requisiti nati dalle prescrizioni accettate delle valutazioni,
// dalle baseline dei cataloghi o inseriti a mano, di progetto (la richiesta, condivisi da
// tutti gli impatti) o di singola applicazione (l'impatto); la matrice di tracciabilità
// requisiti × impatti con lo stato di ogni cella; la verifica con evidenze e firma; le
// deroghe con rischio residuo, scadenza e approvazione a soglie; il gate di rilascio per
// applicazione.
//
// Come per le valutazioni nessun contenuto è nel codice: processi, cataloghi, baseline,
// livelli di rischio e politica di approvazione arrivano dal pacchetto di partenza
// (starter/) e si modificano per tenant.
package requirements

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

const (
	TypeKey       = "requirement"
	ExceptionType = "exception"
	SpaceKey      = "DEM" // requisiti e deroghe stanno nello spazio delle richieste, come impatti e valutazioni
	RequestType   = "business_request"
	ImpactType    = "impact"
	ReviewType    = "review"
	// Il progetto e i suoi work package: i requisiti nati dalle valutazioni del progetto stanno sul
	// progetto, le celle della matrice sul work package.
	ProjectType     = "project"
	WorkPackageType = "work_package"

	// Ruoli sul requisito e sulla deroga.
	RoleOwner     = "requirement_owner"    // accetta e realizza (il referente del team o il PM)
	RoleVerifier  = "requirement_verifier" // verifica (i membri del team valutatore o i titolari di un ruolo)
	RoleRequester = "exception_requester"  // chi chiede la deroga (non la può approvare)

	// Azioni delle regole di processo registrate dal modulo.
	ActionStage     = "requirement_stage" // sul requisito: proposed, accepted, implementing, to_verify, verified, waived, not_applicable
	ActionBaseline  = "apply_baseline"    // su richiesta o impatto: applica le baseline di un catalogo
	ActionSync      = "sync_requirements" // su un impatto nuovo: celle dei requisiti di progetto e baseline della fase
	ActionException = "exception_stage"   // sulla deroga: draft, submitted, approved, rejected, expired, revoked

	// CheckRelease è il controllo del gate di rilascio sull'impatto.
	CheckRelease = "requisiti_rilascio"

	// RelOrigin collega il requisito alla valutazione da cui nasce.
	RelOrigin = "originates_from"

	// PolicyException è la politica di approvazione delle deroghe (approval_policies.stage).
	PolicyException  = "@exception"
	SubjectException = "exception"
)

// Stadi del requisito (ext_requirement.stage).
const (
	StageProposed      = "proposed"
	StageAccepted      = "accepted"
	StageImplementing  = "implementing"
	StageToVerify      = "to_verify"
	StageVerified      = "verified"
	StageWaived        = "waived"
	StageNotApplicable = "not_applicable"
)

var stages = []string{StageProposed, StageAccepted, StageImplementing, StageToVerify, StageVerified, StageWaived, StageNotApplicable}

// Stadi della deroga (ext_exception.stage).
var exceptionStages = []string{"draft", "submitted", "approved", "rejected", "expired", "revoked"}

// Service è il modulo. Now si può sostituire nei test per le scadenze delle deroghe.
type Service struct {
	eng *engine.Service
	ap  *approval.Service
	Now func() time.Time
}

// Register collega il modulo al motore: fatti, controllo del gate di rilascio, azioni
// delle regole, reazione all'esito delle valutazioni e all'approvazione delle deroghe.
func Register(eng *engine.Service, ap *approval.Service) *Service {
	s := &Service{eng: eng, ap: ap, Now: time.Now}
	eng.Facts(RequestType, s.requestFacts)
	eng.Facts(ImpactType, s.impactFacts)
	eng.Facts(ProjectType, s.requestFacts)
	eng.Facts(WorkPackageType, s.impactFacts)
	eng.Facts(TypeKey, s.requirementFacts)
	eng.Facts(ExceptionType, s.exceptionFacts)
	eng.Guard(CheckRelease, s.releaseGuard)
	eng.Action(ActionStage, s.actionStage, checkIn(stages, "stadio"))
	eng.Action(ActionBaseline, s.actionBaseline, s.checkBaseline)
	eng.Action(ActionSync, s.actionSync)
	eng.Action(ActionException, s.actionException, checkIn(exceptionStages, "stadio della deroga"))
	eng.OnTransition(s.onReviewConcluded)
	if ap != nil {
		ap.OnClose(SubjectException, s.closeException)
		ap.SeparateRequester(SubjectException)
	}
	coverage := []engine.FactInfo{
		{Key: "requirements", Name: "Requisiti applicabili", Kind: "number", Example: "8"},
		{Key: "open_requirements", Name: "Requisiti da accettare o realizzare", Kind: "number", Example: "3"},
		{Key: "requirements_to_verify", Name: "Requisiti in attesa di verifica", Kind: "number", Example: "2"},
		{Key: "verified_requirements", Name: "Requisiti verificati", Kind: "number", Example: "4"},
		{Key: "waived_requirements", Name: "Requisiti coperti da una deroga valida", Kind: "number", Example: "1"},
		{Key: "expired_waivers", Name: "Deroghe scadute non ancora sostituite", Kind: "number", Example: "0"},
		{Key: "release_ready", Name: "Tutti i requisiti verificati o in deroga valida", Kind: "bool", Values: []string{"sì", "no"}},
	}
	eng.DescribeFacts(RequestType, coverage...)
	eng.DescribeFacts(ImpactType, coverage...)
	eng.DescribeFacts(ProjectType, coverage...)
	eng.DescribeFacts(WorkPackageType, coverage...)
	eng.DescribeFacts(TypeKey,
		engine.FactInfo{Key: "stage", Name: "Stadio del requisito", Kind: "text", Values: stages, ValueNames: map[string]string{
			StageProposed: "da accettare", StageAccepted: "accettato", StageImplementing: "in realizzazione", StageToVerify: "da verificare",
			StageVerified: "verificato", StageWaived: "in deroga", StageNotApplicable: "non applicabile",
		}},
		engine.FactInfo{Key: "scope", Name: "Ambito", Kind: "text", Values: []string{"progetto", "applicazione"}},
		engine.FactInfo{Key: "origin", Name: "Origine", Kind: "text", Values: []string{"prescrizione", "catalogo", "manuale", "questionario"}},
		engine.FactInfo{Key: "category", Name: "Categoria", Kind: "text", Example: "Identità e accessi"},
		engine.FactInfo{Key: "verification", Name: "Criterio di verifica", Kind: "text", Values: []string{"manuale", "evidenza", "pentest", "audit"}},
	)
	eng.DescribeFacts(ExceptionType,
		engine.FactInfo{Key: "risk", Name: "Rischio residuo", Kind: "text", Example: "medio"},
		engine.FactInfo{Key: "risk_score", Name: "Punteggio del rischio residuo", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "due_date", Name: "Scadenza della deroga", Kind: "date", Example: "2027-06-30"},
		engine.FactInfo{Key: "days_to_due", Name: "Giorni alla scadenza", Kind: "number", Example: "30"},
		engine.FactInfo{Key: "ratification_denied", Name: "Decisione non ratificata dall'organo", Kind: "bool", Example: "sì"},
	)
	eng.DescribeAction(engine.ActionSchema{Kind: ActionBaseline, Name: "Applica le baseline di un catalogo",
		Description: "Crea i requisiti delle baseline la cui condizione è vera: quelle di applicazione per ogni impatto (sui suoi fatti), quelle di progetto sulla richiesta.",
		Fields: []engine.ActionField{
			{Key: "ref", Name: "Catalogo (chiave)", Kind: "text", Required: true,
				Help: "La chiave del catalogo, da Configurazione → Requisiti (es. sicurezza_applicativa)."},
			{Key: "when", Name: "Solo per gli impatti con", Kind: "text",
				Help: "Condizione aggiuntiva sui fatti di ciascun impatto (es. tipo_intervento: nuova)."},
		}})
	eng.DescribeAction(engine.ActionSchema{Kind: ActionSync, Name: "Allinea i requisiti del nuovo impatto",
		Description: "Su un impatto creato dopo: aggiunge le celle dei requisiti di progetto e applica le baseline previste dalla fase della richiesta.",
		Fields:      []engine.ActionField{}})
	eng.DescribeAction(engine.ActionSchema{Kind: ActionStage, Name: "Imposta lo stadio del requisito",
		Description: "Usata dal processo dei requisiti: proposed, accepted, implementing, to_verify, verified, waived, not_applicable.",
		Fields:      []engine.ActionField{{Key: "ref", Name: "Stadio", Kind: "text", Required: true}}})
	eng.DescribeAction(engine.ActionSchema{Kind: ActionException, Name: "Imposta lo stadio della deroga",
		Description: "Usata dal processo delle deroghe: draft, submitted (apre l'approvazione), approved, rejected, expired, revoked.",
		Fields:      []engine.ActionField{{Key: "ref", Name: "Stadio", Kind: "text", Required: true}}})
	return s
}

func checkIn(allowed []string, what string) engine.ActionCheck {
	return func(_ context.Context, _ pgx.Tx, a engine.Action) ([]string, error) {
		if !slices.Contains(allowed, a.Ref) {
			return []string{fmt.Sprintf("%s %q non ammesso (%s)", what, a.Ref, strings.Join(allowed, ", "))}, nil
		}
		return nil, nil
	}
}

func (s *Service) today() time.Time {
	t := s.Now().UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// reader è un attore di sola lettura per i caricamenti interni del modulo.
func reader(memberID string) engine.Actor {
	if memberID == "" {
		memberID = "00000000-0000-0000-0000-000000000000"
	}
	return engine.Actor{MemberID: memberID, Permissions: []string{"element.read"}}
}

func audited(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entity, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// typeExists dice se il tenant ha il tipo (il modulo può essere registrato sul motore anche
// in tenant non ancora configurati: lì non fa nulla).
func typeExists(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	return reqsql.New(tx).ElementTypeExists(ctx, key)
}

// setRole assegna un ruolo sull'elemento senza la notifica generica dei ruoli.
func setRole(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, role, memberID, groupID string) error {
	if memberID == "" && groupID == "" {
		return nil
	}
	added, err := reqsql.New(tx).AddMemberRole(ctx, reqsql.AddMemberRoleParams{ElementID: elementID, RoleKey: role,
		MemberID: sqlval.OptionalString(memberID), GroupID: sqlval.OptionalString(groupID)})
	if err != nil || added == 0 {
		return err
	}
	return engine.AddActivity(ctx, tx, elementID, actor.MemberID, "stakeholder", role, stakeholderActivity{MemberID: memberID, GroupID: groupID}, nil)
}

// holder è un titolare di ruolo: una persona, un gruppo o un'unità (con le sue persone, per gli avvisi).
type holder struct {
	member, group, unit string
	people              []string
}

// assign dà il ruolo al titolare sull'elemento.
func (h holder) assign(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, role string) error {
	if h.unit != "" {
		return setUnitRole(ctx, tx, actor, elementID, role, h.unit)
	}
	return setRole(ctx, tx, actor, elementID, role, h.member, h.group)
}

// verifierUnit cerca l'unità che verifica per codice o id.
func verifierUnit(ctx context.Context, tx pgx.Tx, ref string, active bool) (string, error) {
	return reqsql.New(tx).VerifierUnit(ctx, reqsql.VerifierUnitParams{Ref: ref, Active: active})
}

// setUnitRole assegna un ruolo sull'elemento a un'unità: ne fanno parte i suoi membri.
func setUnitRole(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, role, unitID string) error {
	added, err := reqsql.New(tx).AddUnitRole(ctx, reqsql.AddUnitRoleParams{ElementID: elementID, RoleKey: role, UnitID: unitID})
	if err != nil || added == 0 {
		return err
	}
	return engine.AddActivity(ctx, tx, elementID, actor.MemberID, "stakeholder", role, unitStakeholderActivity{UnitID: unitID}, nil)
}

// holdersOf: i titolari del primo ruolo presente, cercando negli elementi nell'ordine.
func holdersOf(ctx context.Context, tx pgx.Tx, roles []string, elements ...string) ([]holder, error) {
	for _, role := range roles {
		for _, id := range elements {
			if id == "" {
				continue
			}
			rows, err := reqsql.New(tx).RoleHolders(ctx, reqsql.RoleHoldersParams{ElementID: id, RoleKey: role})
			if err != nil {
				return nil, err
			}
			hs := make([]holder, len(rows))
			for i, r := range rows {
				hs[i] = holder{member: r.Member, group: r.Grp, unit: r.Unit, people: r.People}
			}
			if len(hs) > 0 {
				return hs, nil
			}
		}
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// Azione requirement_stage: le fasi restano configurabili, il modulo sa solo cosa fare
// entrando in ciascuno stadio.

func (s *Service) actionStage(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != TypeKey {
		return "requirement_stage vale solo sui requisiti", nil
	}
	q := reqsql.New(tx)
	prev, err := q.RequirementStageForUpdate(ctx, el.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", engine.ErrNoEffect
		}
		return "", err
	}
	if err := q.SetRequirementStage(ctx, reqsql.SetRequirementStageParams{ElementID: el.ID, Stage: a.Ref}); err != nil {
		return "", err
	}
	switch {
	case a.Ref == StageNotApplicable:
		// Non applicabile: tutte le celle escono dalla matrice, con la motivazione del passaggio.
		if err := q.ExcludeRequirementCells(ctx, reqsql.ExcludeRequirementCellsParams{ElementID: el.ID, DecidedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return "", err
		}
	case prev == StageNotApplicable:
		// Riaperto: le celle tornano applicabili e da realizzare.
		if err := q.ReopenRequirementCells(ctx, reqsql.ReopenRequirementCellsParams{ElementID: el.ID, DecidedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return "", err
		}
	}
	return "", engine.ErrNoEffect
}

// ---------------------------------------------------------------------------
// Prescrizioni accettate → requisiti

// onReviewConcluded: quando una valutazione arriva alla fase conclusiva con l'esito «con
// prescrizioni», ogni prescrizione accettata diventa un requisito: di applicazione se la
// valutazione è di un impatto, di progetto se è della richiesta. Verifica il team che ha
// prescritto.
func (s *Service) onReviewConcluded(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.TypeKey != ReviewType || ev.Element.StateCategory != "done" {
		return nil
	}
	if ok, err := typeExists(ctx, tx, TypeKey); err != nil || !ok {
		return err
	}
	outcome, err := reqsql.New(tx).ReviewOutcome(ctx, ev.Element.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if outcome.Polarity != "conditional" && outcome.Polarity != "positive" {
		return nil // non favorevole: nessun requisito (né da prescrizioni né dalle regole)
	}
	_, err = s.FromReview(ctx, tx, ev.Actor, ev.Element.ID)
	return err
}

// FromReview crea i requisiti dalle prescrizioni accettate di una valutazione conclusa che
// non li hanno ancora, dai requisiti proposti dalle regole del questionario e dalle voci del
// catalogo che le risposte accendono. È idempotente. Restituisce le chiavi create.
//
// Una valutazione di richiesta o di impatto mette i requisiti sulla richiesta (o sull'impatto). Una
// di progetto o di work package li mette sul progetto, con le celle della matrice sul work package
// (sul progetto: una cella per ogni work package).
func (s *Service) FromReview(ctx context.Context, tx pgx.Tx, actor engine.Actor, reviewID string) ([]string, error) {
	q := reqsql.New(tx)
	scope, err := q.ReviewScope(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	teamID, reviewKey := scope.TeamID, scope.Ref
	polarity, err := q.ReviewPolarity(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	if polarity == "negative" {
		return nil, nil
	}
	sub, found, err := s.reviewSubject(ctx, tx, reader(actor.MemberID), scope.RequestID, scope.ImpactID, scope.ProjectID, scope.WorkPackageID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	list, err := q.AcceptedPrescriptions(ctx, reqsql.AcceptedPrescriptionsParams{ReviewID: reviewID, Polarity: polarity})
	if err != nil {
		return nil, err
	}
	props, err := q.ReviewRequirementProposals(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	lits, err := q.ReviewCatalogProposals(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, p := range list {
		in := NewRequirement{Title: titleOf(p.Text), Text: p.Text, Category: p.Category, Origin: "prescription",
			ReviewID: reviewID, PrescriptionID: p.ID, Method: "manual", VerifierTeamID: teamID,
			Criterion: "Verifica del team che ha prescritto il requisito (" + reviewKey + ")."}
		el, err := s.create(ctx, tx, actor, sub, in)
		if err != nil {
			return nil, err
		}
		if el != nil {
			keys = append(keys, el.Key)
		}
	}
	for _, p := range props {
		title := strings.TrimSpace(p.Title)
		if title == "" {
			title = titleOf(p.Text)
		}
		in := NewRequirement{Title: title, Text: p.Text, Category: p.Category, Origin: "questionnaire",
			ReviewID: reviewID, RuleKey: p.RuleKey, Method: p.Method, Check: p.CheckKey, VerifierTeamID: teamID,
			Criterion: "Verifica del team che ha derivato il requisito dal questionario (" + reviewKey + ")."}
		el, err := s.create(ctx, tx, actor, sub, in)
		if err != nil {
			return nil, err
		}
		if el != nil {
			keys = append(keys, el.Key)
		}
	}
	// Le voci del catalogo accese dalle risposte: requisiti con origine catalogo, una volta sola anche
	// se più regole accendono la stessa voce (lo garantisce create).
	for _, l := range lits {
		created, err := s.applyCatalogTo(ctx, tx, actor, sub.target(), l.CatalogKey, l.Baselines, l.Items, reviewID)
		if err != nil {
			return nil, err
		}
		keys = append(keys, created...)
	}
	if len(keys) > 0 {
		if err := engine.AddActivity(ctx, tx, reviewID, actor.MemberID, "requirement", "created",
			requirementsCreatedActivity{Requirements: keys}, nil); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// reviewSubject trova su quale oggetto nascono i requisiti di una valutazione (progetto e work package, oppure richiesta e impatto); found è falso se non ne ha nessuno.
func (s *Service) reviewSubject(ctx context.Context, tx pgx.Tx, sys engine.Actor, requestIDp, impactID, projectID, wpID *string) (subject, bool, error) {
	var sub subject
	var err error
	switch {
	case projectID != nil:
		if sub.proj, err = s.eng.Get(ctx, tx, sys, *projectID); err != nil {
			return sub, false, err
		}
		if wpID != nil {
			if sub.wp, err = s.eng.Get(ctx, tx, sys, *wpID); err != nil {
				return sub, false, err
			}
		}
		// La richiesta d'origine (la prima confluita nel progetto), se c'è: serve a chi guarda le deroghe e i ruoli.
		if sub.req, err = s.originRequest(ctx, tx, sys, *projectID); err != nil {
			return sub, false, err
		}
	case requestIDp != nil:
		if sub.req, err = s.eng.Get(ctx, tx, sys, *requestIDp); err != nil {
			return sub, false, err
		}
		if impactID != nil {
			if sub.imp, err = s.eng.Get(ctx, tx, sys, *impactID); err != nil {
				return sub, false, err
			}
		}
	default:
		return sub, false, nil
	}
	return sub, true, nil
}

// titleOf ricava il titolo dal testo: la prima frase, al massimo 140 caratteri.
func titleOf(text string) string {
	t := strings.TrimSpace(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
	if i := strings.Index(t, ". "); i > 20 {
		t = t[:i]
	}
	r := []rune(t)
	if len(r) > 140 {
		t = strings.TrimSpace(string(r[:137])) + "…"
	}
	return strings.TrimSuffix(t, ".")
}

// ---------------------------------------------------------------------------
// Creazione del requisito

// NewRequirement è un requisito da creare.
type NewRequirement struct {
	Title, Text, Category string
	Origin                string // prescription | catalog | manual | questionnaire
	ReviewID              string
	RuleKey               string // regola del questionario (origine questionnaire)
	PrescriptionID        string
	CatalogKey            string
	CatalogVersion        int
	CatalogItemKey        string
	BaselineKey           string
	Method                string // manual | evidence
	Check                 string
	Criterion             string
	VerifierTeamID        string
	VerifierRole          string
}

// subject è l'oggetto su cui nasce un requisito: la richiesta, oppure un suo impatto; il progetto,
// oppure un suo work package. Per il progetto req è la richiesta d'origine, se ce n'è una.
type subject struct {
	req, imp *engine.Element
	proj, wp *engine.Element
}

// target è l'elemento più specifico: il work package, l'impatto, il progetto o la richiesta.
func (sb subject) target() *engine.Element {
	switch {
	case sb.wp != nil:
		return sb.wp
	case sb.imp != nil:
		return sb.imp
	case sb.proj != nil:
		return sb.proj
	}
	return sb.req
}

// parent è l'elemento sotto cui sta il requisito: l'impatto, la richiesta, il progetto.
func (sb subject) parent() *engine.Element {
	switch {
	case sb.imp != nil:
		return sb.imp
	case sb.proj != nil:
		return sb.proj
	}
	return sb.req
}

// main è la richiesta o il progetto (l'oggetto principale, senza impatto né work package).
func (sb subject) main() *engine.Element {
	if sb.proj != nil {
		return sb.proj
	}
	return sb.req
}

// create crea il requisito sulla richiesta o sul progetto (ambito di progetto) o sull'impatto o sul
// work package (ambito di applicazione), con le celle della matrice, i ruoli e la storia. Una voce
// di catalogo già presente sullo stesso oggetto o una prescrizione già trasformata non si ripetono
// (nil, nil). Un requisito di work package sta sul progetto, con la cella sul work package; uno di
// progetto ha una cella per ogni work package del progetto.
func (s *Service) create(ctx context.Context, tx pgx.Tx, actor engine.Actor, sub subject, in NewRequirement) (*engine.Element, error) {
	scope := "project"
	if sub.imp != nil || sub.wp != nil {
		scope = "application"
	}
	target := sub.target().ID
	q := reqsql.New(tx)
	// Una sola creazione alla volta per oggetto (le regole possono scattare in parallelo).
	if err := q.LockRequirementTarget(ctx, "req/"+target); err != nil {
		return nil, err
	}
	exists, err := requirementExists(ctx, q, target, in)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, nil
	}
	el, err := s.insertRequirementRow(ctx, tx, actor, q, sub, in, scope)
	if err != nil {
		return nil, err
	}
	if err := addRequirementCells(ctx, tx, q, sub, el.ID); err != nil {
		return nil, err
	}
	subRef, mainRef := "", sub.main().ID
	if sub.imp != nil || sub.wp != nil {
		subRef = target
	}
	ownerMembers, ownerGroups, err := s.assignRequirementRoles(ctx, tx, actor, q, sub, in, el.ID, subRef, mainRef)
	if err != nil {
		return nil, err
	}
	if in.ReviewID != "" {
		if err := q.AddOriginRelation(ctx, reqsql.AddOriginRelationParams{SourceID: el.ID, TargetID: in.ReviewID,
			CreatedBy: sqlval.OptionalString(actor.MemberID), Key: RelOrigin}); err != nil {
			return nil, err
		}
	}
	if el, err = s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := recordRequirementCreated(ctx, tx, actor, el, sub, in, scope, subRef, mainRef, ownerMembers, ownerGroups); err != nil {
		return nil, err
	}
	return el, nil
}

// insertRequirementRow crea l'elemento e la riga del requisito, con il metodo di verifica (di ripiego «manual») e il team verificatore controllato.
func (s *Service) insertRequirementRow(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *reqsql.Queries, sub subject, in NewRequirement, scope string) (*engine.Element, error) {
	parent := sub.parent()
	var impID, wpID, projID, reqID *string
	switch {
	case sub.wp != nil:
		wpID, projID = &sub.wp.ID, &sub.proj.ID
	case sub.proj != nil:
		projID = &sub.proj.ID
	case sub.imp != nil:
		impID = &sub.imp.ID
	}
	if sub.req != nil {
		reqID = &sub.req.ID
	}
	if in.Method == "" {
		in.Method = "manual"
	}
	if in.VerifierTeamID != "" {
		if _, err := verifierUnit(ctx, tx, in.VerifierTeamID, false); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, engine.NotFound("verifier", "team", "team verificatore inesistente")
			}
			return nil, err
		}
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeKey, Title: in.Title, BodyText: in.Text,
		ParentID: parent.ID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := q.InsertRequirement(ctx, reqsql.InsertRequirementParams{ElementID: el.ID, RequestID: reqID, ImpactID: impID, ProjectID: projID,
		WorkPackageID: wpID, Scope: scope, Origin: in.Origin, ReviewID: sqlval.OptionalString(in.ReviewID),
		PrescriptionID: sqlval.OptionalString(in.PrescriptionID), CatalogKey: sqlval.OptionalString(in.CatalogKey),
		CatalogVersion: optionalInt32(in.CatalogVersion), CatalogItemKey: sqlval.OptionalString(in.CatalogItemKey),
		BaselineKey: sqlval.OptionalString(in.BaselineKey), Category: strings.TrimSpace(in.Category), VerificationMethod: in.Method,
		VerificationCheck: sqlval.OptionalString(in.Check), VerificationCriterion: strings.TrimSpace(in.Criterion),
		VerifierUnitID: sqlval.OptionalString(in.VerifierTeamID), VerifierRole: sqlval.OptionalString(in.VerifierRole),
		RuleKey: sqlval.OptionalString(in.RuleKey)}); err != nil {
		return nil, err
	}
	return el, nil
}

// addRequirementCells crea le celle: l'impatto o il work package del requisito, oppure ogni impatto attivo della richiesta o ogni work package attivo del progetto.
func addRequirementCells(ctx context.Context, tx pgx.Tx, q *reqsql.Queries, sub subject, elID string) error {
	switch {
	case sub.imp != nil:
		return addCell(ctx, tx, elID, sub.req.ID, "", sub.imp.ID)
	case sub.wp != nil:
		return addCell(ctx, tx, elID, "", sub.proj.ID, sub.wp.ID)
	case sub.proj != nil:
		return q.AddProjectCells(ctx, reqsql.AddProjectCellsParams{RequirementID: elID, ProjectID: sub.proj.ID})
	}
	return q.AddRequestCells(ctx, reqsql.AddRequestCellsParams{RequirementID: elID, RequestID: sub.req.ID})
}

// requirementOwners sceglie chi realizza il requisito: il team del catalogo (se l'impostazione lo chiede), altrimenti i titolari dei ruoli, altrimenti chi lo crea.
func (s *Service) requirementOwners(ctx context.Context, tx pgx.Tx, q *reqsql.Queries, actor engine.Actor, sub subject, in NewRequirement, subRef, mainRef string) ([]holder, string, error) {
	ownerRoles := []string{"project_manager", "demand_manager"}
	if sub.imp != nil || sub.wp != nil {
		ownerRoles = []string{"team_lead", "technical_analyst"}
	}
	var owners []holder
	var ownerUnit string
	// Con l'impostazione «catalog_team» il responsabile segue il team del catalogo, come il verificatore: il
	// responsabile di quel team (o, se non ne ha uno, il suo gruppo). Senza team nella voce vale il solito.
	if in.VerifierTeamID != "" {
		st, err := loadSettings(ctx, tx)
		if err != nil {
			return nil, "", err
		}
		if st.OwnerFrom == OwnerFromCatalogTeam {
			lead, err := q.UnitManager(ctx, in.VerifierTeamID)
			if err != nil {
				return nil, "", err
			}
			if lead != nil {
				owners = []holder{{member: *lead}}
			} else {
				ownerUnit = in.VerifierTeamID
			}
		}
	}
	if len(owners) == 0 && ownerUnit == "" {
		var err error
		if owners, err = holdersOf(ctx, tx, ownerRoles, subRef, mainRef); err != nil {
			return nil, "", err
		}
	}
	if len(owners) == 0 && ownerUnit == "" && actor.MemberID != "" {
		owners = []holder{{member: actor.MemberID}}
	}
	return owners, ownerUnit, nil
}

// assignRequirementRoles assegna chi realizza (referente del team dell'impatto o del work package, altrimenti PM o demand manager) e chi verifica (il gruppo del team valutatore, oppure i titolari del ruolo indicato); restituisce chi avvisare.
func (s *Service) assignRequirementRoles(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *reqsql.Queries, sub subject, in NewRequirement, elID, subRef, mainRef string) ([]string, []string, error) {
	owners, ownerUnit, err := s.requirementOwners(ctx, tx, q, actor, sub, in, subRef, mainRef)
	if err != nil {
		return nil, nil, err
	}
	var ownerMembers, ownerGroups []string
	for _, h := range owners {
		if err := h.assign(ctx, tx, actor, elID, RoleOwner); err != nil {
			return nil, nil, err
		}
		ownerMembers, ownerGroups = append(append(ownerMembers, h.member), h.people...), append(ownerGroups, h.group)
	}
	if ownerUnit != "" {
		if err := setUnitRole(ctx, tx, actor, elID, RoleOwner, ownerUnit); err != nil {
			return nil, nil, err
		}
		people, err := q.UnitPeople(ctx, ownerUnit)
		if err != nil {
			return nil, nil, err
		}
		ownerMembers = append(ownerMembers, people...)
	}
	if in.VerifierTeamID != "" {
		if err := setUnitRole(ctx, tx, actor, elID, RoleVerifier, in.VerifierTeamID); err != nil {
			return nil, nil, err
		}
	} else if in.VerifierRole != "" {
		vs, err := holdersOf(ctx, tx, []string{in.VerifierRole}, subRef, mainRef)
		if err != nil {
			return nil, nil, err
		}
		for _, h := range vs {
			if err := h.assign(ctx, tx, actor, elID, RoleVerifier); err != nil {
				return nil, nil, err
			}
		}
	}
	return ownerMembers, ownerGroups, nil
}

// recordRequirementCreated scrive la creazione nella storia, nel registro e avvisa chi realizza il requisito.
func recordRequirementCreated(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, sub subject, in NewRequirement, scope, subRef, mainRef string, ownerMembers, ownerGroups []string) error {
	payload := requirementCreatedActivity{Requirement: el.Key, Title: el.Title, Origin: in.Origin, Scope: scope}
	for _, id := range []string{mainRef, subRef} {
		if id == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "requirement", "created", payload, nil); err != nil {
			return err
		}
	}
	auditPayload := requirementCreateAudit{Origin: in.Origin, Scope: scope, Request: sub.main().Key}
	if sub.proj != nil {
		auditPayload.Project = sub.proj.Key
	}
	if in.PrescriptionID != "" {
		auditPayload.prescriptionOrigin = &prescriptionOrigin{Prescription: in.PrescriptionID, Review: in.ReviewID}
	}
	if in.CatalogKey != "" {
		auditPayload.catalogOrigin = &catalogOrigin{Catalog: in.CatalogKey, CatalogVersion: in.CatalogVersion, Item: in.CatalogItemKey, Baseline: in.BaselineKey}
	}
	if err := audited(ctx, tx, actor, "requirement.create", TypeKey, el.ID, auditPayload); err != nil {
		return err
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRequirement, ElementID: el.ID, ActorID: actor.MemberID,
		Members: ownerMembers, Groups: ownerGroups}, requirementAssignedNotice{Event: "assigned", Origin: in.Origin})
	return err
}

// optionalInt32 passa NULL al database al posto dello zero.
func optionalInt32(n int) *int32 {
	if n == 0 {
		return nil
	}
	v := int32(n)
	return &v
}

// requirementExists dice se il requisito che nasce da una voce di catalogo, da una prescrizione o dal
// questionario c'è già: non si ripete.
func requirementExists(ctx context.Context, q *reqsql.Queries, target string, in NewRequirement) (bool, error) {
	switch in.Origin {
	case "catalog":
		return q.CatalogRequirementExists(ctx, reqsql.CatalogRequirementExistsParams{Target: target, CatalogKey: in.CatalogKey, ItemKey: in.CatalogItemKey})
	case "prescription":
		return q.PrescriptionRequirementExists(ctx, in.PrescriptionID)
	case "questionnaire":
		return q.QuestionnaireRequirementExists(ctx, reqsql.QuestionnaireRequirementExistsParams{ReviewID: in.ReviewID, RuleKey: in.RuleKey})
	}
	return false, nil
}

// addCell aggiunge la cella del requisito su un impatto (con la richiesta) o su un work package (con il
// progetto): l'oggetto principale è la richiesta oppure il progetto, l'altro resta vuoto.
func addCell(ctx context.Context, tx pgx.Tx, requirementID, requestID, projectID, targetID string) error {
	return reqsql.New(tx).AddCell(ctx, reqsql.AddCellParams{ID: db.NewID(), RequirementID: requirementID, RequestID: sqlval.OptionalString(requestID),
		ProjectID: sqlval.OptionalString(projectID), TargetID: targetID})
}

// actionSync: un impatto nuovo riceve le celle dei requisiti di progetto della richiesta e
// le baseline previste dalla fase in cui si trova la richiesta.
func (s *Service) actionSync(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, _ engine.Action) (string, error) {
	if el.TypeKey != ImpactType || el.ParentID == nil {
		return "", engine.ErrNoEffect
	}
	if ok, err := typeExists(ctx, tx, TypeKey); err != nil || !ok {
		return "", err
	}
	added, err := reqsql.New(tx).SyncImpactCells(ctx, reqsql.SyncImpactCellsParams{ImpactID: el.ID, RequestID: *el.ParentID})
	if err != nil {
		return "", err
	}
	req, err := s.eng.Get(ctx, tx, reader(actor.MemberID), *el.ParentID)
	if err != nil {
		return "", err
	}
	if req.StateCategory != "done" && req.StateCategory != "cancelled" {
		if err := s.eng.RerunRules(ctx, tx, actor, req, "enter:"+req.State, ActionBaseline); err != nil {
			return "", err
		}
	}
	if added == 0 {
		return "", engine.ErrNoEffect
	}
	return fmt.Sprintf("%d requisiti di progetto", added), nil
}

// ---------------------------------------------------------------------------
// Allineamento della fase del requisito allo stato delle sue celle

// phaseStages: per ogni versione di processo (immutabile), tipo di azione e stadio → la
// fase in cui si entra (dalle regole "enter:<fase>" con l'azione dello stadio).
var phaseStages sync.Map // id della versione → map[string]string ("tipo/stadio" → fase)

func (s *Service) phaseFor(ctx context.Context, tx pgx.Tx, el *engine.Element, kind, stage string) (string, error) {
	if el.ProcessVersionID == nil {
		return "", nil
	}
	if m, ok := phaseStages.Load(*el.ProcessVersionID); ok {
		return m.(map[string]string)[kind+"/"+stage], nil
	}
	raw, err := reqsql.New(tx).ProcessVersionDefinition(ctx, *el.ProcessVersionID)
	if err != nil {
		return "", err
	}
	var w struct {
		Rules []engine.Rule `json:"rules"`
	}
	if err := json.Unmarshal(raw, &w); err != nil {
		return "", err
	}
	m := map[string]string{}
	for _, r := range w.Rules {
		ph, ok := strings.CutPrefix(r.On, "enter:")
		if !ok || r.When != "" {
			continue
		}
		for _, a := range r.Actions {
			if a.Kind == ActionStage || a.Kind == ActionException {
				if _, seen := m[a.Kind+"/"+a.Ref]; !seen {
					m[a.Kind+"/"+a.Ref] = ph
				}
			}
		}
	}
	phaseStages.Store(*el.ProcessVersionID, m)
	return m[kind+"/"+stage], nil
}

// syncPhase porta il requisito nella fase che corrisponde alle sue celle: tutte verificate
// → verificato; verificate o in deroga → in deroga; il resto verificato, in deroga o da
// verificare → da verificare; con celle da realizzare un requisito già avanzato torna in
// realizzazione. Il passaggio è di sistema; se il processo non lo prevede si lascia stare.
func (s *Service) syncPhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, requirementID string) error {
	stage, err := reqsql.New(tx).RequirementStage(ctx, requirementID)
	if err != nil {
		return err
	}
	if stage == StageNotApplicable {
		return nil
	}
	rows, err := s.loadCells(ctx, tx, "x.element_id = $1", requirementID)
	if err != nil {
		return err
	}
	target := targetStage(rows, stage, s.today())
	if target == "" || target == stage {
		return nil
	}
	el, err := s.eng.Get(ctx, tx, reader(actor.MemberID), requirementID)
	if err != nil {
		return err
	}
	phase, err := s.phaseFor(ctx, tx, el, ActionStage, target)
	if err != nil || phase == "" || phase == el.State {
		return err
	}
	// Il passaggio è del sistema, a nome di chi ha causato il cambio (che può non avere
	// element.read: per esempio chi approva una deroga con un ruolo sulla sola deroga).
	sys := engine.Actor{AccountID: actor.AccountID, MemberID: actor.MemberID, IP: actor.IP, Permissions: []string{"element.read"}}
	if _, err := s.eng.Transition(ctx, tx, sys, requirementID, phase, "", engine.TransitionOpts{System: true}); err != nil {
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			return nil // il processo configurato non prevede il passaggio: la cella resta la fonte di verità
		}
		return err
	}
	return nil
}

// targetStage dice a quale stadio va il requisito secondo lo stato delle sue celle, o vuoto se non cambia nulla.
func targetStage(rows []cellRow, stage string, today time.Time) string {
	n, verified, waived, toVerify := 0, 0, 0, 0
	for _, r := range rows {
		if !r.relevant() {
			continue
		}
		n++
		switch r.status(today) {
		case "verified":
			verified++
		case "waived":
			waived++
		case "to_verify":
			toVerify++
		}
	}
	if n == 0 {
		return ""
	}
	target := ""
	switch {
	case verified == n:
		target = StageVerified
	case verified+waived == n:
		target = StageWaived
	case verified+waived+toVerify == n:
		target = StageToVerify
	case slices.Contains([]string{StageToVerify, StageVerified, StageWaived}, stage):
		target = StageImplementing
	}
	return target
}

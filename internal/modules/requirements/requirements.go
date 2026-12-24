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
	"regia/internal/modules/requirements/internal/reqsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

const (
	// TypeKey è il tipo di elemento «requisito».
	TypeKey = "requirement"
	// ExceptionType è il tipo di elemento «deroga» a un requisito.
	ExceptionType = "exception"
	// SpaceKey è lo spazio «DEM» che contiene requisiti e deroghe.
	SpaceKey = "DEM" // requisiti e deroghe stanno nello spazio delle richieste, come impatti e valutazioni
	// RequestType è il tipo della richiesta a cui i requisiti si riferiscono.
	RequestType = "business_request"
	// ImpactType è il tipo degli impatti, le colonne della matrice requisito per impatto.
	ImpactType = "impact"
	// ReviewType è il tipo delle valutazioni da cui nascono i requisiti.
	ReviewType = "review"
	// Il progetto e i suoi work package: i requisiti nati dalle valutazioni del progetto stanno sul
	// progetto, le celle della matrice sul work package.
	ProjectType = "project"
	// WorkPackageType è il tipo del work package, su cui stanno le celle della matrice dei requisiti di
	// progetto.
	WorkPackageType = "work_package"

	// Ruoli sul requisito e sulla deroga.
	RoleOwner = "requirement_owner" // accetta e realizza (il referente del team o il PM)
	// RoleVerifier è il ruolo di chi verifica il requisito e lo firma.
	RoleVerifier = "requirement_verifier" // verifica (i membri del team valutatore o i titolari di un ruolo)
	// RoleRequester è il ruolo di chi chiede la deroga; non la può approvare.
	RoleRequester = "exception_requester" // chi chiede la deroga (non la può approvare)

	// Azioni delle regole di processo registrate dal modulo.
	ActionStage = "requirement_stage" // sul requisito: proposed, accepted, implementing, to_verify, verified, waived, not_applicable
	// ActionBaseline è l'azione di processo che applica a una richiesta o a un impatto le baseline di un
	// catalogo di requisiti.
	ActionBaseline = "apply_baseline" // su richiesta o impatto: applica le baseline di un catalogo
	// ActionSync è l'azione di processo che, su un impatto nuovo, crea le celle dei requisiti di progetto e le
	// baseline della fase.
	ActionSync = "sync_requirements" // su un impatto nuovo: celle dei requisiti di progetto e baseline della fase
	// ActionException è l'azione di processo che porta la deroga da uno stadio all'altro (draft, submitted,
	// approved, rejected, expired, revoked).
	ActionException = "exception_stage" // sulla deroga: draft, submitted, approved, rejected, expired, revoked

	// CheckRelease è il controllo del gate di rilascio sull'impatto.
	CheckRelease = "requisiti_rilascio"

	// RelOrigin collega il requisito alla valutazione da cui nasce.
	RelOrigin = "originates_from"

	// PolicyException è la politica di approvazione delle deroghe (approval_policies.stage).
	PolicyException = "@exception"
	// SubjectException è il soggetto delle approvazioni delle deroghe nel motore delle approvazioni.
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

// verifierUnit cerca l'unità che verifica: quella della competenza indicata, o quella con quel codice o id. area è piena
// quando la competenza non ha ancora un'unità: il requisito resta da assegnare finché qualcuno non la indica.
func verifierUnit(ctx context.Context, tx pgx.Tx, ref string, active bool) (unitID, area string, err error) {
	row, err := reqsql.New(tx).VerifierUnit(ctx, reqsql.VerifierUnitParams{Ref: ref, Active: active})
	return row.UnitID, row.Area, err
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

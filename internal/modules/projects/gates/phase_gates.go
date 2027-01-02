package gates

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/itemssql"
)

// RequestGate chiede l'approvazione del cancello della fase nel motore delle approvazioni
// (politica «Cancello di fase» del tipo project, selezionata per fase). Se la regola non chiede firme non c'è
// niente da chiedere: controlla subito se il cancello si può aprire (automatic_gates.go).
func (s *Service) RequestGate(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID string) (*core.Phase, error) {
	return s.requestPhase(ctx, tx, actor, phaseID, "")
}

// RequestWaiver chiede l'approvazione del cancello di una fase come deroga, cioè anche se il cancello non ha i
// requisiti: serve un motivo con l'impatto, al massimo 500 caratteri. Valgono gli stessi controlli di
// RequestGate.
func (s *Service) RequestWaiver(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID, reason string) (*core.Phase, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || len([]rune(reason)) > 500 {
		return nil, engine.Invalid("reason", "Indica motivo e impatto della deroga, entro 500 caratteri")
	}
	return s.requestPhase(ctx, tx, actor, phaseID, reason)
}

func (s *Service) requestPhase(ctx context.Context, tx pgx.Tx, actor engine.Actor, phaseID, waiver string) (*core.Phase, error) {
	p, err := s.PhaseProject(ctx, tx, actor, phaseID)
	if err != nil {
		return nil, err
	}
	if ok, e := PhaseMandate(ctx, tx, actor, p.ID); e != nil || !ok {
		return nil, core.FirstErr(e, engine.ErrForbidden)
	}
	if s.Ap == nil {
		return nil, engine.InvalidCode("validation.projects.no_approvals", "gate", "il motore delle approvazioni non è disponibile")
	}
	q := itemssql.New(tx)
	gate, err := q.LockProjectGate(ctx, itemssql.LockProjectGateParams{PhaseID: phaseID, ProjectID: p.ID})
	if err != nil {
		return nil, err
	}
	if !engine.ActsAsAdmin(actor) {
		earlier, err := q.HasEarlierGate(ctx, phaseID)
		if err != nil {
			return nil, err
		}
		if earlier {
			return nil, engine.Invalid("phase", "Completa il cancello precedente prima di richiedere questa decisione")
		}
	}
	if !gate.GateEnabled {
		return nil, engine.InvalidCode("validation.projects.gate_off", "gate", "la fase non ha un cancello di approvazione")
	}
	name, status := gate.Name, gate.GateStatus
	if status == "pending" || status == "approved" {
		return nil, engine.InvalidParam("validation.projects.gate_status", "gate", "status", status, "il cancello è già %s", map[string]string{"pending": "in approvazione", "approved": "approvato"}[status])
	}
	auto, err := s.automaticGate(ctx, tx, p, phaseID, gate.GateContext)
	if err != nil {
		return nil, err
	}
	if auto {
		if waiver != "" {
			return nil, engine.InvalidCode("validation.projects.gate_automatic_waiver", "gate", "questo cancello non chiede firme: non c'è nessuno che possa firmare una deroga")
		}
		return s.checkNow(ctx, tx, actor, p, phaseID)
	}
	if err := s.checkGateDocuments(ctx, tx, actor, p.ID, phaseID, name); err != nil {
		return nil, err
	}
	label := core.GatePolicyStage + ": " + name
	if waiver != "" {
		label = "Deroga · " + name + " — " + waiver
	}
	facts, err := phaseFacts(ctx, tx, p.ID, gate.GateContext)
	if err != nil {
		return nil, err
	}
	facts.PhaseID = phaseID
	reqID, err := s.Ap.OpenSubjectWith(ctx, tx, actor, p, core.SubjectPhaseGate, core.GatePolicyStage, label, facts)
	if err != nil {
		return nil, err
	}
	if reqID == "" {
		return nil, engine.InvalidCode("validation.projects.gate_no_policy", "gate", "nessuna regola dice chi approva i cancelli di fase: impostala in «Chi approva»")
	}
	if err := q.StartGate(ctx, itemssql.StartGateParams{PhaseID: phaseID, RequestID: reqID, Waiver: waiver}); err != nil {
		return nil, err
	}
	return s.Phase(ctx, tx, p, phaseID)
}

// GateClosed applica l'esito dell'approvazione del cancello: approvato apre la fase
// successiva, respinto la blocca, rimandato torna da chiedere.
func (s *Service) GateClosed(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, outcome, comment string) error {
	status := map[string]string{"approved": "approved", "approved_with_conditions": "approved", "rejected": "rejected", "deferred": "open"}[outcome]
	if status == "" {
		status = "open"
	}
	phase, err := itemssql.New(tx).CloseGate(ctx, itemssql.CloseGateParams{RequestID: requestID, GateStatus: status})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, phase.ProjectID, actor.MemberID, "plan", "gate", GateOutcomeActivity{Phase: phase.Name, Outcome: outcome, Comment: comment}, nil); err != nil {
		return err
	}
	// Approvato questo, un cancello senza firma che viene dopo può non aspettare più niente.
	_, err = s.OpenReadyGates(ctx, tx, actor, phase.ProjectID)
	return err
}

// GateDetails completa le fasi con chi decide il cancello: in approvazione, gli assegnatari del passo
// attivo; deciso, chi ha deciso e con quale commento; da chiedere, il percorso viene risolto da openGateBody.
func GateDetails(ctx context.Context, tx pgx.Tx, projectID string, phases []core.Phase) error {

	for i := range phases {
		ph := &phases[i]
		ph.GateDeciders = []string{}
		if !ph.GateEnabled {
			continue
		}
		if ph.GateRequestID != nil && ph.GateStatus == "pending" {
			names, err := itemssql.New(tx).GateDeciders(ctx, *ph.GateRequestID)
			if err != nil {
				return err
			}
			for _, n := range names {
				if n != "" {
					ph.GateDeciders = append(ph.GateDeciders, n)
				}
			}
			if err := gateWaiting(ctx, tx, projectID, ph); err != nil {
				return err
			}
			continue
		}
		if ph.GateRequestID != nil && (ph.GateStatus == "approved" || ph.GateStatus == "rejected") {
			decision, err := itemssql.New(tx).GateDecision(ctx, *ph.GateRequestID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			ph.GateDecidedBy, ph.GateDecidedAt = decision.DisplayName, decision.DecidedAt
			if decision.Comment != nil {
				ph.GateComment = strings.TrimSpace(*decision.Comment)
			}
		}
	}
	return nil
}

// markPhaseLocks segna su ogni fase se chi guarda amministra, se manca il mandato e se la struttura è bloccata o congelata.
func markPhaseLocks(actor engine.Actor, p *core.Plan, mandate bool) {
	phases := p.Phases
	for i := range phases {
		ph := &phases[i]
		ph.Administrative = engine.ActsAsAdmin(actor)
		ph.NoMandate = !mandate
		ph.Frozen = !ph.Administrative && (p.Baseline != nil || !mandate)
		ph.StructureLocked = ph.Frozen || (!ph.Administrative && (ph.GateFromModel || ph.GateStatus == "pending" || ph.GateStatus == "approved"))
	}
}

// gateAsked dice se per la fase si deve chiedere il cancello (acceso, aperto o respinto).
func gateAsked(ph core.Phase) bool {
	return ph.GateEnabled && (ph.GateStatus == "open" || ph.GateStatus == "rejected")
}

// gateCases prepara i dati con cui il motore delle approvazioni sceglie la regola di ogni cancello da chiedere; i dati di un contesto si leggono una volta sola.
func gateCases(ctx context.Context, tx pgx.Tx, el *engine.Element, phases []core.Phase) (map[string]approval.Facts, error) {
	var e error
	ask := gateAsked
	contexts := map[string]approval.Facts{}
	cases := map[string]approval.Facts{}
	for _, ph := range phases {
		if !ask(ph) {
			continue
		}
		facts, ok := contexts[ph.GateContext]
		if !ok {
			facts, e = phaseFacts(ctx, tx, el.ID, ph.GateContext)
			if e != nil {
				return nil, e
			}
			contexts[ph.GateContext] = facts
		}
		facts.PhaseID = ph.ID
		cases[ph.ID] = facts
	}
	return cases, nil
}

// fillGateRoutes completa ogni cancello da chiedere con il percorso di approvazione, chi lo decide e, per un organo, i membri e la prossima seduta.
func fillGateRoutes(ctx context.Context, tx pgx.Tx, phases []core.Phase, cases map[string]approval.Facts, paths map[string]*approval.Route) error {
	var err error
	ask := gateAsked
	type agenda struct {
		members []string
		meeting *time.Time
	}
	bodies := map[string]agenda{}
	for i := range phases {
		ph := &phases[i]
		if !ask(*ph) {
			continue
		}
		ph.ChangeAuthorized, _ = cases[ph.ID].Extra["change_authorized"].(bool)
		ph.Route = paths[ph.ID]
		if ph.Route == nil || len(ph.Route.Entries) == 0 {
			continue
		}
		first := ph.Route.Entries[0]
		ph.GateSponsors = append(slices.Clone(first.Names), first.Substitutes...)
		if first.BodyID == "" {
			continue
		}
		a, ok := bodies[first.BodyID]
		if !ok {
			a.members, err = itemssql.New(tx).BodyMembers(ctx, first.BodyID)
			if err != nil {
				return err
			}
			if a.meeting, err = itemssql.New(tx).NextMeeting(ctx, first.BodyID); err != nil {
				return err
			}
			bodies[first.BodyID] = a
		}
		ph.GateBody, ph.GateBodyMembers, ph.GateMeetingAt = first.Label, a.members, a.meeting
	}
	return nil
}

// OpenGateBody completa i cancelli da chiedere con l'organo che li deciderebbe, chi ne fa parte e la sua prossima seduta.
// Non sta in loadPlan: per scegliere la regola il motore delle approvazioni legge i dati del progetto
// (projectFacts), che a loro volta leggono il piano.
func (s *Service) OpenGateBody(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, p *core.Plan) error {
	phases := p.Phases
	mandate, e := PhaseMandate(ctx, tx, actor, el.ID)
	if e != nil {
		return e
	}
	markPhaseLocks(actor, p, mandate)
	ask := gateAsked
	if s.Ap == nil || !slices.ContainsFunc(phases, ask) {
		return nil
	}
	cases, e := gateCases(ctx, tx, el, phases)
	if e != nil {
		return e
	}
	paths, err := s.Ap.PreviewCases(ctx, tx, actor, el, core.GatePolicyStage, cases)
	if err != nil {
		return err
	}
	if err := fillGateRoutes(ctx, tx, phases, cases, paths); err != nil {
		return err
	}
	return s.fillAutoGates(ctx, tx, el.ID, phases)
}

// La presenza di un change autorizzato è un fatto per l'iter del Deployment.
// Si richiede una corrispondenza univoca progetto → domanda → change → rilascio
// di produzione pianificato. Non equivale alla firma del cancello di progetto.
func phaseFacts(ctx context.Context, tx pgx.Tx, projectID, phase string) (approval.Facts, error) {
	authorized := false
	if strings.EqualFold(strings.TrimSpace(phase), "Deployment") {
		var err error
		authorized, err = itemssql.New(tx).AuthorizedChange(ctx, projectID)
		if err != nil {
			return approval.Facts{}, err
		}
	}
	// Il motore valuta fatti eterogenei indicizzati dalle chiavi delle condizioni configurate.
	return approval.Facts{Extra: map[string]any{"plan_phase": phase, "change_authorized": authorized}}, nil
}

// gateWaiting dice da quando aspetta il cancello in approvazione e, se decide un organo, quale, chi ne fa
// parte e la prossima seduta in cui il progetto è all'ordine del giorno.
func gateWaiting(ctx context.Context, tx pgx.Tx, projectID string, ph *core.Phase) error {
	q := itemssql.New(tx)
	steps, err := q.GateSteps(ctx, *ph.GateRequestID)
	if err == nil {
		ph.GateSince, ph.GateStep, ph.GateSteps = &steps.RequestedAt, int(steps.CurrentStep), int(steps.TotalSteps)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	body, err := q.GateBody(ctx, *ph.GateRequestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	ph.GateBody = body.Name
	if ph.GateBodyMembers, err = q.BodyMembers(ctx, body.ID); err != nil {
		return err
	}
	ph.GateMeetingAt, err = q.ProjectMeeting(ctx, itemssql.ProjectMeetingParams{BodyID: body.ID, ElementID: projectID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return nil
}

// Un incarico consultivo non autorizza modifiche alla struttura.
func PhaseMandate(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (bool, error) {
	if engine.ActsAsAdmin(a) {
		return true, nil
	}
	if ok, err := core.CanDecide(ctx, tx, a, id); ok || err != nil {
		return ok, err
	}
	return core.CanConfigureProcess(ctx, tx, a, id)
}

func (s *Service) checkGateDocuments(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, phaseID, name string) error {
	if s.DocsGate == nil {
		return nil
	}
	missing, block, err := s.DocsGate(ctx, tx, projectID, phaseID)
	if err != nil || len(missing) == 0 {
		return err
	}
	if block {
		return docsMissing(name, missing)
	}
	names := make([]string, 0, len(missing))
	for _, m := range missing {
		names = append(names, m.Name)
	}
	return engine.AddActivity(ctx, tx, projectID, actor.MemberID, "plan", "gate_docs_warning", GateDocsActivity{Phase: name, Documents: names}, nil)
}

// docsMissing è l'errore con i documenti richiesti che tengono chiuso il cancello.
func docsMissing(phase string, missing []core.MissingDoc) error {
	names := make([]string, 0, len(missing))
	keys := make([]string, 0, len(missing))
	for _, m := range missing {
		names = append(names, m.Name)
		keys = append(keys, m.PageKey)
	}
	list := strings.Join(names, ", ")
	// I parametri del catalogo includono i nomi e le pagine usati dal client per i collegamenti.
	return engine.InvalidParams("validation.projects.gate_docs_missing", "gate",
		map[string]any{"phase": phase, "count": len(missing), "documents": list,
			"doc_names": strings.Join(names, "\n"), "doc_pages": strings.Join(keys, "\n")},
		"la fase «%s» ha ancora %d documenti richiesti da approvare: %s", phase, len(missing), list)
}

// GateDocsActivity è il contenuto dell'evento di storia con i documenti allegati al cancello di una fase.
type GateDocsActivity struct {
	Phase     string   `json:"phase"`
	Documents []string `json:"documents"`
}

// GateCancelledActivity è il contenuto dell'evento di storia scritto quando il cancello di una fase è annullato.
type GateCancelledActivity struct {
	Phase string `json:"phase"`
	Why   string `json:"why"`
}

// GateOutcomeActivity è il contenuto dell'evento di storia con l'esito del cancello di una fase.
type GateOutcomeActivity struct {
	Phase   string `json:"phase"`
	Outcome string `json:"outcome"`
	Comment string `json:"comment"`
}

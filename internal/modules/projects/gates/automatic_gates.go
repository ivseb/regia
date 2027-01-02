package gates

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/platform/audit"
)

// Cancelli senza firma.
//
// In «Chi approva» l'organizzazione può scegliere, per tutti i cancelli di fase o per alcuni, che non serva nessuna
// firma (approval.Rule.Automatic): a dire che la fase è a posto bastano i documenti richiesti, che hanno già avuto
// la loro approvazione. Un cancello così non si chiede: si apre da solo quando i cancelli prima sono approvati e
// non manca nessuno dei documenti richiesti fino a quella fase.
//
// Contano anche i documenti delle fasi senza cancello che vengono prima: li controlla il primo cancello dopo di loro.
// Se fino al cancello precedente il piano documentale non chiede niente, non c'è un momento in cui la fase «è a posto»:
// il cancello si apre quando il lavoro della fase è concluso. Se non ha nemmeno del lavoro, non si apre da solo (un progetto
// appena nato si ritroverebbe i cancelli già aperti, prima di avere un piano): lo apre chi pianifica con
// «Controlla ora».
//
// Ogni cosa che può rendere vera la condizione chiama OpenReadyGates; ciò che sfugge (la regola cambiata su
// progetti già in corso) lo riprende il controllo a intervalli (automatic_sweep.go).

// Ciò che un cancello senza firma aspetta (core.AutoGate.Waits).
const (
	waitsPrevious  = "previous"  // il cancello di una fase prima
	waitsDocuments = "documents" // documenti richiesti e non approvati
	waitsWork      = "work"      // nessun documento richiesto: il lavoro della fase non è concluso
	waitsCheck     = "check"     // né documenti né lavoro: lo apre una persona
	waitsNothing   = "nothing"   // tutto a posto: si apre al prossimo controllo
)

// Perché un cancello si è aperto senza firma (GateOpenedActivity.Reason).
const (
	openedByDocuments = "documents"
	openedByWork      = "work"
	openedByCheck     = "check"
)

// GateOpenedActivity è il contenuto dell'evento di storia, della riga di registro e dell'avviso di un cancello che
// si è aperto senza firma.
type GateOpenedActivity struct {
	Event     string `json:"event,omitempty"`
	ProjectID string `json:"project_id,omitempty"`
	Phase     string `json:"phase"`
	// Reason: documents (i documenti richiesti sono approvati), work (il lavoro della fase è concluso e non c'erano
	// documenti richiesti), check (la fase era vuota e chi pianifica l'ha fatta passare).
	Reason string `json:"reason"`
}

// automaticGate dice se la regola applicabile al cancello non chiede firme.
func (s *Service) automaticGate(ctx context.Context, tx pgx.Tx, proj *engine.Element, phaseID, gateContext string) (bool, error) {
	if s.Ap == nil {
		return false, nil
	}
	if on, err := approval.HasAutomatic(ctx, tx, core.GatePolicyStage); err != nil || !on {
		return false, err
	}
	facts, err := phaseFacts(ctx, tx, proj.ID, gateContext)
	if err != nil {
		return false, err
	}
	facts.PhaseID = phaseID
	return s.Ap.Automatic(ctx, tx, proj, core.GatePolicyStage, facts)
}

// NeedsNoSignature dice se il cancello ancora chiuso di una fase si apre da solo, senza chiederlo a nessuno.
func (s *Service) NeedsNoSignature(ctx context.Context, tx pgx.Tx, projectID, phaseID string) (bool, error) {
	closed, err := itemssql.New(tx).ClosedGates(ctx, projectID)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(closed, func(g itemssql.ClosedGatesRow) bool { return g.ID == phaseID })
	if i < 0 {
		return false, nil
	}
	proj, err := s.Eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return false, err
	}
	return s.automaticGate(ctx, tx, proj, phaseID, closed[i].GateContext)
}

// gateWaits dice che cosa manca perché il cancello si apra da solo. I documenti contano sempre, anche se il piano
// documentale è impostato per avvisare soltanto: qui sono l'unico controllo rimasto.
func (s *Service) gateWaits(ctx context.Context, tx pgx.Tx, projectID string, g itemssql.ClosedGatesRow) (string, []core.MissingDoc, error) {
	if s.DocsGate != nil {
		missing, _, err := s.DocsGate(ctx, tx, projectID, g.ID)
		if err != nil {
			return "", nil, err
		}
		if len(missing) > 0 {
			return waitsDocuments, missing, nil
		}
	}
	switch {
	case g.HasDocuments:
		return waitsNothing, nil, nil
	case g.OpenItems > 0:
		return waitsWork, nil, nil
	case g.Items == 0:
		return waitsCheck, nil, nil
	}
	return waitsNothing, nil, nil
}

// OpenReadyGates apre, in ordine, i cancelli senza firma del progetto che non aspettano più niente, e dice quanti
// ne ha aperti. Si ferma al primo che aspetta qualcosa o qualcuno. Un cancello respinto prima che la regola
// cambiasse non si apre qui: la decisione di una persona la supera solo una persona («Controlla ora»).
func (s *Service) OpenReadyGates(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (int, error) {
	if s.Ap == nil {
		return 0, nil
	}
	if on, err := approval.HasAutomatic(ctx, tx, core.GatePolicyStage); err != nil || !on {
		return 0, err
	}
	q := itemssql.New(tx)
	// Due documenti approvati nello stesso momento: senza aspettarsi, ciascuno vedrebbe ancora mancare l'altro.
	if err := q.LockProject(ctx, projectID); err != nil {
		return 0, err
	}
	closed, err := q.ClosedGates(ctx, projectID)
	if err != nil || len(closed) == 0 {
		return 0, err
	}
	proj, err := s.Eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return 0, err
	}
	if proj.StateCategory == "done" || proj.StateCategory == "cancelled" {
		return 0, nil
	}
	opened := 0
	for _, g := range closed {
		if g.GateStatus != "open" {
			break
		}
		auto, err := s.automaticGate(ctx, tx, proj, g.ID, g.GateContext)
		if err != nil {
			return opened, err
		}
		if !auto {
			break
		}
		waits, _, err := s.gateWaits(ctx, tx, projectID, g)
		if err != nil {
			return opened, err
		}
		if waits != waitsNothing {
			break
		}
		if err := s.openAlone(ctx, tx, actor, proj, g, waits); err != nil {
			return opened, err
		}
		opened++
	}
	return opened, nil
}

// openAlone apre il cancello e ne lascia traccia: nella storia del progetto e a chi lo guida, con il perché; nel
// registro anche con chi ha fatto l'azione da cui è dipeso. Nella storia non compare un autore, perché nessuno ha
// deciso il cancello; fa eccezione la fase vuota, che passa solo se una persona lo chiede.
func (s *Service) openAlone(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, g itemssql.ClosedGatesRow, waits string) error {
	n, err := itemssql.New(tx).OpenGateAlone(ctx, g.ID)
	if err != nil || n == 0 {
		return err
	}
	what := GateOpenedActivity{Phase: g.Name, Reason: openedByDocuments}
	author := ""
	switch {
	case waits == waitsCheck:
		what.Reason, author = openedByCheck, actor.MemberID
	case !g.HasDocuments:
		what.Reason = openedByWork
	}
	if err := engine.AddActivity(ctx, tx, proj.ID, author, "plan", "gate_opened", what, nil); err != nil {
		return err
	}
	record := what
	record.ProjectID = proj.ID
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.gate.open", EntityType: "plan_phase", EntityID: g.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, record); err != nil {
		return err
	}
	return noticeGateOpened(ctx, tx, actor, proj.ID, what)
}

// noticeGateOpened avvisa i project manager: non avendo chiesto niente, non aspettano una risposta.
func noticeGateOpened(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, what GateOpenedActivity) error {
	role := "project_manager"
	rows, err := suppliersql.New(tx).RoleHolders(ctx, suppliersql.RoleHoldersParams{ElementID: &projectID, Key: &role})
	if err != nil || len(rows) == 0 {
		return err
	}
	notice := notify.Notice{Kind: notify.KindProject, ElementID: projectID, ActorID: actor.MemberID}
	for _, r := range rows {
		if r.MemberID != nil {
			notice.Members = append(notice.Members, *r.MemberID)
		}
		if r.GroupID != nil {
			notice.Groups = append(notice.Groups, *r.GroupID)
		}
	}
	what.Event = "gate_opened"
	_, err = notify.EmitPayload(ctx, tx, notice, what)
	return err
}

// checkNow è «Controlla ora» su un cancello senza firma: lo apre se non manca niente, altrimenti dice che cosa
// manca. Serve quando la regola è cambiata a progetto in corso e per le fasi senza documenti né lavoro.
func (s *Service) checkNow(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, phaseID string) (*core.Phase, error) {
	closed, err := itemssql.New(tx).ClosedGates(ctx, proj.ID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(closed, func(g itemssql.ClosedGatesRow) bool { return g.ID == phaseID })
	if i < 0 {
		return nil, engine.ErrNotFound
	}
	waits, missing, err := s.gateWaits(ctx, tx, proj.ID, closed[i])
	if err != nil {
		return nil, err
	}
	switch waits {
	case waitsDocuments:
		return nil, docsMissing(closed[i].Name, missing)
	case waitsWork:
		return nil, engine.InvalidParam("validation.projects.gate_work_open", "gate", "phase", closed[i].Name,
			"il cancello della fase «%s» si apre quando il lavoro della fase è concluso", closed[i].Name)
	}
	if err := s.openAlone(ctx, tx, actor, proj, closed[i], waits); err != nil {
		return nil, err
	}
	if _, err := s.OpenReadyGates(ctx, tx, actor, proj.ID); err != nil {
		return nil, err
	}
	return s.Phase(ctx, tx, proj, phaseID)
}

// fillAutoGates dice, per ogni cancello senza firma ancora chiuso, che cosa aspetta. L'elenco dei documenti si legge
// solo per il primo cancello chiuso: gli altri aspettano lui.
func (s *Service) fillAutoGates(ctx context.Context, tx pgx.Tx, projectID string, phases []core.Phase) error {
	if !slices.ContainsFunc(phases, func(ph core.Phase) bool { return ph.Route != nil && ph.Route.Automatic }) {
		return nil
	}
	closed, err := itemssql.New(tx).ClosedGates(ctx, projectID)
	if err != nil {
		return err
	}
	for i := range phases {
		ph := &phases[i]
		if ph.Route == nil || !ph.Route.Automatic {
			continue
		}
		at := slices.IndexFunc(closed, func(g itemssql.ClosedGatesRow) bool { return g.ID == ph.ID })
		if at < 0 {
			continue
		}
		ph.AutoGate = &core.AutoGate{Waits: waitsPrevious}
		if at == 0 {
			if ph.AutoGate.Waits, ph.AutoGate.Missing, err = s.gateWaits(ctx, tx, projectID, closed[at]); err != nil {
				return err
			}
		}
	}
	return nil
}

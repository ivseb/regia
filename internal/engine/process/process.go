package process

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/facts"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/audit"
)

// StartProcess sceglie il processo dell'elemento (il primo per priorità la cui
// condizione di applicabilità è vera), lo fissa alla versione corrente, porta
// l'elemento nella fase iniziale ed esegue le regole "create". Senza processi per il
// tipo non fa nulla: resta il workflow semplice.
func (s *Service) StartProcess(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) (*core.Element, error) {
	// Una versione la cui data di entrata in vigore è arrivata vale subito, anche se il lavoratore periodico non è ancora passato.
	if _, err := s.ActivateDue(ctx, tx); err != nil {
		return nil, err
	}
	rows, err := processsql.New(tx).PublishedProcessCandidates(ctx, el.TypeID)
	if err != nil {
		return nil, err
	}
	cands := make([]VariantCand, len(rows))
	for i, r := range rows {
		cands[i] = newProcessCandidate(r)
	}
	if len(cands) == 0 {
		return el, nil
	}
	lf := &facts.LazyFacts{S: s.factsService, El: el}
	var chosen *VariantCand
	for i, c := range cands {
		if c.When == "" {
			chosen = &cands[i]
			break
		}
		f, err := lf.Get(ctx, tx)
		if err != nil {
			return nil, err
		}
		cond, err := core.ParseCondition(c.When)
		if err != nil {
			return nil, core.InvalidValue("process", "il processo %q ha una condizione di applicabilità non valida: %v", c.Name, err)
		}
		if cond.Eval(f) {
			chosen = &cands[i]
			break
		}
	}
	if chosen == nil {
		return nil, core.Invalid("process", "nessun processo si applica a questo elemento: chiedi all'amministratore di processo")
	}
	t, err := core.LoadTypeByID(ctx, tx, el.TypeID)
	if err != nil {
		return nil, err
	}
	w, err := core.LoadVersion(ctx, tx, chosen.VersionID)
	if err != nil {
		return nil, err
	}
	initial, ok := core.FindState(core.PhaseStates(w, t.Options), w.Initial)
	if !ok {
		return nil, core.Invalid("process", "il processo %q non ha una fase iniziale valida", chosen.Name)
	}
	if err := processsql.New(tx).SetElementProcess(ctx, processsql.SetElementProcessParams{
		ID: el.ID, VersionID: chosen.VersionID, StateID: initial.ID}); err != nil {
		return nil, err
	}
	el.ProcessVersionID, el.StateID, el.State, el.StateCategory = &chosen.VersionID, &initial.ID, initial.Name, initial.Category
	if err := config.AddActivity(ctx, tx, el.ID, actor.MemberID, "process", "",
		map[string]any{"process": chosen.Name, "version": chosen.number, "state": initial.Name}, nil); err != nil {
		return nil, err
	}
	if err := s.RunRules(ctx, tx, actor, el, w, "create"); err != nil {
		return nil, err
	}
	// Avvisi dell'organizzazione sulla nascita della richiesta nel processo.
	if err := s.NotifyOrgRules(ctx, tx, actor, el, automation.OrgCreated, ""); err != nil {
		return nil, err
	}
	return s.Get(ctx, tx, config.ReadBack(actor), el.ID)
}

// AuditProcess registra un evento della configurazione dei processi.
func AuditProcess(ctx context.Context, tx pgx.Tx, actor core.Actor, action, processID string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "process", EntityID: processID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload})
}

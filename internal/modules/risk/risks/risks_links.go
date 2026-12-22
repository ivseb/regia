package risks

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/risksql"
)

// Tipi di progetto e richiesta (moduli projects e demand): il rischio li riguarda come un'applicazione.
const (
	projectType = "project"
	requestType = "business_request"
	// workPackageType: la parte del progetto; chi la segue vi collega i rischi della sua area.
	workPackageType = "work_package"
)

// LinkRisk collega il rischio a un'applicazione, un asset, un fornitore, un progetto o una richiesta (risk_of), oppure a
// un controllo (mitigates, dal controllo al rischio). Oltre a chi gestisce i rischi, il project manager collega i
// rischi ai progetti di cui è project manager.
func (s *Service) LinkRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, riskID, target string) error {
	if !actor.Has(core.PermAdmin) {
		t, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(target))
		if err != nil {
			return err
		}
		if ok, err := managesProject(ctx, tx, actor, t); err != nil || !ok {
			return errors.Join(err, engine.ErrForbidden)
		}
	}
	return s.linkRisk(ctx, tx, actor, riskID, target, false)
}

// linkRisk collega il rischio (permesso già controllato). Chi segnala (reported) collega solo
// ciò che è esposto: applicazioni, asset, fornitori, progetti e richieste, non i controlli che lo mitigano.
func (s *Service) linkRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, riskID, target string, reported bool) error {
	t, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(target))
	if errors.Is(err, engine.ErrNotFound) {
		return engine.NotFound("target", "element", "elemento %q inesistente", target)
	}
	if err != nil {
		return err
	}
	switch t.TypeKey {
	case core.AppType, core.AssetType, core.ProviderType, projectType, requestType, workPackageType:
		_, err = core.Relate(ctx, tx, actor, core.RelRiskOf, riskID, t.ID)
	case core.ControlType:
		if reported {
			return engine.InvalidCode("validation.risk.report_controls", "target", "i controlli che mitigano il rischio li collega il risk manager")
		}
		_, err = core.Relate(ctx, tx, actor, core.RelMitigates, t.ID, riskID)
	default:
		return engine.InvalidParams("validation.risk.link_target_kind", "target", map[string]any{"kind": t.TypeName}, "un rischio si collega ad applicazioni, asset, fornitori ICT, progetti, richieste o controlli (non a %s)", t.TypeName)
	}
	return err
}

// managesProject: l'elemento è un progetto e l'attore ne è il project manager.
func managesProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	switch el.TypeKey {
	case projectType:
		// Chi pianifica il progetto: i ruoli con quella capacità, non un nome fisso.
		return engine.HasRoleWith(ctx, tx, el.ID, actor.MemberID, engine.CapPlans)
	case workPackageType:
		// Chi segue la parte, oppure chi pianifica il suo progetto.
		if ok, err := engine.HasRoleWith(ctx, tx, el.ID, actor.MemberID, engine.CapPlansPart); err != nil || ok {
			return ok, err
		}
		projectID, err := risksql.New(tx).WorkPackageProject(ctx, el.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return engine.HasRoleWith(ctx, tx, projectID, actor.MemberID, engine.CapPlans)
	}
	return false, nil
}

// CanLinkToProject dice se l'attore può collegare rischi al progetto: chi gestisce i rischi o il suo project manager.
func CanLinkToProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, project *engine.Element) (bool, error) {
	if ok, err := core.TypeExists(ctx, tx, core.RiskType); err != nil || !ok {
		return false, err
	}
	if actor.Has(core.PermAdmin) {
		return true, nil
	}
	return managesProject(ctx, tx, actor, project)
}

// managesAnyProject: l'attore è project manager di almeno un progetto.
func managesAnyProject(ctx context.Context, tx pgx.Tx, actor engine.Actor) (bool, error) {
	if actor.MemberID == "" {
		return false, nil
	}
	plans, err := engine.RolesWith(ctx, tx, engine.CapPlans)
	if err != nil {
		return false, err
	}
	part, err := engine.RolesWith(ctx, tx, engine.CapPlansPart)
	if err != nil {
		return false, err
	}
	return risksql.New(tx).ManagesAnyProject(ctx, risksql.ManagesAnyProjectParams{Member: actor.MemberID, ProjectType: projectType,
		WorkPackageType: workPackageType, Plans: plans, Part: part})
}

// riskForLink trova il rischio da collegare o da scollegare. Chi lo può leggere lo risolve come sempre. Il
// project manager collega ai suoi progetti i rischi che trova per titolo (LinkableRisks) anche senza leggere
// il registro: per lui il rischio si risolve lo stesso, ma readable è falso e della scheda non torna nulla.
func (s *Service) riskForLink(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (el *engine.Element, readable bool, err error) {
	el, err = s.ResolveTyped(ctx, tx, actor, ref, core.RiskType)
	if err == nil {
		return el, true, nil
	}
	if !errors.Is(err, engine.ErrNotFound) || core.SeesAll(actor, core.RiskType) {
		return nil, false, err
	}
	if ok, e := managesAnyProject(ctx, tx, actor); e != nil || !ok {
		return nil, false, errors.Join(e, err)
	}
	el, err = s.ResolveTyped(ctx, tx, core.Reader(actor.MemberID), ref, core.RiskType)
	return el, false, err
}

// linkedView è ciò che torna dopo un collegamento o dopo averlo tolto: la scheda del rischio a chi lo legge, solo
// la chiave agli altri. Si guarda a cose fatte: il project manager legge i rischi collegati ai suoi progetti,
// quindi collegandone uno lo legge e togliendo il collegamento smette.
func (s *Service) linkedView(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, _ bool) (*RiskView, error) {
	readable, err := s.Eng.CanRead(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if !readable {
		return &RiskView{Key: el.Key, Targets: []core.Ref{}, Controls: []core.Ref{}, Incidents: []core.Ref{}, Can: map[string]bool{}}, nil
	}
	return s.RiskView(ctx, tx, actor, el.ID)
}

// LinkableRisks cerca per chiave o titolo i rischi aperti da collegare a un progetto: solo chiave e titolo,
// non il registro. Per chi legge i rischi e per chi è project manager di almeno un progetto.
func (s *Service) LinkableRisks(ctx context.Context, tx pgx.Tx, actor engine.Actor, q string, limit int, ids []string) ([]core.Ref, error) {
	if !core.SeesAll(actor, core.RiskType) {
		if ok, err := managesAnyProject(ctx, tx, actor); err != nil || !ok {
			return nil, errors.Join(err, engine.ErrForbidden)
		}
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := risksql.New(tx).LinkableRisks(ctx, risksql.LinkableRisksParams{Search: strings.TrimSpace(q), MaxRows: int32(limit), Ids: ids})
	if err != nil {
		return nil, err
	}
	found := make([]core.Ref, len(rows))
	for i, r := range rows {
		found[i] = core.Ref{ID: r.ID, Key: r.Key, Title: r.Title}
	}
	// Gli spazi riservati valgono anche qui: resta fuori ciò che l'attore non vedrebbe nemmeno in breve.
	out := found[:0]
	for _, r := range found {
		ok, err := s.Eng.CanRead(ctx, tx, actor.Brief(), r.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, r)
		}
	}
	return out, nil
}

// UnlinkRiskRef è UnlinkRisk che restituisce la vista del rischio (solo la chiave a chi non lo legge).
func (s *Service) UnlinkRiskRef(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, target string) (*RiskView, error) {
	el, readable, err := s.riskForLink(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if err := s.UnlinkRisk(ctx, tx, actor, el.ID, target); err != nil {
		return nil, err
	}
	return s.linkedView(ctx, tx, actor, el, readable)
}

// UnlinkRisk toglie il collegamento: chi gestisce i rischi li toglie tutti, il project manager solo quelli che ha
// messo lui sui suoi progetti.
func (s *Service) UnlinkRisk(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, target string) error {
	el, _, err := s.riskForLink(ctx, tx, actor, ref)
	if err != nil {
		return err
	}
	t, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(target))
	if err != nil {
		return err
	}
	if !actor.Has(core.PermAdmin) {
		if ok, err := managesProject(ctx, tx, actor, t); err != nil || !ok {
			return errors.Join(err, engine.ErrForbidden)
		}
		own, err := risksql.New(tx).OwnRelationExists(ctx, risksql.OwnRelationExistsParams{RelKey: core.RelRiskOf, SourceID: el.ID, TargetID: t.ID,
			CreatedBy: core.OptionalTrim(actor.MemberID)})
		if err != nil {
			return err
		}
		if !own {
			return engine.ErrForbidden
		}
	}
	if t.TypeKey == core.ControlType {
		return core.Unrelate(ctx, tx, actor, core.RelMitigates, t.ID, el.ID)
	}
	return core.Unrelate(ctx, tx, actor, core.RelRiskOf, el.ID, t.ID)
}

// LinkRiskRef è LinkRisk con il riferimento del rischio.
func (s *Service) LinkRiskRef(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, target string) (*RiskView, error) {
	el, readable, err := s.riskForLink(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if err := s.LinkRisk(ctx, tx, actor, el.ID, target); err != nil {
		return nil, err
	}
	return s.linkedView(ctx, tx, actor, el, readable)
}

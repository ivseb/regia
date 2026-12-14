package projects

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Regole tra richiesta e progetto (docs/sviluppo/automazioni.md, «Elementi collegati»).
//
// Il legame tra una richiesta e il suo progetto (project_requests) è un dato, e le regole del
// processo possono usarlo senza codice:
//
//   - eventi «linked:enter:<fase | significato:x | categoria:x>» sull'elemento: scattano quando
//     un elemento collegato (il progetto della richiesta, la richiesta d'origine del progetto)
//     entra in quella fase (engine/collegati.go);
//   - azione create_project, sulla richiesta: ne fa il progetto (come la creazione manuale e
//     quella automatica); non fa nulla se il progetto c'è già;
//   - azione register_in_portfolio, sul progetto nato senza richiesta: crea a ritroso la
//     richiesta d'origine, la collega e la lascia nella fase iniziale;
//   - set_linked_phase (azione del motore) porta gli elementi collegati in una fase;
//   - il fatto costo_pianificato del progetto, per confrontarlo con budget_approvato.
//
// Senza regole che li usino non cambia nulla: il comportamento di prima (projectMoved,
// requestMoved) resta com'è.

const (
	// ActionCreateProject: dalla richiesta nasce il progetto.
	ActionCreateProject = "create_project"
	// ActionRegisterInPortfolio: dal progetto senza richiesta nasce la richiesta d'origine.
	ActionRegisterInPortfolio = "register_in_portfolio"
	// FactPlannedCost: il costo pianificato del progetto, in euro.
	FactPlannedCost = "costo_pianificato"
	// FactStartedProjects: quanti progetti nati dalla richiesta sono partiti (in esecuzione, in chiusura o chiusi).
	FactStartedProjects = "progetti_avviati"
	// FactOpenProjects: quanti progetti nati dalla richiesta non sono né chiusi né annullati.
	FactOpenProjects = "progetti_aperti"
	// FactCancelledProjects: quanti progetti nati dalla richiesta sono stati annullati.
	FactCancelledProjects = "progetti_annullati"
)

// RetroRequest è la richiesta d'origine che nasce a ritroso da un progetto.
type RetroRequest struct {
	Title       string
	Description string
	UnitID      string // unità richiedente; vuoto = nessuna
	SponsorID   string // membro sponsor; vuoto = nessuno
}

// RetroRequestFunc crea una richiesta (il modulo della domanda, che questo pacchetto non conosce).
type RetroRequestFunc func(ctx context.Context, tx pgx.Tx, actor engine.Actor, in RetroRequest) (*engine.Element, error)

// RegisterLinkedRules registra sul motore il legame richiesta-progetto per le regole, le due
// azioni e il fatto del costo pianificato. createRequest può essere nil: senza, register_in_portfolio
// non si registra.
func (s *Service) RegisterLinkedRules(createRequest RetroRequestFunc) {
	eng := s.eng
	eng.LinkedElements(RequestType, func(ctx context.Context, tx pgx.Tx, el *engine.Element) ([]string, error) {
		return linkedIDs(ctx, tx, "select project_id::text from project_requests where request_id = $1 order by created_at", el.ID)
	})
	eng.LinkedElements(TypeProject, func(ctx context.Context, tx pgx.Tx, el *engine.Element) ([]string, error) {
		return linkedIDs(ctx, tx, "select request_id::text from project_requests where project_id = $1 order by created_at", el.ID)
	})

	eng.DescribeAction(engine.ActionSchema{Kind: ActionCreateProject, Name: "Crea il progetto dalla richiesta",
		Description: "Sulla richiesta: la fa diventare un progetto, con i dati, i ruoli e gli impatti come per la creazione a mano. " +
			"Se la richiesta ha già un progetto, o non è ancora approvata, non fa nulla.",
		Fields: []engine.ActionField{}})
	eng.Action(ActionCreateProject, s.actionCreateProject)

	eng.Facts(TypeProject, s.plannedCostFact)
	eng.DescribeFacts(TypeProject, engine.FactInfo{Key: FactPlannedCost,
		Name: "Costo pianificato del progetto (euro: la somma delle stime di costo delle sue parti)", Kind: "number", Example: "50000"})

	eng.Facts(TypeProject, s.partsToAcceptFact)
	eng.DescribeFacts(TypeProject, engine.FactInfo{Key: FactPartsToAccept,
		Name: "Parti del progetto che la loro area non ha ancora accettato", Kind: "number", Example: "0"})

	eng.Facts(RequestType, s.startedProjectsFact)
	eng.DescribeFacts(RequestType, engine.FactInfo{Key: FactStartedProjects,
		Name: "Progetti della richiesta già partiti (in esecuzione, in chiusura o chiusi)", Kind: "number", Example: "1"},
		engine.FactInfo{Key: FactOpenProjects, Name: "Progetti della richiesta ancora aperti (né chiusi né annullati)", Kind: "number", Example: "0"},
		engine.FactInfo{Key: FactCancelledProjects, Name: "Progetti della richiesta annullati", Kind: "number", Example: "0"})

	if createRequest == nil {
		return
	}
	eng.DescribeAction(engine.ActionSchema{Kind: ActionRegisterInPortfolio, Name: "Registra il progetto nel portafoglio",
		Description: "Sul progetto nato senza richiesta: crea la richiesta d'origine (titolo e descrizione del progetto, stessa unità e stesso sponsor se ci sono), " +
			"la collega al progetto e la lascia nella fase iniziale. Se il progetto ha già una richiesta, non fa nulla.",
		Fields: []engine.ActionField{}})
	eng.Action(ActionRegisterInPortfolio, func(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
		return s.actionRegisterInPortfolio(ctx, tx, actor, el, createRequest)
	})
}

func linkedIDs(ctx context.Context, tx pgx.Tx, q, id string) ([]string, error) {
	rows, err := tx.Query(ctx, q, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// plannedCostFact: la somma delle stime di costo degli impatti (non annullati) delle richieste
// d'origine, in euro. Senza stime il fatto manca: «costo_pianificato: assente».
func (s *Service) plannedCostFact(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	var cents *int64
	// Ogni parte conta con la stima scritta da chi la segue; se manca, con quella dell'area toccata da cui nasce.
	// Le aree toccate che non sono ancora una parte del progetto contano con la loro stima.
	if err := tx.QueryRow(ctx, `select case when count(c) = count(*) then sum(c) end from (
		select coalesce(w.estimate_cost_cents, x.estimate_cost_cents) c from ext_work_package w
		join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join ext_impact x on x.tenant_id = w.tenant_id and x.element_id = coalesce(w.impact_id, w.restart_impact_id)
		where w.project_id = $1 and coalesce(o.category, '') <> 'cancelled'
		union all
		select x.estimate_cost_cents from delivery_impacts x
		join project_requests pr on pr.tenant_id = x.tenant_id and pr.request_id = x.request_id and pr.project_id = $1
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where coalesce(o.category, '') <> 'cancelled' and not exists (select 1 from ext_work_package w
			join elements we on we.tenant_id = w.tenant_id and we.id = w.element_id and we.deleted_at is null
			where w.project_id = $1 and coalesce(w.impact_id, w.restart_impact_id) = x.element_id)) s`, el.ID).Scan(&cents); err != nil {
		return err
	}
	if cents != nil {
		f.Set(FactPlannedCost, float64(*cents)/100)
	}
	return nil
}

// startedProjectsFact: quanti progetti nati dalla richiesta sono già partiti, e quanti sono ancora aperti. Servono
// ai cancelli che lasciano andare la richiesta in esecuzione, e poi chiuderla, solo insieme al suo progetto.
func (s *Service) startedProjectsFact(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	ids, err := linkedIDs(ctx, tx, `select pr.project_id::text from project_requests pr
		join elements e on e.tenant_id = pr.tenant_id and e.id = pr.project_id and e.deleted_at is null
		where pr.request_id = $1`, el.ID)
	if err != nil {
		return err
	}
	n, open, cancelled := 0, 0, 0
	for _, id := range ids {
		m, cat, err := s.eng.MeaningOfElement(ctx, tx, id)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if m == engine.MeaningEsecuzione || m == engine.MeaningChiusura || cat == "done" {
			n++
		}
		if cat != "done" && cat != "cancelled" {
			open++
		}
		if cat == "cancelled" {
			cancelled++
		}
	}
	f.Set(FactStartedProjects, float64(n))
	f.Set(FactOpenProjects, float64(open))
	f.Set(FactCancelledProjects, float64(cancelled))
	return nil
}

func (s *Service) actionCreateProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != RequestType {
		return "create_project vale solo sulle richieste", nil
	}
	if ok, err := installed(ctx, tx); err != nil || !ok {
		return "", firstErr(err, engine.ErrNoEffect)
	}
	var has bool
	// Un progetto annullato non conta: la richiesta che rientra in portafoglio ne fa nascere uno nuovo (fromRequest).
	if err := tx.QueryRow(ctx, `select exists (select 1 from project_requests pr
		join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id
		left join options o on o.tenant_id = p.tenant_id and o.id = p.state_id
		where pr.request_id = $1 and coalesce(o.category, '') <> 'cancelled')`, el.ID).Scan(&has); err != nil {
		return "", err
	}
	if has {
		return "", engine.ErrNoEffect
	}
	ok, err := requestApproved(ctx, tx, el)
	if err != nil {
		return "", err
	}
	if !ok {
		return "la richiesta non è ancora approvata: progetto non creato", nil
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return "", err
	}
	proj, _, err := s.fromRequest(ctx, sp, sysActor(actor), el, "")
	if err != nil {
		_ = sp.Rollback(ctx)
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			return "progetto non creato: " + ve.Error(), nil
		}
		return "", err
	}
	if err := sp.Commit(ctx); err != nil {
		return "", err
	}
	return "creato il progetto " + proj.Key, nil
}

func (s *Service) actionRegisterInPortfolio(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, create RetroRequestFunc) (string, error) {
	if el.TypeKey != TypeProject {
		return "register_in_portfolio vale solo sui progetti", nil
	}
	var has bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from project_requests where project_id = $1)", el.ID).Scan(&has); err != nil {
		return "", err
	}
	if has {
		return "", engine.ErrNoEffect
	}
	// Stessa unità e stesso sponsor del progetto, se ci sono.
	var sponsor, unit *string
	if err := tx.QueryRow(ctx, `select
		(select sh.member_id::text from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		   where sh.element_id = $1 and r.key = 'sponsor' and sh.member_id is not null order by sh.created_at limit 1),
		(select sh.org_unit_id::text from stakeholders sh where sh.element_id = $1 and sh.org_unit_id is not null order by sh.created_at limit 1)`,
		el.ID).Scan(&sponsor, &unit); err != nil {
		return "", err
	}
	in := RetroRequest{Title: el.Title, Description: el.BodyText}
	if sponsor != nil {
		in.SponsorID = *sponsor
	}
	if unit != nil {
		in.UnitID = *unit
	}
	sys := sysActor(actor)
	sp, err := tx.Begin(ctx)
	if err != nil {
		return "", err
	}
	req, err := create(ctx, sp, sys, in)
	if err == nil {
		_, err = sp.Exec(ctx, `insert into project_requests (tenant_id, project_id, request_id) values (app_tenant(), $1, $2) on conflict do nothing`, el.ID, req.ID)
	}
	if err != nil {
		_ = sp.Rollback(ctx)
		var ve *engine.ValidationError
		if errors.As(err, &ve) || errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			return "richiesta non creata: " + err.Error(), nil
		}
		return "", err
	}
	if err := sp.Commit(ctx); err != nil {
		return "", err
	}
	if err := engine.AddActivity(ctx, tx, req.ID, actor.MemberID, "project", "created", map[string]any{"project": el.Key, "retro": true}, nil); err != nil {
		return "", err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "project", "request", map[string]any{"request": req.Key}, nil); err != nil {
		return "", err
	}
	return fmt.Sprintf("creata la richiesta d'origine %s", req.Key), nil
}

// Package projects è il progetto sopra le epiche: la
// richiesta dice perché e quanto, il progetto come, quando e chi, l'epic cosa fa un team.
//
// Il progetto è un elemento di tipo project del motore unico, nello spazio PRJ, con il suo
// piano: fasi (plan_phases, con un cancello di approvazione facoltativo), work package
// (ext_work_package, ognuno con il suo modo di consegna), attività dei work package a cascata
// (ext_plan_activity) e milestone (ext_milestone). Le date stanno in elements.start_at /
// due_at, le dipendenze nelle relazioni depends_on con gli attributi kind (fs, ss, ff) e lag;
// il motore del Gantt è quello del modulo planning.
//
// Nasce da una richiesta approvata (che diventa direttamente il progetto, con gli impatti come
// work package agili) oppure da zero. I numeri del progetto (avanzamento pesato sulle stime,
// date, milestone, ritardi, dipendenze bloccate, budget, scostamenti dalla baseline) li calcola
// una sola funzione: Numbers.
//
// Passo 3: la baseline è una fotografia immutabile del piano (plan_baselines). La prima la fissa
// il PM; quando una modifica porta una milestone o la fine del progetto oltre le tolleranze del
// tenant, nasce una change request (ext_change_request) che passa dal motore delle approvazioni
// e, approvata, diventa la nuova baseline.
//
// Passo 4: il work package del fornitore ha contratto, SAL (ext_progress_claim) e deliverable
// (ext_deliverable), dichiarati dal contatto del fornitore o dal PM e accettati dal PM; due
// progetti sulla stessa applicazione nello stesso periodo sono un conflitto, mostrato nel piano e
// segnalato al team owner; il programma raggruppa progetti con numeri aggregati da computeNumbers.
package projects

import (
	"context"
	"embed"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/modules/projects/numbers"
	"regia/internal/modules/projects/plan"
	"regia/internal/modules/projects/supplier"
)

//go:embed starter/*.json
var starters embed.FS

var processFiles = []string{"program_standard.json", "project_standard.json", "work_package_standard.json",
	"plan_activity_standard.json", "milestone_standard.json", "change_request_standard.json",
	"progress_claim_standard.json", "deliverable_standard.json"}

// Register collega il modulo al motore: fatti, pacchetti di partenza, reazione ai passaggi
// (la richiesta approvata diventa il progetto; cancelli delle fasi) ed esito dei cancelli.
func Register(eng *engine.Service, ap *approval.Service) *Service {
	s := newService()
	s.Eng = eng
	s.Ap = ap
	eng.Facts(core.TypeWorkPackage, s.wpFacts)
	eng.Facts(core.TypeProject, s.projectFacts)
	eng.FixedPhases(core.TypeChangeRequest, "Da inviare", "In approvazione", "Approvata", "Respinta", "Ritirata")
	eng.FixedPhases(core.TypeDeliverable, "Da consegnare", "Consegnato", "Accettato", "Annullato")
	eng.FixedPhases(core.TypeProgressClaim, "Accettato", "Respinto")
	describe(eng)
	eng.OnTransition(s.afterTransition)
	// Condizioni dell'approvazione ancora aperte all'avvio dell'esecuzione (start_conditions.go).
	eng.OnTransitionWarning(s.ConditionsWarning)
	// Cancello di una fase precedente ancora da approvare: il passaggio è bloccato prima del clic (start_gate.go).
	eng.OnTransitionWarning(s.GateBlocks)
	// Se l'organizzazione lo vuole, il progetto aspetta i suoi work package (plan/links.go).
	eng.OnTransitionWarning(s.WaitsPackages)
	// Ciò che resta aperto quando il progetto o la richiesta si chiude (plan/closing_notices.go).
	eng.OnTransitionWarning(s.ClosingNotices)
	// All'avvio, se il piano costa più del budget o non si sa quanto costa (plan/start_money.go).
	eng.OnTransitionWarning(s.StartMoney)
	plan.RegisterLinks(eng)
	for _, f := range processFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			panic(err)
		}
		eng.Starter(raw)
	}
	if ap != nil {
		ap.OnClose(core.SubjectPhaseGate, s.GateClosed)
		// I firmatari esclusi all'invio restano tali. Le nuove assegnazioni
		// e ore vengono verificate di nuovo alla firma, anche per i delegati.
		approval.RegisterContributors(core.SubjectPhaseGate, `select unnest(st.review_exclusions)
            union select phase_contributors(p.id) from plan_phases p
            where st.review_exclusions is not null and p.tenant_id=rq.tenant_id and p.gate_request_id=rq.id`)
		ap.OnClose(core.SubjectChangeRequest, s.ChangeRequestClosed)
	}
	return s
}

func describe(eng *engine.Service) {
	eng.DescribeFacts(core.TypeWorkPackage,
		engine.FactInfo{Key: "delivery_mode", Name: "Modo di consegna", Kind: "text", Values: core.Modes, Example: core.ModeAgile,
			ValueNames: map[string]string{core.ModeAgile: "agile", core.ModeWaterfall: "a cascata", core.ModeSupplier: "affidato a un fornitore"}},
		engine.FactInfo{Key: "owner", Name: "Responsabile del work package (team, persona o fornitore)", Kind: "presence"},
		engine.FactInfo{Key: "team", Name: "Team responsabile", Kind: "text"},
		engine.FactInfo{Key: "project", Name: "Progetto", Kind: "text"},
		engine.FactInfo{Key: "phase", Name: "Fase del piano", Kind: "text"},
		engine.FactInfo{Key: "plan_progress", Name: "Avanzamento nel piano (%)", Kind: "number", Example: "100"},
	)
	eng.InputFacts(core.TypeWorkPackage, "delivery_mode", "owner", "team")
	eng.InputFacts(core.TypeProject, "model")
	// I campi del progetto padre: «progetto.dimensione», «progetto.metodologia»… (parent_facts.go del motore).
	eng.DescribeParentFacts(core.TypeWorkPackage, core.TypeProject, "project", "Progetto")
	eng.DescribeFacts(core.TypeProject,
		engine.FactInfo{Key: "model", Name: "Modello di progetto", Kind: "text", Values: core.Templates, Example: "mixed",
			ValueNames: map[string]string{"agile": "agile", "waterfall": "a cascata", "mixed": "misto", "contract": "commessa"}},
		engine.FactInfo{Key: "progress", Name: "Avanzamento del progetto (%)", Kind: "number", Example: "100"},
		engine.FactInfo{Key: "work_package", Name: "Work package", Kind: "number"},
		engine.FactInfo{Key: "open_work_packages", Name: "Work package ancora aperti", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "late_milestones", Name: "Milestone in ritardo", Kind: "number", Example: "0"},
	)
}

// ---------------------------------------------------------------------------
// Fatti per le condizioni dei processi

func (s *Service) wpFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	row, err := changesql.New(tx).WorkPackageFacts(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// L’organizzazione sceglie chiavi e tipi dei campi personalizzati del progetto padre.
	var pf map[string]any
	if len(row.Fields) > 0 {
		if err := json.Unmarshal(row.Fields, &pf); err != nil {
			return err
		}
	}
	if err := engine.PrefixedFieldFacts(ctx, tx, row.TypeID, pf, "project", f); err != nil {
		return err
	}
	f.Set("delivery_mode", row.DeliveryMode)
	f.Set("team", row.Team)
	f.Set("project", row.Project)
	f.Set("phase", row.Phase)
	f.Set("owner", row.Team != nil || el.AssigneeID != nil || row.Supplier != nil)
	p, err := s.LoadPlanByItem(ctx, tx, el.ID)
	if err != nil || p == nil {
		return err
	}
	for _, it := range p.Items {
		if it.ID == el.ID {
			f.Set("plan_progress", it.Progress)
		}
	}
	return nil
}

func (s *Service) projectFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	tpl, err := changesql.New(tx).ProjectTemplate(ctx, el.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	f.Set("model", tpl)
	p, err := s.LoadPlan(ctx, tx, el)
	if err != nil {
		return err
	}
	n := numbers.ComputeNumbers(p, plan.Today())
	f.Set("progress", n.Progress)
	f.Set("work_package", n.WorkPackages)
	f.Set("open_work_packages", n.WorkPackages-n.WorkPackagesDone)
	late := 0
	for _, l := range n.Late {
		if l.Kind == core.TypeMilestone {
			late++
		}
	}
	f.Set("late_milestones", late)
	return nil
}

// ---------------------------------------------------------------------------
// Reazione ai passaggi di fase

func (s *Service) afterTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	el := ev.Element
	switch el.TypeKey {
	case core.RequestType:
		return s.RequestMoved(ctx, tx, ev)
	case core.TypeProject:
		// Il progetto in esecuzione o chiuso porta con sé la richiesta (plan/links.go).
		return s.ProjectMoved(ctx, tx, ev)
	case core.TypeProgressClaim, core.TypeDeliverable:
		// «Ritira» il SAL o «Annulla» il deliverable dal processo.
		if el.StateCategory == "cancelled" {
			return supplier.SupplierCancelled(ctx, tx, el)
		}
		return nil
	case core.TypeChangeRequest:
		// «Ritira» dal processo: la change request da inviare non serve più.
		if el.StateCategory == "cancelled" {
			return changesql.New(tx).WithdrawDraft(ctx, el.ID)
		}
		return nil
	case core.TypeWorkPackage, core.TypeActivity, core.TypeMilestone:
		if err := s.itemMoved(ctx, tx, ev); err != nil {
			return err
		}
		return s.phaseWorkDone(ctx, tx, ev)
	}
	return nil
}

// itemMoved reagisce al passaggio di una voce del piano: la milestone raggiunta, il perimetro della baseline e il
// cancello di una fase prima.
func (s *Service) itemMoved(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	el := ev.Element
	if el.TypeKey == core.TypeMilestone {
		if err := changesql.New(tx).MarkMilestone(ctx, changesql.MarkMilestoneParams{ElementID: el.ID, Done: el.StateCategory == "done"}); err != nil {
			return err
		}
	}
	// Un work package o una milestone annullati escono dal perimetro della baseline.
	if el.StateCategory == "cancelled" && el.TypeKey != core.TypeActivity {
		if projectID, _, err := core.ItemProject(ctx, tx, el.ID); err == nil {
			return s.CheckTolerances(ctx, tx, core.SysActor(ev.Actor), projectID)
		} else if !errors.Is(err, engine.ErrNotFound) {
			return err
		}
		return nil
	}
	// Scavalcato d'ufficio da chi amministra (engine/by_admin.go): il cancello era tra i controlli.
	if ev.System || ev.Overridden || (el.StateCategory != "in_progress" && el.StateCategory != "done") {
		return nil
	}
	// Accettare la parte non è avviare il lavoro (start_gate.go).
	if m, _, err := s.Eng.MeaningOfElement(ctx, tx, el.ID); err == nil && m == engine.MeaningAccepted {
		return nil
	}
	return checkGate(ctx, tx, el)
}

// phaseWorkDone: conclusa una voce, il lavoro della sua fase può essere finito; un cancello senza firma e senza
// documenti richiesti aspettava questo.
func (s *Service) phaseWorkDone(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.StateCategory != "done" && ev.Element.StateCategory != "cancelled" {
		return nil
	}
	projectID, _, err := core.ItemProject(ctx, tx, ev.Element.ID)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.OpenReadyGates(ctx, tx, ev.Actor, projectID)
	return err
}

// checkGate: una voce di una fase non parte finché un cancello acceso di una fase precedente
// non è approvato (cancello facoltativo, per fase). Per le persone il passaggio è
// già bloccato prima (gateBlocks, start_gate.go); qui restano le regole dei processi.
func checkGate(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	g, err := gates.ClosedGateOf(ctx, tx, el.ID)
	if err != nil || g == nil {
		return err
	}
	return engine.InvalidParam("validation.projects.gate_closed", "state", "phase", g.Phase,
		"la fase «%s» ha un cancello da approvare prima di andare avanti", g.Phase)
}

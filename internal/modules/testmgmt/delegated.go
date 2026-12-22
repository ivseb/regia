package testmgmt

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/testmgmt/internal/testsql"
)

// Preparation è la richiesta di un pianificatore delegato di preparare un collaudo: programma, applicazione,
// progetto, tester, versione e ambiente. Con Reuse riusa i casi di un ciclo già preparato, altrimenti crea il
// caso dai Steps indicati.
type Preparation struct {
	Program     string `json:"program"`
	Application string `json:"application"`
	Project     string `json:"project"`
	Tester      string `json:"tester"`
	Version     string `json:"version"`
	Environment string `json:"environment"`
	Title       string `json:"title"`
	Steps       []Step `json:"steps"`
	Reuse       string `json:"reuse"`
}

// Candidate è una persona, un programma o un'applicazione con id e nome, nei mandati di collaudo.
type Candidate struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PreparedCycle è un ciclo di collaudo già preparato nel mandato; Ready dice se può essere inviato in
// accettazione.
type PreparedCycle struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Status  string `json:"status"`
	Ready   bool   `json:"ready"`
}

// Mandate è l'incarico che una persona ha di preparare il collaudo di un'applicazione per un programma e un
// progetto: chi firma, quali tester può indicare e quali cicli ha già preparato.
type Mandate struct {
	Program Candidate       `json:"program"`
	App     Candidate       `json:"application"`
	Project Candidate       `json:"project"`
	Signer  Candidate       `json:"signer"`
	Testers []Candidate     `json:"testers"`
	Cycles  []PreparedCycle `json:"cycles"`
	Space   string          `json:"-"`
}

// Mandates elenca gli incarichi di preparazione del collaudo della persona che agisce; l'elenco è vuoto se non
// ne ha.
func Mandates(ctx context.Context, tx pgx.Tx, a engine.Actor) ([]Mandate, error) {
	rows, err := testsql.New(tx).ListMandates(ctx, a.MemberID)
	if err != nil {
		return nil, err
	}
	out := make([]Mandate, len(rows))
	for i, r := range rows {
		out[i] = Mandate{Program: Candidate{r.Program, r.Name}, App: Candidate{r.Application, r.Title},
			Project: Candidate{r.Project, r.ProjectName}, Signer: Candidate{r.OwnerID, r.DisplayName}, Space: r.Space}
		if err := json.Unmarshal(r.Testers, &out[i].Testers); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(r.Cycles, &out[i].Cycles); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Il motore riceve i permessi solo dopo aver identificato un progetto pubblicato,
// lo spazio del team e il destinatario. Nessun permesso viene salvato sulla persona.
func plannerActor(a engine.Actor) engine.Actor {
	a.Permissions = append(slices.Clone(a.Permissions), PermWrite, "element.read", "element.write")
	return a
}

// Prepare prepara un ciclo di collaudo nel quadro di un incarico: il tester deve essere tra quelli indicati
// nel mandato, e versione, ambiente e titolo sono obbligatori. Crea (o riusa) i casi, il ciclo e il piano con
// la sola firma obbligatoria del firmatario e avvisa il tester. Restituisce l'id del ciclo; ErrForbidden se
// non c'è un incarico corrispondente.
func (s *Service) Prepare(ctx context.Context, tx pgx.Tx, a engine.Actor, in Preparation) (string, error) {
	mandates, err := Mandates(ctx, tx, a)
	if err != nil {
		return "", err
	}
	for _, m := range mandates {
		if m.App.ID != in.Application || m.Project.ID != in.Project || m.Program.ID != in.Program {
			continue
		}
		if !slices.ContainsFunc(m.Testers, func(t Candidate) bool { return t.ID == in.Tester }) {
			return "", engine.ErrForbidden
		}
		if strings.TrimSpace(in.Version) == "" || strings.TrimSpace(in.Environment) == "" || strings.TrimSpace(in.Title) == "" {
			return "", planError(ctx)
		}
		return s.prepareCycle(ctx, tx, plannerActor(a), m, in)
	}
	return "", engine.ErrForbidden
}

func (s *Service) prepareCycle(ctx context.Context, tx pgx.Tx, a engine.Actor, m Mandate, in Preparation) (string, error) {
	items := PlanInput{Assignee: in.Tester}
	if in.Reuse != "" {
		if !slices.ContainsFunc(m.Cycles, func(c PreparedCycle) bool { return c.ID == in.Reuse }) {
			return "", engine.ErrForbidden
		}
		items.FromCycle = in.Reuse
	} else {
		if len(in.Steps) == 0 {
			return "", planError(ctx)
		}
		c, err := s.CreateCase(ctx, tx, a, CaseInput{Title: in.Title, Space: m.Space, Application: in.Application, Verifies: []string{in.Project}, Steps: in.Steps})
		if err != nil {
			return "", err
		}
		items.Cases = []string{c.ID}
	}
	kind := KindAcceptance
	v, err := s.CreateCycle(ctx, tx, a, CycleInput{Name: &in.Title, Kind: &kind, Version: &in.Version, Environment: &in.Environment, Project: &in.Project, Application: &in.Application})
	if err != nil {
		return "", err
	}
	result, err := s.AddItems(ctx, tx, a, v.ID, items)
	if err != nil {
		return "", err
	}
	if result.Added < 1 {
		return "", planError(ctx)
	}
	p := AcceptancePlan{Targets: []Target{{Program: in.Program, Cycle: v.ID, Mandatory: true, Signer: m.Signer.ID}}}
	if err = s.SavePlan(ctx, tx, a, v.ID, p); err != nil {
		return "", err
	}
	if err = testsql.New(tx).MarkPlanDelegated(ctx, v.ID); err != nil {
		return "", err
	}
	if in.Tester != a.MemberID {
		_, err = notify.EmitDirectPayload(ctx, tx, notify.KindProgram, []string{in.Tester}, struct {
			Test string `json:"_test"`
		}{v.ID})
	}
	return v.ID, err
}

// SubmitPrepared invia in accettazione un ciclo preparato dall'incarico della persona. Il ciclo deve essere
// Ready; ErrForbidden se non è tra i suoi.
func (s *Service) SubmitPrepared(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	mandates, err := Mandates(ctx, tx, a)
	if err != nil {
		return err
	}
	for _, m := range mandates {
		for _, c := range m.Cycles {
			if c.ID != id {
				continue
			}
			if !c.Ready {
				return planError(ctx)
			}
			_, err = s.RequestAcceptance(ctx, tx, plannerActor(a), id)
			return err
		}
	}
	return engine.ErrForbidden
}

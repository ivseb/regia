package demandproject

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demandproject/internal/demandprojectsql"
	"regia/internal/modules/docplan"
	"regia/internal/platform/db"
)

// ---------------------------------------------------------------------
// Documento dei requisiti di business (BR)

// brTemplate è il modello di pagina del BR, con i segnaposto della richiesta d'origine.
func brTemplate(lang string) (name, body string) {
	if lang == "en" {
		return "Business requirements (BR)", `> [!NOTA] This page starts from the request and is completed in the project: what is written here is what the project is asked to deliver.

## Context and need
{{richiesta.descrizione}}

## Objectives
{{richiesta.obiettivi}}

## Business requirements
{{richiesta.requisiti_business}}

## Expected benefits
{{richiesta.benefici_attesi}}

## Scope and constraints
{{richiesta.perimetro_vincoli}}

## Estimate and requested budget
Highest estimate (euro): {{richiesta.estimate_max}}

Approved budget (euro): {{richiesta.approved_budget}}

## Personal data and artificial intelligence
To be completed: does the project process personal data? Does it use artificial intelligence? Say which and why.

## Impact on the areas
To be completed: which applications, teams and areas are affected, and how.

## Acceptance criteria
To be completed: how the business will recognise that the requirements are met.
`
	}
	return "Requisiti di business (BR)", `> [!NOTA] Questa pagina parte dalla richiesta e si completa nel progetto: ciò che è scritto qui è ciò che al progetto si chiede di consegnare.

## Contesto e bisogno
{{richiesta.descrizione}}

## Obiettivi
{{richiesta.obiettivi}}

## Requisiti di business
{{richiesta.requisiti_business}}

## Benefici attesi
{{richiesta.benefici_attesi}}

## Perimetro e vincoli
{{richiesta.perimetro_vincoli}}

## Stima e budget richiesto
Stima massima (euro): {{richiesta.estimate_max}}

Budget approvato (euro): {{richiesta.approved_budget}}

## Dati personali e intelligenza artificiale
Da compilare: il progetto tratta dati personali? Usa l'intelligenza artificiale? Dire quali e perché.

## Impatti sulle aree
Da compilare: quali applicazioni, team e aree ne sono toccati, e come.

## Criteri di accettazione
Da compilare: come il business riconoscerà che i requisiti sono soddisfatti.
`
}

func applyDocumentPlan(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor, lang string, res *Result) error {
	if d.Pdoc == nil {
		return nil
	}
	tplName, body := brTemplate(lang)
	// Il modello di pagina, comune a tutti gli spazi. Un modello con lo stesso nome già c'è: non si tocca, a meno
	// che sia vuoto.
	q := demandprojectsql.New(tx)
	_, err := q.PageTemplateBody(ctx, templateKey)
	tplNew := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !tplNew {
		return err
	}
	if tplNew {
		if err := q.InsertPageTemplate(ctx, demandprojectsql.InsertPageTemplateParams{ID: db.NewID(), Key: templateKey, Name: tplName,
			Description: pick(lang, "Il documento dei requisiti di business: parte dai dati della richiesta e si completa nel progetto.",
				"The business requirements document: it starts from the request data and is completed in the project."), Body: body}); err != nil {
			return err
		}
	}
	res.add("setting", templateKey, pick(lang, "Modello di pagina: ", "Page template: ")+tplName, tplNew)

	created, err := d.Pdoc.EnsureSpace(ctx, tx, actor, "PROG", pick(lang, "Documenti dei progetti", "Project documents"))
	if err != nil {
		return fmt.Errorf("spazio dei documenti: %w", err)
	}
	if created {
		res.add("space", "PROG", pick(lang, "Documenti dei progetti", "Project documents"), true)
	}
	cur, err := d.Pdoc.Config(ctx, tx, actor)
	if err != nil {
		return err
	}
	rows := cur.Rows
	idx := slices.IndexFunc(rows, func(r docplan.Row) bool { return r.Key == planRowKey })
	changed := false
	switch {
	case idx < 0:
		phase, err := firstPlanPhase(ctx, tx, d, actor)
		if err != nil {
			return err
		}
		rows = append(rows, docplan.Row{Key: planRowKey, Name: tplName, Phase: phase, AuthorRole: "business_owner", ApproverRole: defaultRowBy,
			Template: templateKey, Source: notes})
		changed = true
	default:
		// La riga c'è già (modello regolato): resta com'è, salvo il modello di pagina se è vuoto e chi approva.
		r := &rows[idx]
		if r.Template == "" {
			r.Template, changed = templateKey, true
		}
		if r.ApproverRole != defaultRowBy {
			r.ApproverRole, changed = defaultRowBy, true
		}
	}
	if res.isNew(roleProjectPMO) && coordinatorRows(rows) {
		changed = true
	}
	res.add("document_plan", planRowKey, tplName, idx < 0)
	if !changed {
		return nil
	}
	if _, err := d.Pdoc.Save(ctx, tx, actor, docplan.Package{Rows: rows}); err != nil {
		return fmt.Errorf("piano documentale: %w", err)
	}
	return nil
}

// coordinatorRows: chi coordina un progetto può essere il solo PMO di progetto. Le righe che citano il project manager
// valgono per chi c'è dei due, altrimenti quei documenti resterebbero senza chi li scrive o li approva. Si fa quando il
// ruolo nasce: dopo, il piano resta come l'organizzazione lo scrive.
func coordinatorRows(rows []docplan.Row) bool {
	changed := false
	for i := range rows {
		for _, role := range []*string{&rows[i].AuthorRole, &rows[i].ReviewerRole, &rows[i].ApproverRole} {
			if *role == "project_manager" {
				*role, changed = defaultRowBy, true
			}
		}
	}
	return changed
}

// firstPlanPhase è il nome della prima fase del modello di piano predefinito dei progetti ("" se non si trova).
func firstPlanPhase(ctx context.Context, tx pgx.Tx, d Deps, actor engine.Actor) (string, error) {
	if d.Proj == nil {
		return "", nil
	}
	def, err := demandprojectsql.New(tx).DefaultPlanTemplate(ctx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	tpls, err := d.Proj.PlanTemplates(ctx, tx, actor)
	if err != nil {
		return "", err
	}
	for _, t := range tpls {
		if t.Key == def && len(t.Phases) > 0 {
			return t.Phases[0].Name, nil
		}
	}
	return "", nil
}

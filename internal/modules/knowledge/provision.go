package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/db"
)

// Provision configura il modulo in un tenant. È idempotente:
//   - tipo "page" (modulo knowledge), ammesso negli spazi di documentazione esistenti;
//   - ruoli "Revisore del documento" e "Approvatore del documento";
//   - relazione "documenta" (pagina → elemento);
//   - politica di approvazione della fase "In revisione": prima i revisori, poi gli
//     approvatori; esiti Approvata, Bozza (respinta o rinviata);
//   - processo "Documento controllato" dal pacchetto di partenza;
//   - template di partenza per tutti gli spazi: runbook, ADR, policy, verbale, guida.
//
// Gli spazi si creano dall'interfaccia (Documenti → Nuovo spazio) o con l'API.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	q := knowledgesql.New(tx)
	typeID, err := q.PageTypeID(ctx, TypePage)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = q.InsertPageType(ctx, knowledgesql.InsertPageTypeParams{ID: typeID, Key: TypePage})
	}
	if err != nil {
		return err
	}
	for _, r := range []struct{ key, name string }{{RoleReviewer, "Revisore del documento"}, {RoleApprover, "Approvatore del documento"}} {
		if err := q.InsertDocumentRole(ctx, knowledgesql.InsertDocumentRoleParams{ID: db.NewID(), Key: &r.key, Name: r.name}); err != nil {
			return err
		}
	}
	if err := q.InsertDocumentsRelation(ctx, knowledgesql.InsertDocumentsRelationParams{ID: db.NewID(), Key: RelDocuments}); err != nil {
		return err
	}
	if err := q.AllowPageInSpaces(ctx, knowledgesql.AllowPageInSpacesParams{TypeID: typeID, SpaceKind: SpaceKind}); err != nil {
		return err
	}
	if err := provisionReviewPolicy(ctx, q, typeID); err != nil {
		return err
	}
	if err := provisionProcess(ctx, tx, q, typeID, adminMemberID); err != nil {
		return err
	}
	for i, t := range starterTemplates {
		if err := q.InsertStarterTemplate(ctx, knowledgesql.InsertStarterTemplateParams{ID: db.NewID(), Key: t.Key, Name: t.Name,
			Description: t.Description, Body: t.Body, Controlled: t.Controlled, ReviewMonths: optInt32(t.ReviewMonths),
			Ordinal: int32((i + 1) * 10)}); err != nil {
			return err
		}
	}
	return nil
}

// reviewPolicyRules è la politica di approvazione della fase «In revisione»: prima i revisori, poi gli approvatori.
type reviewPolicyRules struct {
	Outcomes reviewPolicyOutcomes `json:"outcomes"`
	Rules    []reviewPolicyRule   `json:"rules"`
}

type reviewPolicyOutcomes struct {
	Approve string `json:"approve"`
	Reject  string `json:"reject"`
	Defer   string `json:"defer"`
}

// reviewPolicyRule vale per ogni documento (condizione vuota).
type reviewPolicyRule struct {
	When  struct{}           `json:"when"`
	Steps []reviewPolicyStep `json:"steps"`
}

type reviewPolicyStep struct {
	Approvers []reviewPolicyApprover `json:"approvers"`
}

type reviewPolicyApprover struct {
	Role string `json:"role"`
}

func newReviewPolicyRules() reviewPolicyRules {
	return reviewPolicyRules{
		Outcomes: reviewPolicyOutcomes{Approve: "Approvata", Reject: "Bozza", Defer: "Bozza"},
		Rules: []reviewPolicyRule{{Steps: []reviewPolicyStep{
			{Approvers: []reviewPolicyApprover{{Role: RoleReviewer}}},
			{Approvers: []reviewPolicyApprover{{Role: RoleApprover}}},
		}}},
	}
}

func provisionReviewPolicy(ctx context.Context, q *knowledgesql.Queries, typeID string) error {
	hasPolicy, err := q.HasReviewPolicy(ctx, knowledgesql.HasReviewPolicyParams{TypeID: typeID, Stage: ReviewPhase})
	if err != nil || hasPolicy {
		return err
	}
	raw, _ := json.Marshal(newReviewPolicyRules())
	return q.InsertReviewPolicy(ctx, knowledgesql.InsertReviewPolicyParams{ID: db.NewID(), TypeID: typeID, Stage: ReviewPhase, Rules: raw})
}

func provisionProcess(ctx context.Context, tx pgx.Tx, q *knowledgesql.Queries, typeID, adminMemberID string) error {
	hasProcess, err := q.HasProcessDefinition(ctx, typeID)
	if err != nil || hasProcess {
		return err
	}
	raw, err := starters.ReadFile("starter/page_controlled.json")
	if err != nil {
		return err
	}
	b, err := engine.ParseBundle(raw)
	if err != nil {
		return err
	}
	eng := engine.New()
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	if _, problems, err := eng.Import(ctx, tx, actor, b, true); err != nil {
		return fmt.Errorf("processo dei documenti controllati: %w %v", err, problems)
	}
	return nil
}

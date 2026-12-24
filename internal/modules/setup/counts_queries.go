package setup

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/setup/internal/setupsql"
)

// LastAppliedModel è il modello applicato per ultimo (vuoto se nessuno).
func LastAppliedModel(ctx context.Context, tx pgx.Tx) (string, error) {
	return setupsql.New(tx).LastAppliedModel(ctx)
}

// ReviewedSteps elenca i passi della configurazione guidata che qualcuno ha riguardato.
func ReviewedSteps(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return setupsql.New(tx).ReviewedSteps(ctx)
}

// IsClosed dice se la configurazione guidata è stata chiusa.
func IsClosed(ctx context.Context, tx pgx.Tx) (bool, error) {
	return setupsql.New(tx).IsClosed(ctx)
}

// SetClosed chiude o riapre la configurazione guidata.
func SetClosed(ctx context.Context, tx pgx.Tx, closed bool, memberID string) error {
	q := setupsql.New(tx)
	if closed {
		return q.CloseSetup(ctx, memberID)
	}
	return q.ReopenSetup(ctx)
}

// SetStepReviewed segna o toglie il «riguardato» di un passo.
func SetStepReviewed(ctx context.Context, tx pgx.Tx, step, memberID string, reviewed bool) error {
	q := setupsql.New(tx)
	if reviewed {
		return q.ReviewStep(ctx, setupsql.ReviewStepParams{Step: step, MemberID: memberID})
	}
	return q.UnreviewStep(ctx, step)
}

// ModuleRows conta i moduli di cui il tenant ha deciso lo stato.
func ModuleRows(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountModuleRows(ctx)
	return int(n), err
}

// MembersAndInvitations conta le persone e gli inviti.
func MembersAndInvitations(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountMembersAndInvitations(ctx)
	return int(n), err
}

// AdviceAreas conta le competenze su cui si chiedono pareri e quante non hanno ancora un'unità che li dia.
func AdviceAreas(ctx context.Context, tx pgx.Tx) (needed, unassigned int, err error) {
	n, err := setupsql.New(tx).CountAdviceAreas(ctx)
	return int(n.Needed), int(n.Unassigned), err
}

// ActiveTeams conta i team non archiviati.
func ActiveTeams(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountActiveTeams(ctx)
	return int(n), err
}

// HasDepartments dice se l'organigramma è già disegnato: c'è almeno una divisione o un reparto.
func HasDepartments(ctx context.Context, tx pgx.Tx) (bool, error) {
	return setupsql.New(tx).HasDepartments(ctx)
}

// ActiveSpaces conta gli spazi non archiviati.
func ActiveSpaces(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountActiveSpaces(ctx)
	return int(n), err
}

// KnowledgeSpacesWithoutLead conta gli spazi di documentazione senza responsabile.
func KnowledgeSpacesWithoutLead(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountKnowledgeSpacesWithoutLead(ctx)
	return int(n), err
}

// DeliveryTeamsWithoutLead conta i team con spazio di consegna e senza referente.
func DeliveryTeamsWithoutLead(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountDeliveryTeamsWithoutLead(ctx)
	return int(n), err
}

// ActiveBodies conta gli organi di governo non archiviati.
func ActiveBodies(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountActiveBodies(ctx)
	return int(n), err
}

// BodiesToStaff conta gli organi non archiviati con meno di due membri.
func BodiesToStaff(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountBodiesToStaff(ctx)
	return int(n), err
}

// OpenFiscalYears conta gli esercizi aperti.
func OpenFiscalYears(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountOpenFiscalYears(ctx)
	return int(n), err
}

// UnverifiedFrameworks conta i cataloghi di norme di partenza che nessuno ha ancora verificato.
func UnverifiedFrameworks(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountUnverifiedFrameworks(ctx)
	return int(n), err
}

// HasWork dice se nell'organizzazione c'è già qualche elemento (richieste, progetti, attività…).
func HasWork(ctx context.Context, tx pgx.Tx) (bool, error) {
	return setupsql.New(tx).HasWork(ctx)
}

// PublishedFrameworks conta i cataloghi di norme del tenant con una versione pubblicata.
func PublishedFrameworks(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountPublishedFrameworks(ctx)
	return int(n), err
}

// CodeIntegrations conta le integrazioni attive con GitHub, Gitea o GitLab.
func CodeIntegrations(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountCodeIntegrations(ctx)
	return int(n), err
}

// BusinessRequests conta le richieste di business.
func BusinessRequests(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountBusinessRequests(ctx)
	return int(n), err
}

// StandardMembers conta le persone attive o invitate di tipo standard.
func StandardMembers(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountStandardMembers(ctx)
	return int(n), err
}

// Invitations conta gli inviti.
func Invitations(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountInvitations(ctx)
	return int(n), err
}

// OrgUnits conta le unità organizzative.
func OrgUnits(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountOrgUnits(ctx)
	return int(n), err
}

// TeamsWithoutMembers conta i team non archiviati senza membri.
func TeamsWithoutMembers(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountTeamsWithoutMembers(ctx)
	return int(n), err
}

// TeamsWithoutSpace conta i team non archiviati senza spazio di consegna.
func TeamsWithoutSpace(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountTeamsWithoutSpace(ctx)
	return int(n), err
}

// PublishedVersionsAfterFirst conta le versioni pubblicate oltre la prima di qualunque processo.
func PublishedVersionsAfterFirst(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountPublishedVersionsAfterFirst(ctx)
	return int(n), err
}

// ElementTypes conta i tipi di elemento.
func ElementTypes(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountElementTypes(ctx)
	return int(n), err
}

// ActiveReviewTeams conta le unità non archiviate che valutano per almeno un tipo di valutazione.
func ActiveReviewTeams(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountActiveReviewTeams(ctx)
	return int(n), err
}

// ActiveReviewTypes conta i tipi di valutazione non archiviati.
func ActiveReviewTypes(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountActiveReviewTypes(ctx)
	return int(n), err
}

// ActivePolicies conta le regole di approvazione attive (escluse quelle interne).
func ActivePolicies(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountActivePolicies(ctx)
	return int(n), err
}

// ReviewTeamsWithoutMembers conta le unità che valutano, non archiviate, senza membri.
func ReviewTeamsWithoutMembers(ctx context.Context, tx pgx.Tx) (int, error) {
	n, err := setupsql.New(tx).CountReviewTeamsWithoutMembers(ctx)
	return int(n), err
}

// RequestReviewTypeKeys elenca le chiavi dei tipi di valutazione di richiesta o di impatto non archiviati.
func RequestReviewTypeKeys(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return setupsql.New(tx).RequestReviewTypeKeys(ctx)
}

// IsUnused dice se l'organizzazione non ha ancora niente di suo: solo chi l'ha creata, nessun elemento e nessun esercizio.
func IsUnused(ctx context.Context, tx pgx.Tx) (bool, error) {
	return setupsql.New(tx).IsUnused(ctx)
}

// ConfigurationItem è una voce di configurazione con il suo genere, per dire che cosa ha portato una copia.
type ConfigurationItem struct {
	Kind, Key, Name string
	Unverified      bool
}

// CopiedConfiguration elenca le voci di configurazione attive dell'organizzazione.
func CopiedConfiguration(ctx context.Context, tx pgx.Tx) ([]ConfigurationItem, error) {
	rows, err := setupsql.New(tx).CopiedConfiguration(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ConfigurationItem, len(rows))
	for i, r := range rows {
		out[i] = ConfigurationItem{Kind: r.Kind, Key: r.Key, Name: r.Name, Unverified: r.Unverified}
	}
	return out, nil
}

// UnstaffedBodies elenca i comitati dove siede al più una persona.
func UnstaffedBodies(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return setupsql.New(tx).UnstaffedBodies(ctx)
}

package todo

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/todo/internal/todosql"
	"regia/internal/platform/sqlval"
)

// StepIsMine evita che un passo compaia a tutto un gruppo quando c'è già chi lo segue: la presa in
// carico e il rinvio sono di chiunque possa farli; gli altri passi vanno al responsabile della
// richiesta, a chi ha il ruolo di persona e, solo se nessuno dei due c'è, a chi ha il ruolo con un gruppo.
func StepIsMine(ctx context.Context, tx pgx.Tx, memberID string, el *engine.Element, kind string, st *engine.AdvanceStep) (bool, error) {
	if kind == engine.AdvanceTake || kind == engine.AdvanceResubmit {
		return true, nil
	}
	if el.AssigneeID != nil && *el.AssigneeID == memberID {
		return true, nil
	}
	if len(st.Roles) == 0 {
		return todosql.New(tx).StepHasDirectRole(ctx, todosql.StepHasDirectRoleParams{ElementID: el.ID, MemberID: memberID})
	}
	holders, err := todosql.New(tx).StepRoleHolders(ctx, todosql.StepRoleHoldersParams{ElementID: el.ID, MemberID: memberID, Roles: st.Roles})
	if err != nil {
		return false, err
	}
	if holders.Mine {
		return true, nil
	}
	if holders.Others {
		return false, nil
	}
	if el.AssigneeID != nil {
		ok, err := engine.HasRole(ctx, tx, el.ID, *el.AssigneeID, st.Roles)
		return !ok, err
	}
	return true, nil
}

// Stakeholder è la persona di cui si cercano le richieste. EmptyGroups si riempie solo per chi amministra: ciò che è
// affidato a un gruppo senza nessuno arriva a lui, altrimenti resterebbe fermo senza che nessuno lo veda.
type Stakeholder struct {
	MemberID    string
	EmptyGroups []string
}

// EmptyGroups elenca i gruppi in cui oggi non c'è nessuno.
func EmptyGroups(ctx context.Context, tx pgx.Tx) ([]string, error) {
	return todosql.New(tx).EmptyGroups(ctx)
}

// StepUnattended dice che il passaggio spetta a ruoli che sulla richiesta non ha nessuno: o mancano, o li ha solo un gruppo vuoto.
func StepUnattended(ctx context.Context, tx pgx.Tx, who Stakeholder, elementID string, st *engine.AdvanceStep) (bool, error) {
	return todosql.New(tx).StepUnattended(ctx, todosql.StepUnattendedParams{ElementID: elementID, Roles: st.Roles, EmptyGroups: who.EmptyGroups})
}

// MemberHasStakes dice se il membro ha almeno un incarico, di persona o con un gruppo: senza, si evita
// la scansione delle richieste.
func MemberHasStakes(ctx context.Context, tx pgx.Tx, who Stakeholder) (bool, error) {
	return todosql.New(tx).MemberHasStakes(ctx, todosql.MemberHasStakesParams{MemberID: who.MemberID, EmptyGroups: who.EmptyGroups})
}

// TypeVersion è un tipo di richiesta con la versione del processo con cui sono state aperte.
type TypeVersion struct{ Type, Version string }

// RequestTypeVersions elenca le coppie tipo e versione di processo delle richieste del membro: le fasi
// da far avanzare dipendono dalla versione, quindi si leggono una volta per coppia.
func RequestTypeVersions(ctx context.Context, tx pgx.Tx, who Stakeholder) ([]TypeVersion, error) {
	rows, err := todosql.New(tx).RequestTypeVersions(ctx, todosql.RequestTypeVersionsParams{MemberID: who.MemberID, EmptyGroups: who.EmptyGroups})
	if err != nil {
		return nil, err
	}
	out := make([]TypeVersion, len(rows))
	for i, r := range rows {
		out[i] = TypeVersion{Type: r.TypeID, Version: r.Version}
	}
	return out, nil
}

// AdvanceCandidate è una richiesta del membro in una fase da far avanzare, con l'ultimo passaggio di fase:
// da dove arriva, il commento, chi l'ha fatto e quando.
type AdvanceCandidate struct {
	ID, From, Comment, By string
	At                    *time.Time
}

// AdvanceCandidates legge le richieste del membro nelle fasi indicate (chiavi «versione:fase»), le prime 150
// per data di modifica. Lo storico serve solo per quelle: a parità di data si ordina per UUID, e
// l'ultimo passaggio di fase dice se la richiesta è tornata indietro, quando e con quale motivo.
func AdvanceCandidates(ctx context.Context, tx pgx.Tx, who Stakeholder, phases []string) ([]AdvanceCandidate, error) {
	rows, err := todosql.New(tx).AdvanceCandidates(ctx, todosql.AdvanceCandidatesParams{MemberID: who.MemberID, EmptyGroups: who.EmptyGroups, Phases: phases})
	if err != nil {
		return nil, err
	}
	out := make([]AdvanceCandidate, len(rows))
	for i, r := range rows {
		out[i] = AdvanceCandidate{ID: r.ID, From: r.FromPhase, Comment: r.Comment, By: r.By, At: r.At}
	}
	return out, nil
}

// ProposedWorkPackage è un work package proposto, con il progetto a cui appartiene.
type ProposedWorkPackage struct{ ID, ProjectKey, ProjectTitle, ProjectID string }

// ProposedWorkPackages legge i work package da fare dei progetti aperti in cui il membro ha un ruolo, anche
// tramite un gruppo.
func ProposedWorkPackages(ctx context.Context, tx pgx.Tx, memberID string) ([]ProposedWorkPackage, error) {
	rows, err := todosql.New(tx).ProposedWorkPackages(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := make([]ProposedWorkPackage, len(rows))
	for i, r := range rows {
		out[i] = ProposedWorkPackage{ID: r.ID, ProjectKey: sqlval.Deref(r.Ref), ProjectTitle: r.Title, ProjectID: r.ProjectID}
	}
	return out, nil
}

// LedTeamIDs elenca i team guidati dal membro, per nome.
func LedTeamIDs(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	return todosql.New(tx).LedTeamIDs(ctx, memberID)
}

// DraftEvidence legge le evidenze in bozza da validare: mai quelle caricate dal membro, salvo che amministri.
// fallback è il segno da attaccare alle voci quando la coda arriva all'amministratore perché nessun altro la gestisce.
func DraftEvidence(ctx context.Context, tx pgx.Tx, memberID string, actsAsAdmin bool, fallback string) ([]Item, error) {
	rows, err := todosql.New(tx).DraftEvidence(ctx, todosql.DraftEvidenceParams{MemberID: memberID, ActsAsAdmin: actsAsAdmin})
	if err != nil {
		return nil, err
	}
	out := make([]Item, len(rows))
	for i, r := range rows {
		at := r.CreatedAt
		out[i] = Item{Kind: "evidence", ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, By: r.UploadedBy, Since: &at, Fallback: fallback}
	}
	return out, nil
}

// BIAInReview legge le analisi d'impatto (BIA) in corso, da approvare.
func BIAInReview(ctx context.Context, tx pgx.Tx, fallback string) ([]Item, error) {
	rows, err := todosql.New(tx).BIAInReview(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Item, len(rows))
	for i, r := range rows {
		at := r.UpdatedAt
		out[i] = Item{Kind: "bia", ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, Context: r.Capability, State: r.State, Since: &at, Fallback: fallback}
	}
	return out, nil
}

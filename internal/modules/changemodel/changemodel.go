package changemodel

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/changemodel/internal/changemodelsql"
	"regia/internal/modules/governance"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

//go:embed starter/*.json
var starters embed.FS

const (
	// TypeKey è la chiave del tipo di elemento «modello di change standard».
	TypeKey = "change_model"
	// TypeName è il nome mostrato del tipo di elemento dei modelli.
	TypeName = "Modello di change standard"
	// SpaceKey è la chiave dello spazio dei modelli di change e delle sedute del CAB.
	SpaceKey = "CAB"
	// SpaceName è il nome mostrato dello spazio «Change e CAB».
	SpaceName = "Change e CAB"
	// Prefisso delle chiavi: MCS-1, MCS-2…
	RefPrefix = "MCS"

	// ChangeType è il tipo dell'elemento change (modulo dei change).
	ChangeType = "change"
	// RelCausedByChange: incidente → change che lo ha causato.
	RelCausedByChange = "caused_by_change"

	// ApprovalSubject è il soggetto delle richieste di approvazione del modello: chi ha proposto il modello non lo approva.
	ApprovalSubject = "change_model"
	// ApprovalPhase è la fase da cui parte l'approvazione e lo stage della sua politica.
	ApprovalPhase = "In approvazione"
	// PolicyName è il nome della politica di partenza.
	PolicyName = "Approvazione del modello standard"
)

// Service è il servizio del modulo.
type Service struct {
	eng *engine.Service
	ap  *approval.Service
	gov *governance.Service
	Now func() time.Time
}

// Register collega il modulo: fatti del modello, separazione dei compiti, processo di partenza e, se c'è la
// governance, i punti automatici dell'ordine del giorno e la decisione sulle revoche.
func Register(eng *engine.Service, ap *approval.Service, gov *governance.Service) *Service {
	s := &Service{eng: eng, ap: ap, gov: gov, Now: time.Now}
	eng.Facts(TypeKey, s.modelFacts)
	eng.FixedPhases(TypeKey, "Bozza", ApprovalPhase, "Revocato", "Scaduto")
	eng.InputFacts(TypeKey, "condition", "due_date", "sample")
	eng.DescribeFacts(TypeKey,
		engine.FactInfo{Key: "condition", Name: "Condizione del modello", Kind: "presence"},
		engine.FactInfo{Key: "due_date", Name: "Scadenza del modello", Kind: "date", Example: "2027-12-31"},
		engine.FactInfo{Key: "overdue", Name: "Modello scaduto", Kind: "bool", Values: []string{"sì", "no"}},
		engine.FactInfo{Key: "sample", Name: "Percentuale a campione", Kind: "number", Example: "10"},
		engine.FactInfo{Key: "revocation_proposed", Name: "Revoca proposta", Kind: "bool", Values: []string{"sì", "no"}},
	)
	if ap != nil {
		ap.SeparateRequester(ApprovalSubject)
	}
	// Un modello riaperto come bozza torna a essere un testo da rivedere: la proposta di revoca decade, perché
	// ripartirà dall'approvazione del CAB.
	eng.OnTransition(func(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
		if ev.Element == nil || ev.Element.TypeKey != TypeKey || ev.To != "Bozza" {
			return nil
		}
		return changemodelsql.New(tx).ClearRevokeProposal(ctx, ev.Element.ID)
	})
	raw, err := starters.ReadFile("starter/change_model_standard.json")
	if err != nil {
		panic(err)
	}
	eng.Starter(raw)
	if gov != nil {
		gov.Compose(s.composeAgenda)
		gov.OnDecision(governance.PurposeRevoke, s.onRevokeDecision)
	}
	return s
}

func (s *Service) now() time.Time { return s.Now() }

// modelFacts: i fatti di un modello, per i gate del processo e per le condizioni delle politiche.
func (s *Service) modelFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	d, err := readDefinition(ctx, tx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(d.Condition) != "" {
		f.Set("condition", d.Condition)
	}
	if d.ValidUntil != nil {
		f.Set("due_date", *d.ValidUntil)
		f.Set("overdue", *d.ValidUntil < s.now().Format(time.DateOnly))
	}
	f.Set("sample", float64(d.SampleRate))
	f.Set("revocation_proposed", d.RevokeProposedAt != nil)
	return nil
}

// Provision prepara il modulo in un tenant: spazio, tipo, relazione con gli incidenti, politica di
// approvazione del CAB e processo. Idempotente. Chi non ha ancora il tipo lo ottiene al primo uso (Ensure).
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, true)
}

// ProvisionBase è Provision senza CAB: i modelli li approva chi amministra l'organizzazione.
func ProvisionBase(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, false)
}

// ProvisionStructure affida al CAB l'approvazione dei modelli, se la politica è ancora quella di partenza.
func ProvisionStructure(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	_, err := approval.ApplyStarterPolicy(ctx, tx, ApprovalPhase, []byte(cabPolicy), approval.Approver{Member: adminMemberID})
	return err
}

const cabPolicy = `{"outcomes": {"approve": "Approvato", "reject": "Bozza", "defer": "Bozza"},
	"rules": [{"when": {}, "steps": [{"approvers": [{"body": "cab"}]}]}]}`

func provision(ctx context.Context, tx pgx.Tx, adminMemberID string, cab bool) error {
	typeID, err := provisionType(ctx, tx, adminMemberID)
	if err != nil {
		return err
	}
	q := changemodelsql.New(tx)
	if err := q.InsertCausedByRelation(ctx, changemodelsql.InsertCausedByRelationParams{ID: db.NewID(), Key: RelCausedByChange}); err != nil {
		return err
	}
	if err := engine.EnsureRefPrefixes(ctx, tx, adminMemberID); err != nil {
		return err
	}
	hasPolicy, err := q.HasApprovalPolicy(ctx, changemodelsql.HasApprovalPolicyParams{TypeID: &typeID, Stage: ApprovalPhase})
	if err != nil {
		return err
	}
	if !hasPolicy {
		raw := []byte(cabPolicy)
		if !cab {
			if raw, err = approval.SimpleStarterPolicy(raw, approval.Approver{Member: adminMemberID}); err != nil {
				return err
			}
		}
		if err := q.InsertApprovalPolicy(ctx, changemodelsql.InsertApprovalPolicyParams{ID: db.NewID(), Name: PolicyName, TypeID: &typeID, Stage: ApprovalPhase, Rules: raw}); err != nil {
			return err
		}
	}
	hasProcess, err := q.HasProcessDefinition(ctx, typeID)
	if err != nil {
		return err
	}
	if hasProcess {
		return nil
	}
	rawProc, err := starters.ReadFile("starter/change_model_standard.json")
	if err != nil {
		return err
	}
	b, err := engine.ParseBundle(rawProc)
	if err != nil {
		return err
	}
	eng := engine.New()
	approval.Register(eng)
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	if _, problems, err := eng.Import(ctx, tx, actor, b, true); err != nil {
		return fmt.Errorf("processo dei modelli di change standard: %w %v", err, problems)
	}
	return nil
}

// provisionType crea lo spazio, il tipo e il loro collegamento se mancano e restituisce l'id del tipo.
func provisionType(ctx context.Context, tx pgx.Tx, adminMemberID string) (string, error) {
	q := changemodelsql.New(tx)
	if err := q.InsertSpace(ctx, changemodelsql.InsertSpaceParams{ID: db.NewID(), Key: SpaceKey, Name: SpaceName, LeadID: sqlval.OptionalString(adminMemberID)}); err != nil {
		return "", err
	}
	typeID, err := q.TypeID(ctx, TypeKey)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = q.InsertType(ctx, changemodelsql.InsertTypeParams{ID: typeID, Key: TypeKey, Name: TypeName})
	}
	if err != nil {
		return "", err
	}
	return typeID, q.LinkSpaceType(ctx, changemodelsql.LinkSpaceTypeParams{SpaceKey: SpaceKey, TypeID: typeID})
}

// ensure prepara il tipo se manca (organizzazioni nate prima di questo modulo): lazy, al primo uso.
func (s *Service) ensure(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	has, err := changemodelsql.New(tx).HasProcessForType(ctx, TypeKey)
	if err != nil || has {
		return err
	}
	return Provision(ctx, tx, actor.MemberID)
}

// ResolveModel trova l'id di un modello dalla chiave (MCS-3, anche in minuscolo) o dall'id.
func ResolveModel(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	id, err := changemodelsql.New(tx).ResolveModel(ctx, changemodelsql.ResolveModelParams{TypeKey: TypeKey, Ref: ref})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.NotFound("model", "element", "modello %q inesistente", ref)
	}
	return id, err
}

// KnownCategory: i modelli approvati stanno nella categoria «done» del loro processo.
const approvedCategory = "done"

// noModel dice se l'errore è «il modello non esiste» (ResolveModel o un elemento che non si trova).
func noModel(err error) bool {
	if errors.Is(err, engine.ErrNotFound) {
		return true
	}
	var ve *engine.ValidationError
	return errors.As(err, &ve) && ve.Code == "validation.not_found"
}

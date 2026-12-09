// Package changemodel è il catalogo dei modelli di change standard (ondata 3, C7).
//
// Un modello è un elemento (tipo «change_model», prefisso MCS) con un processo: bozza, approvazione del
// CAB, approvato, revocato o scaduto. Dice quando un change è «standard»: una condizione sui fatti del
// change e della sua applicazione, una finestra in cui si può eseguire, una scadenza e quanti change
// rivedere a campione. Un change che rispetta un modello approvato si autorizza senza riunione.
//
// Check valuta un modello su un change e dice il perché in una frase: lo collega il modulo dei change.
// Una proposta di revoca (per esempio dopo un incidente) sospende il modello finché il CAB non decide.
package changemodel

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/governance"
	"regia/internal/platform/db"
)

//go:embed starter/*.json
var starters embed.FS

const (
	TypeKey   = "change_model"
	TypeName  = "Modello di change standard"
	SpaceKey  = "CAB"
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
	eng.DescribeFacts(TypeKey,
		engine.FactInfo{Key: "condizione", Name: "Condizione del modello", Kind: "presence"},
		engine.FactInfo{Key: "scadenza", Name: "Scadenza del modello", Kind: "date", Example: "2027-12-31"},
		engine.FactInfo{Key: "scaduto", Name: "Modello scaduto", Kind: "bool", Values: []string{"sì", "no"}},
		engine.FactInfo{Key: "campione", Name: "Percentuale a campione", Kind: "number", Example: "10"},
		engine.FactInfo{Key: "revoca_proposta", Name: "Revoca proposta", Kind: "bool", Values: []string{"sì", "no"}},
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
		_, err := tx.Exec(ctx, `update ext_change_model set revoke_proposed_at = null, revoke_reason = null, revoke_incident_id = null, revoke_proposed_by = null
			where element_id::text = $1`, ev.Element.ID)
		return err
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
		f.Set("condizione", d.Condition)
	}
	if d.ValidUntil != nil {
		f.Set("scadenza", *d.ValidUntil)
		f.Set("scaduto", *d.ValidUntil < s.now().Format(time.DateOnly))
	}
	f.Set("campione", float64(d.SampleRate))
	f.Set("revoca_proposta", d.RevokeProposedAt != nil)
	return nil
}

// Provision prepara il modulo in un tenant: spazio, tipo, relazione con gli incidenti, politica di
// approvazione del CAB e processo. Idempotente. Chi non ha ancora il tipo lo ottiene al primo uso (Ensure).
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	exec := func(sql string, args ...any) error { _, err := tx.Exec(ctx, sql, args...); return err }
	var lead any
	if adminMemberID != "" {
		lead = adminMemberID
	}
	if err := exec(`insert into spaces (tenant_id, id, key, name, kind, lead_id) values (app_tenant(), $1, $2, $3, 'service', $4)
		on conflict (tenant_id, key) do nothing`, db.NewID(), SpaceKey, SpaceName, lead); err != nil {
		return err
	}
	var typeID string
	err := tx.QueryRow(ctx, "select id from element_types where key = $1", TypeKey).Scan(&typeID)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = exec(`insert into element_types (tenant_id, id, key, name, plural_name, module, extension, is_system)
			values (app_tenant(), $1, $2, $3, 'Modelli di change standard', 'grc', 'change_model', true)`, typeID, TypeKey, TypeName)
	}
	if err != nil {
		return err
	}
	if err := exec(`insert into space_types (tenant_id, space_id, type_id) select app_tenant(), s.id, $2 from spaces s where s.key = $1
		on conflict do nothing`, SpaceKey, typeID); err != nil {
		return err
	}
	if err := exec(`insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
		values (app_tenant(), $1, $2, 'causato dal change', 'ha causato l''incidente', true) on conflict do nothing`, db.NewID(), RelCausedByChange); err != nil {
		return err
	}
	if err := engine.EnsureRefPrefixes(ctx, tx, adminMemberID); err != nil {
		return err
	}
	var hasPolicy bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from approval_policies where type_id = $1 and lower(stage) = lower($2))`, typeID, ApprovalPhase).Scan(&hasPolicy); err != nil {
		return err
	}
	if !hasPolicy {
		raw := `{"outcomes": {"approve": "Approvato", "reject": "Bozza", "defer": "Bozza"},
			"rules": [{"when": {}, "steps": [{"approvers": [{"body": "cab"}]}]}]}`
		if err := exec(`insert into approval_policies (tenant_id, id, name, type_id, stage, rules) values (app_tenant(), $1, $2, $3, $4, $5::jsonb)`,
			db.NewID(), PolicyName, typeID, ApprovalPhase, raw); err != nil {
			return err
		}
	}
	var hasProcess bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from process_definitions where type_id = $1)`, typeID).Scan(&hasProcess); err != nil {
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

// ensure prepara il tipo se manca (organizzazioni nate prima di questo modulo): lazy, al primo uso.
func (s *Service) ensure(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	var has bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
		where t.key = $1)`, TypeKey).Scan(&has); err != nil || has {
		return err
	}
	return Provision(ctx, tx, actor.MemberID)
}

// ResolveModel trova l'id di un modello dalla chiave (MCS-3, anche in minuscolo) o dall'id.
func ResolveModel(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	var id string
	err := tx.QueryRow(ctx, `select e.id::text from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		where t.key = $2 and e.deleted_at is null and (upper(e.ref) = upper($1) or e.id::text = $1
		   or exists (select 1 from element_key_aliases a where a.element_id = e.id and upper(a.alias) = upper($1)))
		limit 1`, ref, TypeKey).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.NotFound("model", "element", "modello %q inesistente", ref)
	}
	return id, err
}

// KnownCategory: i modelli approvati stanno nella categoria «done» del loro processo.
const approvedCategory = "done"

func containsFold(list []string, s string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, s) })
}

// noModel dice se l'errore è «il modello non esiste» (ResolveModel o un elemento che non si trova).
func noModel(err error) bool {
	if errors.Is(err, engine.ErrNotFound) {
		return true
	}
	var ve *engine.ValidationError
	return errors.As(err, &ve) && ve.Code == "validation.not_found"
}

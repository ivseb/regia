package change

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/change/internal/changemgmtsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

//go:embed starter/*.json
var starters embed.FS

// defaultVerifications è l'elenco di partenza delle verifiche dopo il rilascio: si modifica per
// organizzazione (change_settings.verification_template).
var defaultVerifications = []string{
	"Il monitoraggio non segnala allarmi per tutto il periodo di osservazione",
	"Le transazioni campione sono riuscite",
	"Nessun incidente è collegato al change",
	"I log non mostrano errori nuovi",
}

var roles = []struct{ key, name string }{
	{RoleChangeManager, "Change manager"},
	{RoleApplicationOwn, "Responsabile dell'applicazione"},
	{RoleOperationsOwn, "Responsabile in esercizio"},
}

// Provision prepara il modulo in un'organizzazione: spazio CHG, tipo «change», ruoli, relazione verso le
// applicazioni, processo di partenza, campi, politica di autorizzazione di partenza e impostazioni. Poi
// dà un elemento a ogni change già presente nell'anagrafica dei rilasci. Idempotente; va eseguita dopo
// l'architettura (le applicazioni) e il DevSecOps non serve: le tabelle ci sono sempre.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, true)
}

// ProvisionBase è Provision senza CAB: ogni rilascio lo autorizza il responsabile dell'applicazione.
func ProvisionBase(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, false)
}

// ProvisionStructure porta a un'organizzazione già pronta le decisioni del CAB sui rilasci d'emergenza e a rischio alto,
// se la politica è ancora quella di partenza.
func ProvisionStructure(ctx context.Context, tx pgx.Tx, _ string) error {
	rules, err := starterPolicy()
	if err != nil {
		return err
	}
	_, err = approval.ApplyStarterPolicy(ctx, tx, PolicyStage, rules, applicationOwner)
	return err
}

func provision(ctx context.Context, tx pgx.Tx, adminMemberID string, cab bool) error {
	svc := newProvisioner()
	if err := svc.prepare(ctx, tx, adminMemberID, cab); err != nil {
		return err
	}
	return svc.backfill(ctx, tx)
}

// newProvisioner è un servizio con un motore tutto suo: serve a importare processo e campi.
func newProvisioner() *Service {
	eng := engine.New()
	ap := approval.Register(eng)
	return Register(eng, ap)
}

// ready dice se l'organizzazione ha già il tipo preparato (le impostazioni si scrivono per ultime).
func ready(ctx context.Context, tx pgx.Tx) (bool, error) {
	return changemgmtsql.New(tx).IsReady(ctx, TypeKey)
}

// ensureReady prepara il tipo al primo uso in un'organizzazione che non ha rifatto Provision (modello
// testmgmt.ensureCaseType): tipo, processo, campi e change esistenti. Dopo, un controllo solo.
func (s *Service) ensureReady(ctx context.Context, tx pgx.Tx) error {
	if ok, err := ready(ctx, tx); err != nil || ok {
		return err
	}
	if err := lockTenant(ctx, tx, "prepare"); err != nil {
		return err
	}
	if ok, err := ready(ctx, tx); err != nil || ok { // un altro l'ha preparato mentre aspettavamo
		return err
	}
	if err := s.prepare(ctx, tx, "", true); err != nil {
		return err
	}
	return s.backfill(ctx, tx)
}

// lockTenant: un lucchetto per organizzazione e scopo, tenuto fino alla fine della transazione.
func lockTenant(ctx context.Context, tx pgx.Tx, what string) error {
	return changemgmtsql.New(tx).LockTenant(ctx, what)
}

// prepare crea tutto ciò che serve tranne l'elemento dei change esistenti.
func (s *Service) prepare(ctx context.Context, tx pgx.Tx, adminMemberID string, cab bool) error {
	q := changemgmtsql.New(tx)
	if err := provisionType(ctx, tx, adminMemberID); err != nil {
		return err
	}
	for _, r := range roles {
		if err := q.InsertRole(ctx, changemgmtsql.InsertRoleParams{ID: db.NewID(), Key: &r.key, Name: r.name}); err != nil {
			return err
		}
		// Se la chiave esiste già come ruolo di sistema, il ruolo diventa assegnabile anche sugli elementi.
		if err := q.AllowObjectScope(ctx, &r.key); err != nil {
			return err
		}
	}
	if err := q.InsertConcernsRelation(ctx, changemgmtsql.InsertConcernsRelationParams{ID: db.NewID(), Key: RelConcerns}); err != nil {
		return err
	}
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	// La politica prima del processo: la transizione con approvazione la richiede già attiva.
	if err := s.defaultPolicy(ctx, tx, cab); err != nil {
		return err
	}
	if err := s.importProcess(ctx, tx, actor); err != nil {
		return err
	}
	if err := s.importFields(ctx, tx, actor); err != nil {
		return err
	}
	// Le impostazioni per ultime: segnano il tipo come preparato (ready).
	return q.InsertSettings(ctx, defaultVerifications)
}

// provisionType crea lo spazio e il tipo «change» se mancano e li collega.
func provisionType(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	q := changemgmtsql.New(tx)
	spaceID, err := q.SpaceID(ctx, SpaceKey)
	if errors.Is(err, pgx.ErrNoRows) {
		spaceID = db.NewID()
		err = q.InsertSpace(ctx, changemgmtsql.InsertSpaceParams{ID: spaceID, Key: SpaceKey, LeadID: sqlval.OptionalString(adminMemberID)})
	}
	if err != nil {
		return err
	}
	typeID, err := q.TypeID(ctx, TypeKey)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = q.InsertType(ctx, changemgmtsql.InsertTypeParams{ID: typeID, Key: TypeKey})
	}
	if err != nil {
		return err
	}
	return q.LinkSpaceType(ctx, changemgmtsql.LinkSpaceTypeParams{SpaceID: spaceID, TypeID: typeID})
}

func (s *Service) importProcess(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	raw, err := starters.ReadFile("starter/change_standard.json")
	if err != nil {
		return err
	}
	b, err := engine.ParseBundle(raw)
	if err != nil {
		return fmt.Errorf("change_standard.json: %w", err)
	}
	has, err := changemgmtsql.New(tx).HasProcessForType(ctx, b.Type)
	if err != nil || has {
		return err
	}
	if _, problems, err := s.eng.Import(ctx, tx, actor, b, true); err != nil {
		return fmt.Errorf("processo del change: %w %v", err, problems)
	}
	return nil
}

// importFields porta i campi del change una volta sola: poi sono configurazione dell'organizzazione.
func (s *Service) importFields(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	has, err := changemgmtsql.New(tx).HasFieldDef(ctx, FieldClass)
	if err != nil || has {
		return err
	}
	raw, err := starters.ReadFile("starter/change_fields.json")
	if err != nil {
		return err
	}
	fb, err := engine.ParseFieldsBundle(raw)
	if err != nil {
		return err
	}
	if _, err := s.eng.ImportFields(ctx, tx, actor, fb); err != nil {
		return fmt.Errorf("campi del change: %w", err)
	}
	return nil
}

var applicationOwner = approval.Approver{Role: RoleApplicationOwn}

// defaultPolicy crea la politica di autorizzazione di partenza se manca; senza CAB decide il responsabile
// dell'applicazione. Si riscrive in Configurazione → Chi approva.
func (s *Service) defaultPolicy(ctx context.Context, tx pgx.Tx, cab bool) error {
	q := changemgmtsql.New(tx)
	has, err := q.HasPolicy(ctx, changemgmtsql.HasPolicyParams{TypeKey: TypeKey, Stage: PolicyStage})
	if err != nil || has {
		return err
	}
	rules, err := starterPolicy()
	if err == nil && !cab {
		rules, err = approval.SimpleStarterPolicy(rules, applicationOwner)
	}
	if err != nil {
		return err
	}
	return q.InsertPolicy(ctx, changemgmtsql.InsertPolicyParams{ID: db.NewID(), Name: PolicyName, Stage: PolicyStage, Rules: rules, TypeKey: TypeKey})
}

func starterPolicy() ([]byte, error) {
	// Il documento delle regole si salva com'è: la sua forma la fissa il motore di approvazione.
	step := func(approver map[string]string) []any {
		return []any{map[string]any{"approvers": []map[string]string{approver}}}
	}
	// Instradamento: l'emergenza la decide il CAB ristretto, un rischio alto il CAB, il resto il
	// responsabile dell'applicazione. Se l'organizzazione non ha l'organo, il passo resta senza approvatori e si
	// sistema in Configurazione, Chi approva.
	return json.Marshal(map[string]any{
		"outcomes": map[string]string{"approve": PhaseAuthorized, "reject": PhaseRejected, "defer": PhaseRegistered},
		"rules": []map[string]any{
			{"when": map[string]any{"if": FieldClass + ": Emergenza"}, "steps": step(map[string]string{"body": "cab_emergency"})},
			{"when": map[string]any{"if": FieldRisk + ": Alto"}, "steps": step(map[string]string{"body": "cab"})},
			{"when": map[string]any{}, "steps": step(map[string]string{"role": RoleApplicationOwn})},
		},
	})
}

// backfill dà un elemento a ogni change dell'anagrafica che non l'ha (kind «change»). Chiuso se il change
// ha già rilasci in produzione, Registrato altrimenti; l'autorizzazione non si compila: i vecchi restano
// sulla via della richiesta.
func (s *Service) backfill(ctx context.Context, tx pgx.Tx) error {
	ids, err := changemgmtsql.New(tx).ChangesWithoutElement(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.giveElement(ctx, tx, id, true); err != nil {
			return err
		}
	}
	return nil
}

// savepoint esegue fn in una transazione annidata: se fallisce, la transazione di chi chiama resta valida.
func savepoint(ctx context.Context, tx pgx.Tx, fn func(pgx.Tx) error) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(sp); err != nil {
		_ = sp.Rollback(ctx)
		return err
	}
	return sp.Commit(ctx)
}

// logFailure: un guasto della preparazione non deve fermare chi sta registrando un rilascio; si riprova al
// prossimo.
func logFailure(what string, err error) {
	slog.Default().Warn("change: "+what, "err", err)
}

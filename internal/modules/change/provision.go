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
	svc := newProvisioner()
	if err := svc.prepare(ctx, tx, adminMemberID); err != nil {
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
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from element_types where key = $1) and exists (select 1 from change_settings)`, TypeKey).Scan(&ok)
	return ok, err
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
	if err := s.prepare(ctx, tx, ""); err != nil {
		return err
	}
	return s.backfill(ctx, tx)
}

// lockTenant: un lucchetto per organizzazione e scopo, tenuto fino alla fine della transazione.
func lockTenant(ctx context.Context, tx pgx.Tx, what string) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('change/' || $1 || '/' || app_tenant()::text, 23))`, what)
	return err
}

// prepare crea tutto ciò che serve tranne l'elemento dei change esistenti.
func (s *Service) prepare(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	exec := func(sql string, args ...any) error { _, err := tx.Exec(ctx, sql, args...); return err }
	var spaceID string
	err := tx.QueryRow(ctx, "select id from spaces where key = $1", SpaceKey).Scan(&spaceID)
	if errors.Is(err, pgx.ErrNoRows) {
		spaceID = db.NewID()
		err = exec(`insert into spaces (tenant_id, id, key, name, kind, lead_id) values (app_tenant(), $1, $2, 'Change', 'service', $3)`,
			spaceID, SpaceKey, sqlval.Nullable(adminMemberID))
	}
	if err != nil {
		return err
	}
	var typeID string
	err = tx.QueryRow(ctx, "select id from element_types where key = $1", TypeKey).Scan(&typeID)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = exec(`insert into element_types (tenant_id, id, key, name, plural_name, module, is_system) values (app_tenant(), $1, $2, 'Change', 'Change', 'devsecops', true)`,
			typeID, TypeKey)
	}
	if err != nil {
		return err
	}
	if err := exec(`insert into space_types (tenant_id, space_id, type_id) values (app_tenant(), $1, $2) on conflict do nothing`, spaceID, typeID); err != nil {
		return err
	}
	for _, r := range roles {
		if err := exec(`insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), $1, $2, $3, '{}', '{object}') on conflict do nothing`,
			db.NewID(), r.key, r.name); err != nil {
			return err
		}
		// Se la chiave esiste già come ruolo di sistema, il ruolo diventa assegnabile anche sugli elementi.
		if err := exec(`update roles set scopes = array(select distinct unnest(scopes || '{object}')) where key = $1`, r.key); err != nil {
			return err
		}
	}
	if err := exec(`insert into relation_types (tenant_id, id, key, outward_name, inward_name, is_system)
		values (app_tenant(), $1, $2, 'riguarda', 'è toccata dal change', true) on conflict do nothing`, db.NewID(), RelConcerns); err != nil {
		return err
	}
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	// La politica prima del processo: la transizione con approvazione la richiede già attiva.
	if err := s.defaultPolicy(ctx, tx); err != nil {
		return err
	}
	if err := s.importProcess(ctx, tx, actor); err != nil {
		return err
	}
	if err := s.importFields(ctx, tx, actor); err != nil {
		return err
	}
	// Le impostazioni per ultime: segnano il tipo come preparato (ready).
	tmpl := defaultVerifications
	return exec(`insert into change_settings (tenant_id, verification_template) values (app_tenant(), $1) on conflict do nothing`, tmpl)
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
	var has bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
		where t.key = $1)`, b.Type).Scan(&has); err != nil || has {
		return err
	}
	if _, problems, err := s.eng.Import(ctx, tx, actor, b, true); err != nil {
		return fmt.Errorf("processo del change: %w %v", err, problems)
	}
	return nil
}

// importFields porta i campi del change una volta sola: poi sono configurazione dell'organizzazione.
func (s *Service) importFields(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	var has bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from field_defs where key = $1)", FieldClass).Scan(&has); err != nil || has {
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

// defaultPolicy: la politica di autorizzazione di partenza, senza instradamento: decide il responsabile
// dell'applicazione. Chi gestisce i CAB la riscrive (Configurazione → Chi approva).
func (s *Service) defaultPolicy(ctx context.Context, tx pgx.Tx) error {
	var has bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from approval_policies p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
		where t.key = $1 and p.stage = $2)`, TypeKey, PolicyStage).Scan(&has); err != nil || has {
		return err
	}
	step := func(approver map[string]string) []any {
		return []any{map[string]any{"approvers": []map[string]string{approver}}}
	}
	// Instradamento: l'emergenza la decide il CAB ristretto, un rischio alto il CAB, il resto il
	// responsabile dell'applicazione. Se l'organizzazione non ha l'organo, il passo resta senza approvatori e si
	// sistema in Configurazione, Chi approva.
	rules, _ := json.Marshal(map[string]any{
		"outcomes": map[string]string{"approve": PhaseAuthorized, "reject": PhaseRejected, "defer": PhaseRegistered},
		"rules": []map[string]any{
			{"when": map[string]any{"if": FieldClass + ": Emergenza"}, "steps": step(map[string]string{"body": "cab_emergency"})},
			{"when": map[string]any{"if": FieldRisk + ": Alto"}, "steps": step(map[string]string{"body": "cab"})},
			{"when": map[string]any{}, "steps": step(map[string]string{"role": RoleApplicationOwn})},
		},
	})
	_, err := tx.Exec(ctx, `insert into approval_policies (tenant_id, id, name, type_id, stage, rules)
		select app_tenant(), $1, $2, id, $3, $4 from element_types where key = $5`,
		db.NewID(), PolicyName, PolicyStage, rules, TypeKey)
	return err
}

// backfill dà un elemento a ogni change dell'anagrafica che non l'ha (kind «change»). Chiuso se il change
// ha già rilasci in produzione, Registrato altrimenti; l'autorizzazione non si compila: i vecchi restano
// sulla via della richiesta.
func (s *Service) backfill(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `select c.id::text from changes c where c.kind = 'change' and c.element_id is null order by c.created_at, c.number`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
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

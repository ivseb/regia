package sectest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// defaultChecklist: la lista di partenza di ogni tipo di test. Chi configura la cambia per la sua
// organizzazione (sectest_settings.checklist_template).
var defaultChecklist = map[string][]string{
	"pentest": {
		"Indirizzi e ambienti da provare",
		"Utenze di prova per ogni ruolo",
		"Specifiche delle API",
		"Referente tecnico durante la finestra",
		"Autorizzazione al test firmata dal responsabile dell'applicazione",
	},
	"dast": {
		"Indirizzi e ambienti da provare",
		"Utenze di prova per ogni ruolo",
		"Autorizzazione al test firmata dal responsabile dell'applicazione",
	},
	"code_review": {
		"Accesso al codice sorgente",
		"Referente tecnico per le domande",
	},
	"audit": {
		"Documenti e politiche da consegnare",
		"Referente per le interviste",
	},
}

// Provision configura il modulo in un tenant (idempotente): spazio, tipo «security_test», ruoli sugli
// elementi, impostazioni e processo di partenza. Va dopo l'architettura e i progetti.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	exec := func(sql string, args ...any) error { _, err := tx.Exec(ctx, sql, args...); return err }
	lang, err := i18n.TenantLang(ctx, tx)
	if err != nil {
		return err
	}
	if err := exec(`insert into spaces (tenant_id, id, key, name, kind, lead_id) values (app_tenant(), $1, $2, $3, 'compliance', $4)
		on conflict (tenant_id, key) do nothing`, db.NewID(), SpaceKey, i18n.Name(lang, "Test di sicurezza"), sqlval.Nullable(adminMemberID)); err != nil {
		return err
	}
	var typeID string
	err = tx.QueryRow(ctx, "select id from element_types where key = $1", TypeKey).Scan(&typeID)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = exec(`insert into element_types (tenant_id, id, key, name, module, extension, is_system) values (app_tenant(), $1, $2, $3, 'devsecops', 'security_test', true)`,
			typeID, TypeKey, i18n.Name(lang, "Test di sicurezza"))
	}
	if err != nil {
		return err
	}
	if err := exec(`insert into space_types (tenant_id, space_id, type_id)
		select app_tenant(), s.id, $2 from spaces s where s.key = $1 on conflict do nothing`, SpaceKey, typeID); err != nil {
		return err
	}
	for _, r := range []struct{ key, name string }{
		{RoleOwner, "Responsabile del test di sicurezza"},
		{RoleTest, "Esecutore del test di sicurezza"},
	} {
		if err := exec(`insert into roles (tenant_id, id, key, name, capabilities, scopes) values (app_tenant(), $1, $2, $3, '{}', '{object}') on conflict do nothing`,
			db.NewID(), r.key, i18n.Name(lang, r.name)); err != nil {
			return err
		}
		// Se la chiave esiste già come ruolo di sistema, il ruolo diventa assegnabile anche sugli elementi.
		if err := exec(`update roles set scopes = array(select distinct unnest(scopes || '{object}')) where key = $1`, r.key); err != nil {
			return err
		}
	}
	tpl := map[string][]string{}
	for k, items := range defaultChecklist {
		for _, it := range items {
			tpl[k] = append(tpl[k], i18n.Name(lang, it))
		}
	}
	raw, _ := json.Marshal(tpl)
	if err := exec(`insert into sectest_settings (tenant_id, checklist_template) values (app_tenant(), $1) on conflict do nothing`, raw); err != nil {
		return err
	}
	// Il motore che importa i pacchetti deve conoscere controlli e azioni citati dai processi.
	imp := engine.New()
	for _, g := range []string{CheckChecklist, CheckOutcome} {
		imp.Guard(g, func(context.Context, pgx.Tx, *engine.Element) error { return nil })
	}
	imp.Action(ActionStage, func(context.Context, pgx.Tx, engine.Actor, *engine.Element, engine.Action) (string, error) {
		return "", engine.ErrNoEffect
	})
	actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
	for _, f := range starterFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			return err
		}
		b, err := engine.ParseBundle(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		var has bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from process_definitions p join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
			where t.key = $1)`, b.Type).Scan(&has); err != nil {
			return err
		}
		if has {
			continue
		}
		if _, problems, err := imp.Import(ctx, tx, actor, b, true); err != nil {
			return fmt.Errorf("pacchetto %s: %w %v", f, err, problems)
		}
	}
	return nil
}

// ensureType prepara il tipo al primo uso per le organizzazioni esistenti (tipo, ruoli, processo).
func (s *Service) ensureType(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from element_types where key = $1)
		and exists (select 1 from sectest_settings) and exists (select 1 from spaces where key = $2)`, TypeKey, SpaceKey).Scan(&ok); err != nil {
		return err
	}
	if ok {
		return nil
	}
	if err := Provision(ctx, tx, actor.MemberID); err != nil {
		return err
	}
	if err := engine.EnsureRefPrefixes(ctx, tx, ""); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "sectest.setup", EntityType: TypeKey,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// Setup prepara il modulo in un tenant esistente.
func (s *Service) Setup(ctx context.Context, tx pgx.Tx, actor engine.Actor) (map[string]bool, error) {
	if !canConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if err := s.ensureType(ctx, tx, actor); err != nil {
		return nil, err
	}
	return map[string]bool{"ready": true}, nil
}

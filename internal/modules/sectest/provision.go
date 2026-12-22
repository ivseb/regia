package sectest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/sectest/internal/sectestsql"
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
	q := sectestsql.New(tx)
	lang, err := i18n.TenantLang(ctx, tx)
	if err != nil {
		return err
	}
	if err := q.CreateSpace(ctx, sectestsql.CreateSpaceParams{ID: db.NewID(), Key: SpaceKey, Name: i18n.Name(lang, "Test di sicurezza"),
		LeadID: sqlval.OptionalString(adminMemberID)}); err != nil {
		return err
	}
	if err := provisionType(ctx, q, lang); err != nil {
		return err
	}
	if err := provisionRoles(ctx, q, lang); err != nil {
		return err
	}
	tpl := map[string][]string{}
	for k, items := range defaultChecklist {
		for _, it := range items {
			tpl[k] = append(tpl[k], i18n.Name(lang, it))
		}
	}
	raw, _ := json.Marshal(tpl)
	if err := q.CreateDefaultSettings(ctx, raw); err != nil {
		return err
	}
	return importStarters(ctx, tx, q, adminMemberID)
}

// provisionType crea il tipo «security_test» se manca e lo ammette nello spazio del modulo.
func provisionType(ctx context.Context, q *sectestsql.Queries, lang string) error {
	typeID, err := q.ElementTypeID(ctx, TypeKey)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = q.CreateElementType(ctx, sectestsql.CreateElementTypeParams{ID: typeID, Key: TypeKey, Name: i18n.Name(lang, "Test di sicurezza")})
	}
	if err != nil {
		return err
	}
	return q.AllowTypeInSpace(ctx, sectestsql.AllowTypeInSpaceParams{SpaceKey: SpaceKey, TypeID: typeID})
}

// provisionRoles crea i ruoli sugli elementi del test.
func provisionRoles(ctx context.Context, q *sectestsql.Queries, lang string) error {
	for _, r := range []struct{ key, name string }{
		{RoleOwner, "Responsabile del test di sicurezza"},
		{RoleTest, "Esecutore del test di sicurezza"},
	} {
		if err := q.CreateRole(ctx, sectestsql.CreateRoleParams{ID: db.NewID(), Key: r.key, Name: i18n.Name(lang, r.name)}); err != nil {
			return err
		}
		// Se la chiave esiste già come ruolo di sistema, il ruolo diventa assegnabile anche sugli elementi.
		if err := q.AllowRoleOnElements(ctx, r.key); err != nil {
			return err
		}
	}
	return nil
}

// importStarters importa il processo di partenza se il tenant non ne ha già uno per il tipo.
func importStarters(ctx context.Context, tx pgx.Tx, q *sectestsql.Queries, adminMemberID string) error {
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
		has, err := q.HasProcessOfType(ctx, b.Type)
		if err != nil {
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
	ok, err := sectestsql.New(tx).ModuleReady(ctx, sectestsql.ModuleReadyParams{TypeKey: TypeKey, SpaceKey: SpaceKey})
	if err != nil {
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

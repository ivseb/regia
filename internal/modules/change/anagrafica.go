package change

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// sysActor è l'attore delle azioni di sistema (nessun membro, ogni permesso): crea gli elementi che nascono
// dall'anagrafica dei rilasci e porta i change in attuazione quando il rilascio riesce.
var sysActor = engine.Actor{Permissions: []string{"*"}}

// onNoted: l'anagrafica ha trovato o creato un change. Se non ha ancora il suo elemento lo crea, preparando
// prima il tipo se l'organizzazione non l'ha (primo uso). Un guasto non ferma il rilascio che lo ha
// portato: si registra e si riprova al prossimo evento.
func (s *Service) onNoted(ctx context.Context, tx pgx.Tx, changeID string) error {
	var kind string
	var element *string
	err := tx.QueryRow(ctx, `select kind, element_id::text from changes where id = $1`, changeID).Scan(&kind, &element)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if kind != "change" {
		return nil
	}
	if element != nil {
		// Già un elemento: se nel frattempo è arrivato il rilascio d'origine, lo annota (una volta).
		if err := savepoint(ctx, tx, func(sp pgx.Tx) error {
			if err := s.linkApplications(ctx, sp, *element, changeID); err != nil {
				return err
			}
			var noted bool
			if err := sp.QueryRow(ctx, `select exists (select 1 from activities where element_id = $1 and kind = 'release')`, *element).Scan(&noted); err != nil || noted {
				return err
			}
			var number string
			if err := sp.QueryRow(ctx, `select number from changes where id = $1`, changeID).Scan(&number); err != nil {
				return err
			}
			return s.noteOrigin(ctx, sp, *element, changeID, number)
		}); err != nil {
			logFailure("origine del change "+changeID, err)
		}
		return nil
	}
	if err := savepoint(ctx, tx, func(sp pgx.Tx) error {
		if err := s.ensureReady(ctx, sp); err != nil {
			return err
		}
		return s.giveElement(ctx, sp, changeID, false)
	}); err != nil {
		logFailure("elemento del change "+changeID, err)
	}
	return nil
}

// giveElement crea l'elemento di una riga dell'anagrafica che non l'ha. Idempotente. Il processo parte dopo
// il collegamento, così l'azione di registrazione trova la riga e non ne crea un'altra. Con closeIfProd (la
// migrazione dei change esistenti) un change con rilasci in produzione nasce già Chiuso.
func (s *Service) giveElement(ctx context.Context, tx pgx.Tx, changeID string, closeIfProd bool) error {
	var number, title string
	var has, prod bool
	err := tx.QueryRow(ctx, `select c.number, c.title, c.element_id is not null,
			exists (select 1 from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
			        where d.change_id = c.id and e.is_production and d.status = 'succeeded')
			or exists (select 1 from releases r join environments e on e.tenant_id = r.tenant_id and e.id = r.environment_id
			        where r.change_id = c.id and e.is_production and r.withdrawn_at is null)
		from changes c where c.id = $1 and c.kind = 'change' for update of c`, changeID).Scan(&number, &title, &has, &prod)
	if errors.Is(err, pgx.ErrNoRows) || has {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(title) == "" {
		title = number
	}
	el, err := s.eng.Create(ctx, tx, sysActor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeKey, Title: title, DeferStart: true})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update changes set element_id = $2, updated_at = now() where id = $1`, changeID, el.ID); err != nil {
		return err
	}
	if _, err := s.eng.StartProcess(ctx, tx, sysActor, el); err != nil {
		return err
	}
	if err := s.linkApplications(ctx, tx, el.ID, changeID); err != nil {
		return err
	}
	if err := s.noteOrigin(ctx, tx, el.ID, changeID, number); err != nil {
		return err
	}
	if closeIfProd && prod {
		_, err := s.eng.Transition(ctx, tx, sysActor, el.ID, PhaseClosed,
			"Già in produzione quando il modulo dei change è stato attivato: importato come chiuso.", engine.TransitionOpts{System: true})
		return err
	}
	return nil
}

// linkApplications collega il change alle applicazioni dei suoi rilasci e deploy («riguarda») e ne copia
// il responsabile dell'applicazione, se l'applicazione ne ha uno.
func (s *Service) linkApplications(ctx context.Context, tx pgx.Tx, elementID, changeID string) error {
	rows, err := tx.Query(ctx, `select distinct application_element_id::text from (
			select d.application_element_id from deployments d where d.change_id = $1
			union all
			select sv.application_element_id from releases r join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id where r.change_id = $1) x
		where application_element_id is not null`, changeID)
	if err != nil {
		return err
	}
	apps, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	return s.attachApplications(ctx, tx, elementID, apps)
}

// attachApplications: relazione «riguarda» verso ogni applicazione e responsabile copiato dall'applicazione.
func (s *Service) attachApplications(ctx context.Context, tx pgx.Tx, elementID string, apps []string) error {
	if len(apps) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `insert into relations (tenant_id, id, type_id, source_id, target_id)
		select app_tenant(), gen_random_uuid(), rt.id, $1, a.id from relation_types rt, elements a
		where rt.key = $3 and a.id::text = any($2) and a.deleted_at is null
		  and not exists (select 1 from relations x where x.type_id = rt.id and x.source_id = $1 and x.target_id = a.id)`,
		elementID, apps, RelConcerns); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `insert into stakeholders (tenant_id, element_id, role_id, member_id, group_id)
		select app_tenant(), $1, sh.role_id, sh.member_id, sh.group_id from stakeholders sh
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = $3
		where sh.element_id::text = any($2) on conflict do nothing`, elementID, apps, RoleApplicationOwn)
	return err
}

// noteOrigin scrive nella storia da quale rilascio è nato l'elemento, se ce n'è uno.
func (s *Service) noteOrigin(ctx context.Context, tx pgx.Tx, elementID, changeID, number string) error {
	var service, version, env string
	err := tx.QueryRow(ctx, `select sv.name, r.version, coalesce(en.name, '') from releases r
		join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
		left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
		where r.change_id = $1 order by r.released_at limit 1`, changeID).Scan(&service, &version, &env)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, elementID, "", "release", "devsecops",
		map[string]any{"service": service, "version": version, "environment": env, "change": number}, nil)
}

// actionRegister è l'azione «change_register» (regola alla creazione): iscrive nell'anagrafica un change
// nato dalle route degli elementi, con la sua chiave come numero.
func (s *Service) actionRegister(ctx context.Context, tx pgx.Tx, _ engine.Actor, el *engine.Element, _ engine.Action) (string, error) {
	_, err := s.rowFor(ctx, tx, el)
	return "", err
}

// rowFor trova o crea la riga dell'anagrafica del change: il numero è la chiave dell'elemento (CHG-12).
func (s *Service) rowFor(ctx context.Context, tx pgx.Tx, el *engine.Element) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select id::text from changes where element_id = $1`, el.ID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	return s.newRow(ctx, tx, el, el.Key, "")
}

// newRow scrive la riga dell'anagrafica per l'elemento: number (esterno o chiave), alias la chiave se il
// numero è esterno. Un numero già dell'anagrafica con un altro elemento si rifiuta; senza elemento, la
// riga della pipeline prende l'elemento.
func (s *Service) newRow(ctx context.Context, tx pgx.Tx, el *engine.Element, number, title string) (string, error) {
	number = strings.ToUpper(strings.TrimSpace(number))
	aliases := []string{}
	if number != strings.ToUpper(el.Key) {
		aliases = append(aliases, strings.ToUpper(el.Key))
	}
	var id string
	var taken *string
	err := tx.QueryRow(ctx, `select id::text, element_id::text from changes where number = $1 or $1 = any(aliases) order by number = $1 desc limit 1`, number).Scan(&id, &taken)
	switch {
	case err == nil && taken != nil:
		return "", engine.InvalidParams("validation.change.number_taken", "number", map[string]any{"number": number},
			"il numero %s è già di un altro change", number)
	case err == nil:
		// La pipeline lo conosce già: l'elemento diventa il suo.
		if _, err := tx.Exec(ctx, `update changes set element_id = $2, updated_at = now(),
				aliases = case when $3::text <> '' and not ($3 = any(aliases)) and not exists (select 1 from changes o where o.id <> changes.id and ($3 = o.number or $3 = any(o.aliases)))
				               then aliases || $3::text else aliases end
			where id = $1`, id, el.ID, strings.Join(aliases, "")); err != nil {
			return "", err
		}
		return id, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return "", err
	}
	// La chiave dell'elemento come alias solo se nessun altro change la usa.
	if len(aliases) > 0 {
		var used bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from changes where number = $1 or $1 = any(aliases))`, aliases[0]).Scan(&used); err != nil {
			return "", err
		}
		if used {
			aliases = []string{}
		}
	}
	id = db.NewID()
	if _, err := tx.Exec(ctx, `insert into changes (tenant_id, id, number, aliases, title, element_id) values (app_tenant(), $1, $2, $3, $4, $5)`,
		id, number, aliases, clip(title, 300), el.ID); err != nil {
		return "", err
	}
	return id, audit.Append(ctx, tx, audit.Event{Action: "devsecops.change.create", EntityType: "change", EntityID: id,
		Payload: map[string]any{"number": number, "aliases": aliases, "element": el.Key}})
}

// onInProduction: un rilascio o un deploy è riuscito in produzione con questo change. Autorizzato →
// In attuazione → In osservazione, come azione di sistema; negli altri stati non si cambia nulla.
func (s *Service) onInProduction(ctx context.Context, tx pgx.Tx, changeID string) error {
	var elementID *string
	err := tx.QueryRow(ctx, `select element_id::text from changes where id = $1 and kind = 'change'`, changeID).Scan(&elementID)
	if errors.Is(err, pgx.ErrNoRows) || elementID == nil {
		return nil
	}
	if err != nil {
		return err
	}
	el, err := s.eng.Get(ctx, tx, engine.SystemReader, *elementID)
	if err != nil {
		return err
	}
	var review bool
	if err := tx.QueryRow(ctx, `select scope_review<>'' from changes where id=$1`, changeID).Scan(&review); err != nil || review {
		return err
	}
	const why = "Rilascio in produzione riuscito"
	if el.State == PhaseRegistered {
		// In produzione senza un'autorizzazione di Regia: il gate l'ha lasciato passare per un'altra via (la fase
		// della richiesta, un sistema esterno, un override). Il change non resta «Registrato» per sempre: si chiude,
		// come i change già in produzione quando il modulo è stato attivato. La certificazione dice come è passato.
		ca, err := devsecops.ChangeAuthorizationByElement(ctx, tx, el.ID)
		if err != nil {
			return err
		}
		if ca == nil || !ca.Authorized() {
			_, err := s.eng.Transition(ctx, tx, sysActor, el.ID, PhaseClosed,
				"In produzione senza autorizzazione in Regia (via della richiesta o di un sistema esterno): chiuso.", engine.TransitionOpts{System: true})
			return err
		}
	}
	steps := map[string][]string{PhaseAuthorized: {PhaseInExecution, PhaseObserving}, PhaseInExecution: {PhaseObserving}}[el.State]
	for _, to := range steps {
		if _, err := s.eng.Transition(ctx, tx, sysActor, el.ID, to, why, engine.TransitionOpts{System: true}); err != nil {
			return err
		}
	}
	return nil
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

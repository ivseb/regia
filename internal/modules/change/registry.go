package change

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/change/internal/changemgmtsql"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

// sysActor è l'attore delle azioni di sistema (nessun membro, ogni permesso): crea gli elementi che nascono
// dall'anagrafica dei rilasci e porta i change in attuazione quando il rilascio riesce.
var sysActor = engine.Actor{Permissions: []string{"*"}}

// onNoted: l'anagrafica ha trovato o creato un change. Se non ha ancora il suo elemento lo crea, preparando
// prima il tipo se l'organizzazione non l'ha (primo uso). Un guasto non ferma il rilascio che lo ha
// portato: si registra e si riprova al prossimo evento.
func (s *Service) onNoted(ctx context.Context, tx pgx.Tx, changeID string) error {
	row, err := changemgmtsql.New(tx).ChangeKindElement(ctx, changeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	element := row.ElementID
	if row.Kind != "change" {
		return nil
	}
	if element != nil {
		// Già un elemento: se nel frattempo è arrivato il rilascio d'origine, lo annota (una volta).
		if err := savepoint(ctx, tx, func(sp pgx.Tx) error {
			if err := s.linkApplications(ctx, sp, *element, changeID); err != nil {
				return err
			}
			q := changemgmtsql.New(sp)
			noted, err := q.ReleaseNoted(ctx, *element)
			if err != nil || noted {
				return err
			}
			number, err := q.ChangeNumber(ctx, changeID)
			if err != nil {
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
	c, err := changemgmtsql.New(tx).ChangeToGive(ctx, changeID)
	if errors.Is(err, pgx.ErrNoRows) || c.HasElement {
		return nil
	}
	if err != nil {
		return err
	}
	number, title, prod := c.Number, c.Title, c.InProduction
	if strings.TrimSpace(title) == "" {
		title = number
	}
	el, err := s.eng.Create(ctx, tx, sysActor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeKey, Title: title, DeferStart: true})
	if err != nil {
		return err
	}
	if err := changemgmtsql.New(tx).SetChangeElement(ctx, changemgmtsql.SetChangeElementParams{ID: changeID, ElementID: &el.ID}); err != nil {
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
	apps, err := changemgmtsql.New(tx).ChangeApplications(ctx, &changeID)
	if err != nil {
		return err
	}
	return s.attachApplications(ctx, tx, elementID, apps)
}

// attachApplications: relazione «riguarda» verso ogni applicazione, con responsabile e unità copiati dall'applicazione.
func (s *Service) attachApplications(ctx context.Context, tx pgx.Tx, elementID string, apps []string) error {
	if len(apps) == 0 {
		return nil
	}
	q := changemgmtsql.New(tx)
	if err := q.RelateApplications(ctx, changemgmtsql.RelateApplicationsParams{ElementID: elementID, Apps: apps, RelationKey: RelConcerns}); err != nil {
		return err
	}
	if err := q.TakeApplicationsUnit(ctx, changemgmtsql.TakeApplicationsUnitParams{ElementID: elementID, Apps: apps}); err != nil {
		return err
	}
	role := RoleApplicationOwn
	return q.CopyApplicationOwners(ctx, changemgmtsql.CopyApplicationOwnersParams{ElementID: elementID, Apps: apps, RoleKey: &role})
}

// noteOrigin scrive nella storia da quale rilascio è nato l'elemento, se ce n'è uno.
func (s *Service) noteOrigin(ctx context.Context, tx pgx.Tx, elementID, changeID, number string) error {
	rel, err := changemgmtsql.New(tx).FirstRelease(ctx, &changeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, elementID, "", "release", "devsecops",
		releaseOrigin{Service: rel.Name, Version: rel.Version, Environment: rel.Environment, Change: number}, nil)
}

// actionRegister è l'azione «change_register» (regola alla creazione): iscrive nell'anagrafica un change
// nato dalle route degli elementi, con la sua chiave come numero.
func (s *Service) actionRegister(ctx context.Context, tx pgx.Tx, _ engine.Actor, el *engine.Element, _ engine.Action) (string, error) {
	_, err := s.rowFor(ctx, tx, el)
	return "", err
}

// rowFor trova o crea la riga dell'anagrafica del change: il numero è la chiave dell'elemento (CHG-12).
func (s *Service) rowFor(ctx context.Context, tx pgx.Tx, el *engine.Element) (string, error) {
	id, err := changemgmtsql.New(tx).ChangeRowByElement(ctx, &el.ID)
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
	q := changemgmtsql.New(tx)
	found, err := q.ChangeByNumber(ctx, number)
	id, taken := found.ID, found.ElementID
	switch {
	case err == nil && taken != nil:
		// I parametri di traduzione dell'errore sono una mappa per chiave: lo vuole l'errore del nucleo.
		return "", engine.InvalidParams("validation.change.number_taken", "number", map[string]any{"number": number},
			"il numero %s è già di un altro change", number)
	case err == nil:
		// La pipeline lo conosce già: l'elemento diventa il suo.
		alias := strings.Join(aliases, "")
		if err := q.AdoptChangeRow(ctx, changemgmtsql.AdoptChangeRowParams{ID: &id, ElementID: &el.ID, Alias: &alias}); err != nil {
			return "", err
		}
		return id, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return "", err
	}
	// La chiave dell'elemento come alias solo se nessun altro change la usa.
	if len(aliases) > 0 {
		used, err := q.NumberUsed(ctx, aliases[0])
		if err != nil {
			return "", err
		}
		if used {
			aliases = []string{}
		}
	}
	id = db.NewID()
	if err := q.InsertChange(ctx, changemgmtsql.InsertChangeParams{ID: id, Number: number, Aliases: aliases, Title: clip.Runes(title, 300), ElementID: &el.ID}); err != nil {
		return "", err
	}
	return id, audit.AppendPayload(ctx, tx, audit.Event{Action: "devsecops.change.create", EntityType: "change", EntityID: id},
		changeCreateAudit{Number: number, Aliases: aliases, Element: el.Key})
}

// onInProduction: un rilascio o un deploy è riuscito in produzione con questo change. Autorizzato →
// In attuazione → In osservazione, come azione di sistema; negli altri stati non si cambia nulla.
func (s *Service) onInProduction(ctx context.Context, tx pgx.Tx, changeID string) error {
	elementID, err := changemgmtsql.New(tx).ChangeElementIfChange(ctx, changeID)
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
	review, err := changemgmtsql.New(tx).ChangeScopeReview(ctx, changeID)
	if err != nil || review {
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

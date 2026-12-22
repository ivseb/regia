package engine

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/platform/audit"
)

// UpdateInput: solo i campi valorizzati cambiano. Version è obbligatoria (lock ottimistico).
type UpdateInput struct {
	Version  int
	Title    *string
	BodyText *string
	Fields   map[string]any
	// Manual: la modifica è fatta a mano (scheda, modifica in blocco, board): vale il controllo degli elementi
	// chiusi e delle richieste in approvazione (CheckEditable). Import, regole e moduli non lo impostano.
	Manual bool
}

// CheckEditable dice se un elemento si può modificare a mano: non se è chiuso (fatto o annullato: prima lo si
// riapre), per una richiesta di approvazione non finché c'è un'approvazione in attesa (prima la si ritira), e non
// se il suo modulo ne ha fermato il contenuto (frozen_content.go).
// Commenti, allegati, osservatori e ruoli non passano da qui.
func (s *Service) CheckEditable(ctx context.Context, tx pgx.Tx, el *Element) error {
	if err := s.checkOpen(ctx, tx, el); err != nil {
		return err
	}
	return s.ContentLocked(ctx, tx, el)
}

// ManualEditAccess verifica i vincoli della modifica manuale sul titolo e sul testo di un
// elemento letto con Get. In diagnosi non prende lock e non registra interventi d’ufficio.
// Le regole sui singoli campi rimangono valutate sui valori proposti durante la modifica.
func (s *Service) ManualEditAccess(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) error {
	if ok, err := s.WriteBySpace(ctx, tx, actor, el); err != nil {
		return err
	} else if !ok {
		return ErrForbidden
	}
	if err := s.CheckEditable(ctx, tx, el); err != nil {
		var ve *ValidationError
		if !ActsAsAdmin(actor) || !errors.As(err, &ve) {
			return err
		}
	}
	return s.CheckRequesterLock(ctx, tx, actor, el)
}

// checkOpen: l'elemento non è chiuso né in approvazione.
func (s *Service) checkOpen(ctx context.Context, tx pgx.Tx, el *Element) error {
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return InvalidParams("validation.element.closed", "state", map[string]any{"key": el.Key},
			"%s è chiuso: per modificarlo riaprilo", el.Key)
	}
	if el.TypeKey == "business_request" {
		n, err := elementsql.New(tx).CountPendingApprovals(ctx, el.ID)
		if err != nil {
			return err
		}
		if n > 0 {
			return InvalidParams("validation.element.in_approval", "state", map[string]any{"key": el.Key},
				"%s è in approvazione: per modificarla ritira la richiesta di approvazione", el.Key)
		}
	}
	return nil
}

// CheckEditableByID è CheckEditable partendo dall'identificatore o dalla chiave (con il controllo di lettura di Get).
func (s *Service) CheckEditableByID(ctx context.Context, tx pgx.Tx, actor Actor, id string) error {
	el, err := s.Get(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	return s.checkEditableFor(ctx, tx, actor, el)
}

// checkEditableFor è CheckEditable per una persona: chi amministra l'organizzazione modifica d'ufficio anche
// un elemento chiuso o una richiesta in approvazione (ufficio.go); la storia lo segna una volta.
func (s *Service) checkEditableFor(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) error {
	err := s.checkOpen(ctx, tx, el)
	var ve *ValidationError
	if err == nil {
		// Aperto: resta il contenuto fermo dal suo modulo, che chi amministra cambia d'ufficio allo stesso modo.
		return s.CheckContent(ctx, tx, actor, el)
	}
	if !ActsAsAdmin(actor) || !errors.As(err, &ve) {
		return err
	}
	return RecordByAdmin(ctx, tx, actor, ByAdmin{Action: "element.edit_locked", ElementID: el.ID, Once: true,
		Extra: map[string]any{"why": ve.Code}})
}

// Update modifica un elemento con i controlli di lettura, scrittura e versione: chi chiama deve essere già dentro la transazione. Un elemento chiuso o in approvazione si rifiuta con ValidationError, salvo per chi amministra l'organizzazione.
func (s *Service) Update(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, in UpdateInput) (*Element, error) {
	return s.ApplyUpdate(ctx, tx, actor, elementID, in, false)
}

// ApplyUpdate è Update; byRule = la modifica la fa un'azione di regola (set_field), con l'autorità
// del processo pubblicato: senza i controlli di lettura e scrittura di chi ha causato l'evento
// e senza il controllo della versione (la riga è bloccata qui).
func (s *Service) ApplyUpdate(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, in UpdateInput, byRule bool) (*Element, error) {
	el, err := s.lockForUpdate(ctx, tx, actor, elementID, in, byRule)
	if err != nil {
		return nil, err
	}
	changes := map[string]any{}
	title, body, err := contentChanges(el, in, changes)
	if err != nil {
		return nil, err
	}
	fields := el.Fields
	var derived []string
	var overrides []OverrideChange
	if len(in.Fields) > 0 {
		if fields, derived, overrides, err = s.updateFields(ctx, tx, actor, el, in, byRule, changes); err != nil {
			return nil, err
		}
	}
	if len(changes) == 0 {
		return el, nil
	}
	if err := WriteElementContent(ctx, tx, el.ID, actor.MemberID, title, body, fields); err != nil {
		return nil, err
	}
	if err := recordUpdate(ctx, tx, actor, el, title, fields, changes, overrides); err != nil {
		return nil, err
	}
	reader := actor
	if byRule {
		reader = SystemReader
	}
	after, err := s.Get(ctx, tx, reader, el.ID)
	if err != nil {
		return nil, err
	}
	// Regole «change:<campo>» dei campi che hanno davvero cambiato valore.
	changed := append(ChangedFields(el.Fields, fields, Keys(in.Fields)), derived...)
	if title != el.Title {
		changed = append(changed, "titolo")
	}
	if err := s.RunChangeRules(ctx, tx, actor, el, after, changed); err != nil {
		return nil, err
	}
	if err := s.FieldsChanged(ctx, tx, FieldsChangedEvent{Element: after, Before: el.Fields, Changed: changed, Actor: actor, ByRule: byRule}); err != nil {
		return nil, err
	}
	if len(changed) == 0 {
		return after, nil
	}
	return s.Get(ctx, tx, reader, el.ID)
}

// lockForUpdate legge e blocca l'elemento da modificare: una regola lo legge senza controlli, una persona
// con permesso di scrittura, versione, modificabilità e blocco per fase di chi ha aperto l'elemento.
func (s *Service) lockForUpdate(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, in UpdateInput, byRule bool) (*Element, error) {
	if byRule {
		// Testuale come in Get: selectElement è il frammento condiviso, con il lock di riga.
		el, err := ScanElement(tx.QueryRow(ctx, SelectElement+` where e.id = $1 and e.deleted_at is null for update of e`, elementID))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return el, err
	}
	el, err := s.LockForWrite(ctx, tx, actor, elementID)
	if err != nil {
		return nil, err
	}
	if ok, err := s.WriteBySpace(ctx, tx, actor, el); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrForbidden
	}
	if el.Version != in.Version {
		return nil, ErrConflict
	}
	if in.Manual {
		if err := s.checkEditableFor(ctx, tx, actor, el); err != nil {
			return nil, err
		}
	}
	// Blocco per fase di chi ha aperto l'elemento (fields_blocks.go): dopo l'invio lo modifica solo
	// quando gli torna indietro.
	if err := s.CheckRequesterLock(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	return el, nil
}

// contentChanges calcola titolo e corpo dopo la modifica e segna in changes ciò che è cambiato.
func contentChanges(el *Element, in UpdateInput, changes map[string]any) (title, body string, err error) {
	title, body = el.Title, el.BodyText
	if in.Title != nil && strings.TrimSpace(*in.Title) != el.Title {
		title = strings.TrimSpace(*in.Title)
		if title == "" || len(title) > 500 {
			return "", "", TooLong("title", 500, "titolo obbligatorio, massimo 500 caratteri")
		}
		changes["title"] = [2]string{el.Title, title}
	}
	if in.BodyText != nil && *in.BodyText != el.BodyText {
		body = *in.BodyText
		changes["body"] = true
	}
	return title, body, nil
}

// updateFields normalizza e salva i campi personalizzati della modifica, segna in changes quelli toccati
// e quelli calcolati che cambiano di conseguenza, e restituisce i valori nuovi con le deroghe cambiate.
func (s *Service) updateFields(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, in UpdateInput, byRule bool, changes map[string]any) (fields map[string]any, derived []string, overrides []OverrideChange, err error) {
	defs, err := LoadTypeFields(ctx, tx, el.TypeID)
	if err != nil {
		return nil, nil, nil, err
	}
	var rows []ValueRow
	fields, rows, err = Normalize(ctx, tx, defs, el.Fields, in.Fields, true)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := s.checkRequiredKept(ctx, tx, el, defs, in.Fields, fields); err != nil {
		return nil, nil, nil, err
	}
	// Campi bloccati dopo la fase (fields_blocks.go): per tutti tranne chi amministra, che li modifica
	// d'ufficio (LockedByAdmin); le regole del processo invece scrivono.
	if !byRule {
		err := s.CheckFieldLocks(ctx, tx, el, defs, ChangedFields(el.Fields, fields, Keys(in.Fields)))
		if err := LockedByAdmin(ctx, tx, actor, el, err, false); err != nil {
			return nil, nil, nil, err
		}
	}
	if err := SyncValues(ctx, tx, el.ID, defs, rows); err != nil {
		return nil, nil, nil, err
	}
	for k := range in.Fields {
		changes["fields."+k] = true
	}
	// I campi calcolati che cambiano da soli per il nuovo valore di un campo da cui dipendono.
	for _, k := range DerivedChanges(defs, el.Fields, fields, in.Fields) {
		changes["fields."+k] = true
		derived = append(derived, k)
	}
	return fields, derived, OverrideChanges(el.Fields, fields), nil
}

// recordUpdate scrive nella storia una voce per ogni modifica, poi la voce di registro della modifica.
func recordUpdate(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, title string, fields map[string]any, changes map[string]any, overrides []OverrideChange) error {
	for k := range changes {
		var added, removed any
		if k == "title" {
			removed, added = el.Title, title
		} else if strings.HasPrefix(k, "fields.") {
			f := strings.TrimPrefix(k, "fields.")
			removed, added = el.Fields[f], fields[f]
		}
		if err := AddActivity(ctx, tx, el.ID, actor.MemberID, "field", k, added, removed); err != nil {
			return err
		}
	}
	payload := map[string]any{"changed": Keys(changes)}
	for _, o := range overrides {
		if err := AddOverrideActivity(ctx, tx, el.ID, actor.MemberID, o); err != nil {
			return err
		}
		if o.After != nil {
			payload["override_"+o.Key] = o.After["reason"]
		} else {
			payload["override_removed_"+o.Key] = true
		}
	}
	return audit.Append(ctx, tx, audit.Event{Action: "element.update", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: WithRuleAudit(ctx, payload)})
}

// CheckUpdate controlla una modifica come Update, senza scriverla: permesso di scrittura,
// campi del tipo e valori, obbligatori della fase. Fa solo letture (va bene in una transazione
// di sola lettura): la usa chi prepara una proposta da confermare dopo, come l'assistente.
func (s *Service) CheckUpdate(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, in UpdateInput) error {
	if ok, err := s.WriteBySpace(ctx, tx, actor, el); err != nil {
		return err
	} else if !ok {
		return ErrForbidden
	}
	if err := s.CheckRequesterLock(ctx, tx, actor, el); err != nil {
		return err
	}
	if len(in.Fields) == 0 {
		return nil
	}
	defs, err := LoadTypeFields(ctx, tx, el.TypeID)
	if err != nil {
		return err
	}
	fields, _, err := Normalize(ctx, tx, defs, el.Fields, in.Fields, true)
	if err != nil {
		return err
	}
	err = s.CheckFieldLocks(ctx, tx, el, defs, ChangedFields(el.Fields, fields, Keys(in.Fields)))
	if err := LockedByAdmin(ctx, tx, actor, el, err, true); err != nil {
		return err
	}
	return s.checkRequiredKept(ctx, tx, el, defs, in.Fields, fields)
}

// checkRequiredKept rifiuta di svuotare un campo obbligatorio nella fase attuale
// (sempre obbligatorio, oppure obbligatorio da una fase già raggiunta, e visibile).
func (s *Service) checkRequiredKept(ctx context.Context, tx pgx.Tx, el *Element, defs []FieldDef, in, after map[string]any) error {
	var states []State
	var facts Facts
	for _, d := range defs {
		if _, touched := in[d.Key]; !touched || !IsEmptyValue(after[d.Key]) || IsEmptyValue(el.Fields[d.Key]) {
			continue
		}
		if !d.Required && d.RequiredFrom == "" {
			continue
		}
		if states == nil {
			fl, err := s.FlowOf(ctx, tx, el)
			if err != nil {
				return err
			}
			states = fl.States
			if states == nil {
				states = []State{}
			}
		}
		if !d.RequiredIn(states, el.State) {
			continue
		}
		if d.VisibleWhen != "" {
			if facts == nil {
				f, err := s.ElementFacts(ctx, tx, el)
				if err != nil {
					return err
				}
				facts = f
			}
			if !d.VisibleWith(facts) {
				continue
			}
		}
		if el.State != "" {
			return Required(d.Key, "«%s» è obbligatorio nella fase «%s»: non si può svuotare", d.Name, el.State)
		}
		return Required(d.Key, "«%s» è obbligatorio: non si può svuotare", d.Name)
	}
	return nil
}

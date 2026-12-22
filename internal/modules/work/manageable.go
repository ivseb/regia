package work

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Il lavoro si gestisce dalla scheda: scadenza, etichette, eliminazione, spostamento in un altro team,
// cambio di tipo. Ogni operazione ha lo stesso permesso di workItem (element.write, o il referente del team),
// scrive la storia dell'elemento e l'audit. Le informazioni per le conferme (GET) dicono prima cosa succede.

// ---------------------------------------------------------------------------
// Scadenza

// SetDue imposta (YYYY-MM-DD) o toglie (vuoto) la scadenza di una storia, un task o un bug.
// La scadenza dello sprint è la sua data di fine (sprint.go) ed è un'altra cosa: qui lo sprint non passa.
func (s *Service) SetDue(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, due string) (*engine.Element, error) {
	el, actor, err := s.workItem(ctx, tx, actor, ref, anyItem)
	if err != nil {
		return nil, err
	}
	if err := s.eng.CheckEditableByID(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	var at *time.Time
	if due = strings.TrimSpace(due); due != "" {
		if len(due) > 10 {
			due = due[:10]
		}
		d, err := time.Parse("2006-01-02", due)
		if err != nil {
			return nil, engine.InvalidValue("due", "data non valida: scrivila come anno-mese-giorno")
		}
		at = &d
	}
	same := (at == nil && el.DueAt == nil) || (at != nil && el.DueAt != nil && at.Equal(el.DueAt.UTC().Truncate(24*time.Hour)))
	if same {
		return el, nil
	}
	if err := boardsql.New(tx).SetDue(ctx, boardsql.SetDueParams{ID: el.ID, DueAt: at, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	var added, removed any // nil = nessuna data da una parte: la storia registra null
	if at != nil {
		added = dateDTO{Date: at.Format("2006-01-02")}
	}
	if el.DueAt != nil {
		removed = dateDTO{Date: el.DueAt.UTC().Format("2006-01-02")}
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "due", added, removed); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.due", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, dueAuditDTO{Key: el.Key, Due: due}); err != nil {
		return nil, err
	}
	return s.eng.Get(ctx, tx, actor, el.ID)
}

// ---------------------------------------------------------------------------
// Etichette

// ElementLabels: le etichette dell'elemento e quelle che si possono aggiungere.
type ElementLabels struct {
	Labels      []engine.Tag `json:"labels"`
	Suggestions []string     `json:"suggestions"`
}

// LabelsOf dà le etichette di un elemento (lavoro o richiesta) e i nomi di quelle già in uso nell'organizzazione.
func (s *Service) LabelsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ElementLabels, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	m, err := engine.TagsOf(ctx, tx, actor.MemberID, []string{el.ID})
	if err != nil {
		return nil, err
	}
	out := &ElementLabels{Labels: m[el.ID], Suggestions: []string{}}
	if out.Labels == nil {
		out.Labels = []engine.Tag{}
	}
	if out.Suggestions, err = boardsql.New(tx).SharedTagNames(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

// SetLabels aggiunge e toglie etichette a un solo elemento (come il comando multiplo, con lo stesso server).
func (s *Service) SetLabels(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, add, remove []string) (*ElementLabels, error) {
	el, actor, err := s.workItem(ctx, tx, actor, ref, assignable...)
	if err != nil {
		return nil, err
	}
	if len(add) == 0 && len(remove) == 0 {
		return s.LabelsOf(ctx, tx, actor, el.ID)
	}
	_, desc, err := s.bulkLabels(ctx, tx, actor, el, BulkCommand{Kind: BulkLabels, Add: add, Remove: remove})
	if err != nil {
		return nil, err
	}
	if desc != "" {
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.labels", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			labelsAuditDTO{Key: el.Key, Add: add, Remove: remove}); err != nil {
			return nil, err
		}
	}
	return s.LabelsOf(ctx, tx, actor, el.ID)
}

// LabelUse è un'etichetta dell'organizzazione con quante volte è usata (Configurazione).
type LabelUse struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
	Uses  int    `json:"uses"`
}

func requireAdmin(actor engine.Actor) error {
	if !actor.Has("tenant.admin") {
		return engine.ErrForbidden
	}
	return nil
}

// Labels elenca le etichette condivise con gli usi (solo chi amministra).
func (s *Service) Labels(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]LabelUse, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	rows, err := boardsql.New(tx).LabelUses(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]LabelUse, len(rows))
	for i, r := range rows {
		out[i] = LabelUse{ID: r.ID, Name: r.Name, Color: r.Color, Uses: int(r.Uses)}
	}
	return out, nil
}

// RenameLabel cambia il nome di un'etichetta: vale in tutti gli elementi che la portano.
func (s *Service) RenameLabel(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, name string) (*LabelUse, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "#"))
	if name == "" {
		return nil, engine.Required("name", "scrivi il nuovo nome")
	}
	if len([]rune(name)) > 50 {
		return nil, engine.TooLong("name", 50, "etichetta troppo lunga (massimo 50 caratteri)")
	}
	q := boardsql.New(tx)
	old, err := q.SharedTagName(ctx, id)
	if err != nil {
		return nil, engine.NotFound("id", "label", "etichetta inesistente")
	}
	clash, err := q.SharedTagNameTaken(ctx, boardsql.SharedTagNameTakenParams{Name: name, ID: id})
	if err != nil {
		return nil, err
	}
	if clash {
		return nil, engine.InvalidParams("validation.work.label_exists", "name", map[string]any{"name": name}, "esiste già un'etichetta «%s»", name)
	}
	if err := q.RenameTag(ctx, boardsql.RenameTagParams{ID: id, Name: name}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "work.label_rename", EntityType: "tag", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, labelRenameAuditDTO{From: old, To: name}); err != nil {
		return nil, err
	}
	list, err := s.Labels(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// DeleteLabel elimina un'etichetta e la toglie da tutti gli elementi che la portano.
func (s *Service) DeleteLabel(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	q := boardsql.New(tx)
	name, err := q.SharedTagName(ctx, id)
	if err != nil {
		return engine.NotFound("id", "label", "etichetta inesistente")
	}
	uses, err := q.DeleteElementTags(ctx, id)
	if err != nil {
		return err
	}
	if err := q.DeleteSharedTag(ctx, id); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "work.label_delete", EntityType: "tag", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, labelDeleteAuditDTO{Name: name, Uses: uses})
}

// ---------------------------------------------------------------------------
// Eliminare

// DeleteInfo dice cosa succede eliminando un elemento di lavoro dalla scheda: le stesse regole
// dell'eliminazione multipla (bulk.go): niente figli, niente ore registrate, le richieste no.
type DeleteInfo struct {
	CanDelete bool `json:"can_delete"`
	// Allowed: la persona può eliminare (element.write); senza, il comando non si mostra.
	Allowed  bool   `json:"allowed"`
	Children int    `json:"children"`
	Minutes  int    `json:"minutes"`
	Blocker  string `json:"blocker,omitempty"` // children | logged
	Sprint   string `json:"sprint,omitempty"`  // chiave dello sprint da cui sparisce
	Links    int    `json:"links"`             // collegamenti con altri elementi
}

// DeletionOf descrive l'eliminazione.
func (s *Service) DeletionOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*DeleteInfo, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := matchesTypes(ctx, tx, el.TypeID, el.TypeKey, []string{anyWork}); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.InvalidParams("validation.work.element_type_only", "element", map[string]any{"types": expandTypes(ctx, tx, []string{anyWork})}, "operazione possibile solo sul lavoro dei team")
	}
	out := &DeleteInfo{Allowed: engine.WritesOn(actor, el.UnitID, el.SharedWrite)}
	facts, err := boardsql.New(tx).DeletionFacts(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out.Children, out.Minutes, out.Links = int(facts.Children), int(facts.Minutes), int(facts.Links)
	if sp, err := currentSprint(ctx, tx, el.ID); err == nil && sp != "" {
		out.Sprint = keyOfElement(ctx, tx, sp)
	}
	switch {
	case out.Children > 0:
		out.Blocker = "children"
	case out.Minutes > 0:
		out.Blocker = "logged"
	}
	out.CanDelete = out.Allowed && out.Blocker == ""
	return out, nil
}

// ---------------------------------------------------------------------------
// Spostare in un altro team

// MoveTarget è uno spazio dove si può spostare l'elemento.
type MoveTarget struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Team string `json:"team"`
}

// MoveInfo: dove si può spostare e cosa si perde per strada.
type MoveInfo struct {
	Targets  []MoveTarget `json:"targets"`
	Children int          `json:"children"`         // elementi che si spostano con lui
	Parent   string       `json:"parent,omitempty"` // chiave dell'epica o della story che si lascia
	Sprint   string       `json:"sprint,omitempty"` // chiave dello sprint da cui esce
	Space    string       `json:"space"`
}

// descendants: l'elemento e tutti i suoi figli, dal più vicino al più lontano.
func descendants(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	return boardsql.New(tx).Descendants(ctx, id)
}

// MoveOptions elenca gli spazi dei team in cui la persona può scrivere e che ammettono il tipo
// dell'elemento e quello di tutti i suoi figli.
func (s *Service) MoveOptions(ctx context.Context, tx pgx.Tx, who engine.Actor, ref string) (*MoveInfo, error) {
	// who è la persona vera: il permesso sullo spazio di arrivo si chiede a lei, non all'attore di lavoro (workActor
	// concede element.write per l'operazione sull'elemento di partenza).
	el, actor, err := s.workItem(ctx, tx, who, ref, anyWork)
	if err != nil {
		return nil, err
	}
	ids, err := descendants(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	out := &MoveInfo{Targets: []MoveTarget{}, Children: len(ids) - 1, Space: el.SpaceKey}
	if el.ParentID != nil {
		out.Parent = keyOfElement(ctx, tx, *el.ParentID)
	}
	if sp, err := currentSprint(ctx, tx, el.ID); err == nil && sp != "" {
		out.Sprint = keyOfElement(ctx, tx, sp)
	}
	spaces, _, err := s.Spaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for _, sp := range spaces {
		if sp.SpaceID == el.SpaceID {
			continue
		}
		if ok, err := canWork(ctx, tx, who, sp.SpaceID); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		if missing, err := typesMissingIn(ctx, tx, sp.SpaceID, ids); err != nil {
			return nil, err
		} else if len(missing) > 0 {
			continue
		}
		out.Targets = append(out.Targets, MoveTarget{Key: sp.Key, Name: sp.Name, Team: sp.Team})
	}
	return out, nil
}

// typesMissingIn: i tipi degli elementi indicati che lo spazio non ammette.
func typesMissingIn(ctx context.Context, tx pgx.Tx, spaceID string, ids []string) ([]string, error) {
	return boardsql.New(tx).TypesMissingIn(ctx, boardsql.TypesMissingInParams{SpaceID: spaceID, Ids: ids})
}

// MoveToSpace sposta l'elemento (con i figli) nello spazio di un altro team.
//
// Ogni elemento spostato prende il numero successivo dello spazio di arrivo (spaces.next_number, con il lock di riga):
// la numerazione resta senza buchi e senza ripetizioni, la chiave cambia (WEB-12 → INT-40) e il database tiene la vecchia
// come alias (element_key_aliases, trigger elements_assign_ref), che continua ad aprire l'elemento. L'epica o la story
// dello spazio di partenza e lo sprint si tolgono; la posizione va in fondo all'ordine del nuovo spazio. Il processo
// si riallinea (RealignProcess): la fase si porta per nome, poi per categoria.
func (s *Service) MoveToSpace(ctx context.Context, tx pgx.Tx, who engine.Actor, ref, spaceKey string) (*engine.Element, error) {
	el, actor, sp, ids, err := s.moveToSpaceChecks(ctx, tx, who, ref, spaceKey)
	if err != nil {
		return nil, err
	}
	before, err := s.moveLoadBefore(ctx, tx, actor, ids)
	if err != nil {
		return nil, err
	}
	if err := audit.LockChain(ctx, tx); err != nil {
		return nil, err
	}
	q := boardsql.New(tx)
	if err := s.moveDetach(ctx, tx, q, actor, el, before); err != nil {
		return nil, err
	}
	oldKeys, err := moveRenumber(ctx, q, actor, sp.ID, before)
	if err != nil {
		return nil, err
	}
	if err := fillRanks(ctx, tx, sp.ID); err != nil {
		return nil, err
	}
	for _, b := range before {
		after, err := s.eng.Get(ctx, tx, actor, b.ID)
		if err != nil {
			return nil, err
		}
		if _, err := s.eng.RealignProcess(ctx, tx, actor, b, after); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, b.ID, actor.MemberID, "work", "space",
			spaceKeyDTO{Space: sp.Key, Key: after.Key}, spaceKeyDTO{Space: b.SpaceKey, Key: oldKeys[b.ID]}); err != nil {
			return nil, err
		}
	}
	fresh, err := s.eng.Get(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.move_space", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		moveSpaceAuditDTO{FromKey: el.Key, ToKey: fresh.Key, From: el.SpaceKey, To: sp.Key, Moved: len(ids)}); err != nil {
		return nil, err
	}
	return fresh, nil
}

// ---------------------------------------------------------------------------
// Cambiare tipo

// TypeChoice è un tipo verso cui si può cambiare, con quello che si porta dietro.
type TypeChoice struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// LostFields: i campi con un valore che il nuovo tipo non ha; il dato resta, ma non si mostra.
	LostFields []string `json:"lost_fields"`
	// Blocker: perché non si può (codice errore) e i suoi parametri.
	Blocker string `json:"blocker,omitempty"`
	// BlockerParams: parametri di traduzione del messaggio, diversi per ogni codice.
	BlockerParams map[string]any `json:"blocker_params,omitempty"`
	BlockerMsg    string         `json:"blocker_message,omitempty"` // il testo in italiano; le altre lingue lo traducono dal codice
}

// TypeChoices elenca i tipi di lavoro verso cui si può cambiare l'elemento.
func (s *Service) TypeChoices(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]TypeChoice, error) {
	el, actor, err := s.workItem(ctx, tx, actor, ref, anyItem)
	if err != nil {
		return nil, err
	}
	kinds, err := workItemTypes(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	oldFields, err := s.eng.TypeFields(ctx, tx, el.TypeKey)
	if err != nil {
		return nil, err
	}
	var parent *engine.Element
	if el.ParentID != nil {
		if parent, err = s.eng.Get(ctx, tx, actor, *el.ParentID); err != nil {
			return nil, err
		}
	}
	q := boardsql.New(tx)
	childTypes, err := q.ChildTypeKeys(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out := []TypeChoice{}
	for _, k := range kinds {
		if k == el.TypeKey {
			continue
		}
		c, err := s.typeChoiceFor(ctx, tx, q, typeChoiceCtx{el: el, parent: parent, childTypes: childTypes, oldFields: oldFields}, k)
		if err != nil {
			return nil, err
		}
		if c != nil {
			out = append(out, *c)
		}
	}
	return out, nil
}

// typePrefix: i due tipi hanno prefissi di chiave diversi (la chiave dipenderebbe dal tipo).
func (s *Service) typePrefix(ctx context.Context, tx pgx.Tx, a, b string) (bool, error) {
	return boardsql.New(tx).TypePrefixesDiffer(ctx, boardsql.TypePrefixesDifferParams{FirstKey: a, SecondKey: b})
}

func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// ChangeType cambia il tipo di una storia, un task, un bug o di un tipo di lavoro nuovo.
//
// Valgono gli stessi vincoli di gerarchia della creazione (parentTypesOf) per il genitore e per i figli. Il processo
// è quello del nuovo tipo, con la fase portata per nome o per categoria (RealignProcess). I campi che il nuovo tipo
// non ha restano nel dato (fields e element_values) ma la scheda non li mostra. La chiave non dipende dal tipo
// (è lo spazio e il numero): se il prefisso dei due tipi fosse diverso, l'operazione si rifiuta.
func (s *Service) ChangeType(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, typeKey string) (*engine.Element, error) {
	el, actor, err := s.workItem(ctx, tx, actor, ref, anyItem)
	if err != nil {
		return nil, err
	}
	if err := s.eng.CheckEditableByID(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	typeKey = strings.TrimSpace(typeKey)
	choices, err := s.TypeChoices(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(choices, func(c TypeChoice) bool { return c.Key == typeKey })
	if i < 0 {
		if typeKey == el.TypeKey {
			return nil, engine.InvalidParams("validation.work.change_type_same", "type", map[string]any{"type": el.TypeName}, "%s è già di tipo %s", el.Key, el.TypeName)
		}
		kinds, _ := workItemTypes(ctx, tx, false)
		return nil, engine.InvalidParams("validation.work.item_type_invalid", "type", map[string]any{"types": strings.Join(kinds, ", ")}, "tipo non ammesso: %s", strings.Join(kinds, ", "))
	}
	if c := choices[i]; c.Blocker != "" {
		return nil, engine.InvalidParams(c.Blocker, "type", c.BlockerParams, "il tipo %s non è possibile per %s", c.Name, el.Key)
	}
	q := boardsql.New(tx)
	newType, err := q.TypeByKey(ctx, typeKey)
	if err != nil {
		return nil, err
	}
	if err := q.SetElementType(ctx, boardsql.SetElementTypeParams{ID: el.ID, TypeID: newType.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	after, err := s.eng.Get(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if _, err := s.eng.RealignProcess(ctx, tx, actor, el, after); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "type",
		typeRefDTO{Type: after.TypeName, Key: after.TypeKey}, typeRefDTO{Type: el.TypeName, Key: el.TypeKey}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.change_type", EntityType: after.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		changeTypeAuditDTO{Key: after.Key, From: el.TypeKey, To: after.TypeKey, LostFields: choices[i].LostFields, PhaseFrom: el.State, PhaseTo: after.State}); err != nil {
		return nil, err
	}
	return s.eng.Get(ctx, tx, actor, el.ID)
}

// CanWorkIn dice se la persona può lavorare nello spazio (element.write o referente del team).
func (s *Service) CanWorkIn(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	return canWork(ctx, tx, actor, spaceID)
}

// typeChoiceCtx raccoglie ciò che serve a valutare ogni tipo candidato: l'elemento, il genitore, i tipi dei figli e i campi attuali.
type typeChoiceCtx struct {
	el         *engine.Element
	parent     *engine.Element
	childTypes []string
	oldFields  []engine.FieldView
}

// typeChoiceFor valuta un tipo candidato; nil se il team non lo ammette o è archiviato.
func (s *Service) typeChoiceFor(ctx context.Context, tx pgx.Tx, q *boardsql.Queries, tc typeChoiceCtx, k string) (*TypeChoice, error) {
	el, parent, childTypes, oldFields := tc.el, tc.parent, tc.childTypes, tc.oldFields
	info, err := q.TypeByKey(ctx, k)
	if err != nil || info.Archived {
		return nil, nil
	}
	name := info.Name
	c := TypeChoice{Key: k, Name: name, LostFields: []string{}}
	admitted, err := q.SpaceAdmitsType(ctx, boardsql.SpaceAdmitsTypeParams{SpaceID: el.SpaceID, TypeID: info.ID})
	if err != nil {
		return nil, err
	}
	if !admitted {
		return nil, nil // il team non lavora con quel tipo: non lo si propone
	}
	newFields, err := s.eng.TypeFields(ctx, tx, k)
	if err != nil {
		return nil, err
	}
	for _, f := range oldFields {
		if f.Archived || emptyValue(el.Fields[f.Key]) {
			continue
		}
		if !slices.ContainsFunc(newFields, func(n engine.FieldView) bool { return n.Key == f.Key && !n.Archived }) {
			c.LostFields = append(c.LostFields, f.Name)
		}
	}
	switch {
	case parent != nil && !slices.Contains(parentTypesOf(k), parent.TypeKey):
		c.Blocker, c.BlockerParams = "validation.work.change_type_parent", map[string]any{"type": name, "parent": parent.Key}
		c.BlockerMsg = fmt.Sprintf("come %s non può stare sotto %s: staccalo prima o scegli un altro tipo", name, parent.Key)
	default:
		for _, ct := range childTypes {
			if !slices.Contains(parentTypesOf(ct), k) {
				c.Blocker, c.BlockerParams = "validation.work.change_type_children", map[string]any{"type": name}
				c.BlockerMsg = fmt.Sprintf("come %s non può avere i figli che ha: spostali o eliminali prima", name)
				break
			}
		}
	}
	if c.Blocker == "" {
		if p, err := s.typePrefix(ctx, tx, k, el.TypeKey); err != nil {
			return nil, err
		} else if p {
			c.Blocker, c.BlockerParams = "validation.work.change_type_key", map[string]any{"type": name}
			c.BlockerMsg = fmt.Sprintf("la chiave di un %s è diversa: il tipo non si cambia da qui", name)
		}
	}
	return &c, nil
}

// moveToSpaceChecks fa i controlli di MoveToSpace (permessi, spazio di arrivo, tipi ammessi) e restituisce l'elemento con i suoi discendenti.
func (s *Service) moveToSpaceChecks(ctx context.Context, tx pgx.Tx, who engine.Actor, ref, spaceKey string) (*engine.Element, engine.Actor, *spaceRow, []string, error) {
	el, actor, err := s.workItem(ctx, tx, who, ref, anyWork)
	if err != nil {
		return nil, engine.Actor{}, nil, nil, err
	}
	if err := s.eng.CheckEditableByID(ctx, tx, actor, el.ID); err != nil {
		return nil, engine.Actor{}, nil, nil, err
	}
	sp, err := loadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, engine.Actor{}, nil, nil, engine.NotFound("space", "space", "spazio inesistente")
	}
	if sp.ID == el.SpaceID {
		return nil, engine.Actor{}, nil, nil, engine.InvalidParams("validation.work.move_same_space", "space", map[string]any{"space": sp.Key}, "%s è già nello spazio %s", el.Key, sp.Key)
	}
	if sp.TeamID == nil {
		return nil, engine.Actor{}, nil, nil, engine.InvalidCode("validation.work.move_not_team_space", "space", "lo spazio di arrivo non è quello di un team")
	}
	// Scrivere nello spazio di arrivo: lo chiede alla persona vera (who), non all'attore di lavoro.
	if ok, err := canWork(ctx, tx, who, sp.ID); err != nil {
		return nil, engine.Actor{}, nil, nil, err
	} else if !ok {
		return nil, engine.Actor{}, nil, nil, engine.ErrForbidden
	}
	ids, err := descendants(ctx, tx, el.ID)
	if err != nil {
		return nil, engine.Actor{}, nil, nil, err
	}
	if missing, err := typesMissingIn(ctx, tx, sp.ID, ids); err != nil {
		return nil, engine.Actor{}, nil, nil, err
	} else if len(missing) > 0 {
		return nil, engine.Actor{}, nil, nil, engine.InvalidParams("validation.work.move_type_not_admitted", "space", map[string]any{"space": sp.Key, "types": strings.Join(missing, ", ")},
			"lo spazio %s non ammette: %s", sp.Key, strings.Join(missing, ", "))
	}
	return el, actor, sp, ids, nil
}

// moveLoadBefore legge gli elementi com'erano, per riallineare il processo e per la storia.
func (s *Service) moveLoadBefore(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) ([]*engine.Element, error) {
	before := make([]*engine.Element, 0, len(ids))
	for _, id := range ids {
		b, err := s.eng.Get(ctx, tx, actor, id)
		if err != nil {
			return nil, err
		}
		before = append(before, b)
	}
	return before, nil
}

// moveDetach stacca l'elemento dall'epica o dalla story di prima e tutti dagli sprint.
func (s *Service) moveDetach(ctx context.Context, tx pgx.Tx, q *boardsql.Queries, actor engine.Actor, el *engine.Element, before []*engine.Element) error {
	if el.ParentID != nil {
		if err := q.DetachParent(ctx, el.ID); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "parent", nil, elementRef(ctx, tx, *el.ParentID)); err != nil {
			return err
		}
	}
	plannedID, err := relationTypeID(ctx, tx, RelPlannedIn)
	if err != nil {
		return err
	}
	for _, b := range before {
		if cur, err := currentSprint(ctx, tx, b.ID); err != nil {
			return err
		} else if cur != "" {
			if err := q.ClearPlannedIn(ctx, boardsql.ClearPlannedInParams{SourceID: b.ID, TypeID: plannedID}); err != nil {
				return err
			}
			if err := engine.AddActivity(ctx, tx, b.ID, actor.MemberID, "work", "sprint", nil, elementRef(ctx, tx, cur)); err != nil {
				return err
			}
		}
	}
	return nil
}

// moveRenumber assegna i numeri nuovi dello spazio di arrivo, nello stesso ordine di prima, e restituisce le vecchie chiavi.
func moveRenumber(ctx context.Context, q *boardsql.Queries, actor engine.Actor, spaceID string, before []*engine.Element) (map[string]string, error) {
	// Numeri nuovi, nello stesso ordine di prima. I tipi con prefisso proprio restano nella loro fascia riservata.
	var plain, aux int64
	for _, b := range before {
		prefixed, err := q.TypeHasPrefix(ctx, b.TypeID)
		if err != nil {
			return nil, err
		}
		if prefixed {
			aux++
		} else {
			plain++
		}
	}
	next, err := q.ReserveNumbers(ctx, boardsql.ReserveNumbersParams{ID: spaceID, Plain: plain, Aux: aux})
	if err != nil {
		return nil, err
	}
	nextPlain, nextAux := next.NextPlain, next.NextAux
	oldKeys := map[string]string{}
	for _, b := range before {
		prefixed, err := q.TypeHasPrefix(ctx, b.TypeID)
		if err != nil {
			return nil, err
		}
		n := nextPlain
		if prefixed {
			n = engine.AuxNumberBase + nextAux
			nextAux++
		} else {
			nextPlain++
		}
		if err := q.MoveElementToSpace(ctx, boardsql.MoveElementToSpaceParams{ID: b.ID, SpaceID: spaceID, Number: n, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return nil, err
		}
		oldKeys[b.ID] = b.Key
	}
	return oldKeys, nil
}

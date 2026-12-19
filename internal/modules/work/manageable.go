package work

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	if _, err := tx.Exec(ctx, `update elements set due_at = $2, version = version + 1, updated_by = $3 where id = $1`,
		el.ID, at, sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	var added, removed any
	if at != nil {
		added = map[string]any{"date": at.Format("2006-01-02")}
	}
	if el.DueAt != nil {
		removed = map[string]any{"date": el.DueAt.UTC().Format("2006-01-02")}
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "due", added, removed); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "element.due", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"key": el.Key, "due": due}}); err != nil {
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
	rows, err := tx.Query(ctx, `select name from tags where owner_id is null order by lower(name) limit 300`)
	if err != nil {
		return nil, err
	}
	if out.Suggestions, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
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
		if err := audit.Append(ctx, tx, audit.Event{Action: "element.labels", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"key": el.Key, "add": add, "remove": remove}}); err != nil {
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
	rows, err := tx.Query(ctx, `select t.id::text, t.name, coalesce(t.color, ''),
		(select count(*) from element_tags et join elements e on e.tenant_id = et.tenant_id and e.id = et.element_id and e.deleted_at is null
		  where et.tag_id = t.id)::int
		from tags t where t.owner_id is null order by lower(t.name)`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[LabelUse])
	if out == nil {
		out = []LabelUse{}
	}
	return out, err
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
	var old string
	if err := tx.QueryRow(ctx, `select name from tags where id::text = $1 and owner_id is null`, id).Scan(&old); err != nil {
		return nil, engine.NotFound("id", "label", "etichetta inesistente")
	}
	var clash bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from tags where owner_id is null and lower(name) = lower($1) and id::text <> $2)`, name, id).Scan(&clash); err != nil {
		return nil, err
	}
	if clash {
		return nil, engine.InvalidParams("validation.work.label_exists", "name", map[string]any{"name": name}, "esiste già un'etichetta «%s»", name)
	}
	if _, err := tx.Exec(ctx, `update tags set name = $2 where id::text = $1`, id, name); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "work.label_rename", EntityType: "tag", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"from": old, "to": name}}); err != nil {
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
	var name string
	if err := tx.QueryRow(ctx, `select name from tags where id::text = $1 and owner_id is null`, id).Scan(&name); err != nil {
		return engine.NotFound("id", "label", "etichetta inesistente")
	}
	tag, err := tx.Exec(ctx, `delete from element_tags where tag_id::text = $1`, id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from tags where id::text = $1 and owner_id is null`, id); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "work.label_delete", EntityType: "tag", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"name": name, "uses": tag.RowsAffected()}})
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
	if err := tx.QueryRow(ctx, `select (select count(*) from elements where parent_id = $1 and deleted_at is null)::int,
		coalesce((select sum(minutes) from work_logs where element_id = $1), 0)::int,
		(select count(*) from relations where (source_id = $1 or target_id = $1) and type_id <> (select id from relation_types where key = 'planned_in'))::int`, el.ID).
		Scan(&out.Children, &out.Minutes, &out.Links); err != nil {
		return nil, err
	}
	if sp, err := currentSprint(ctx, tx, el.ID); err == nil && sp != "" {
		if r, ok := elementRef(ctx, tx, sp).(map[string]any); ok {
			out.Sprint, _ = r["key"].(string)
		}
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
	rows, err := tx.Query(ctx, `with recursive t as (
			select id, 0 as d from elements where id = $1
			union all
			select c.id, t.d + 1 from elements c join t on c.parent_id = t.id where c.deleted_at is null and t.d < 10)
		select e.id::text from t join elements e on e.id = t.id order by t.d, e.number`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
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
		if r, ok := elementRef(ctx, tx, *el.ParentID).(map[string]any); ok {
			out.Parent, _ = r["key"].(string)
		}
	}
	if sp, err := currentSprint(ctx, tx, el.ID); err == nil && sp != "" {
		if r, ok := elementRef(ctx, tx, sp).(map[string]any); ok {
			out.Sprint, _ = r["key"].(string)
		}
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
	rows, err := tx.Query(ctx, `select distinct t.name from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		where e.id::text = any($2) and not exists (select 1 from space_types st where st.space_id = $1 and st.type_id = e.type_id)
		order by t.name`, spaceID, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// MoveToSpace sposta l'elemento (con i figli) nello spazio di un altro team.
//
// Ogni elemento spostato prende il numero successivo dello spazio di arrivo (spaces.next_number, con il lock di riga):
// la numerazione resta senza buchi e senza ripetizioni, la chiave cambia (WEB-12 → INT-40) e il database tiene la vecchia
// come alias (element_key_aliases, trigger elements_assign_ref), che continua ad aprire l'elemento. L'epica o la story
// dello spazio di partenza e lo sprint si tolgono; la posizione va in fondo all'ordine del nuovo spazio. Il processo
// si riallinea (RealignProcess): la fase si porta per nome, poi per categoria.
func (s *Service) MoveToSpace(ctx context.Context, tx pgx.Tx, who engine.Actor, ref, spaceKey string) (*engine.Element, error) {
	el, actor, err := s.workItem(ctx, tx, who, ref, anyWork)
	if err != nil {
		return nil, err
	}
	if err := s.eng.CheckEditableByID(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	sp, err := loadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, engine.NotFound("space", "space", "spazio inesistente")
	}
	if sp.ID == el.SpaceID {
		return nil, engine.InvalidParams("validation.work.move_same_space", "space", map[string]any{"space": sp.Key}, "%s è già nello spazio %s", el.Key, sp.Key)
	}
	if sp.TeamID == nil {
		return nil, engine.InvalidCode("validation.work.move_not_team_space", "space", "lo spazio di arrivo non è quello di un team")
	}
	// Scrivere nello spazio di arrivo: lo chiede alla persona vera (who), non all'attore di lavoro.
	if ok, err := canWork(ctx, tx, who, sp.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	ids, err := descendants(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if missing, err := typesMissingIn(ctx, tx, sp.ID, ids); err != nil {
		return nil, err
	} else if len(missing) > 0 {
		return nil, engine.InvalidParams("validation.work.move_type_not_admitted", "space", map[string]any{"space": sp.Key, "types": strings.Join(missing, ", ")},
			"lo spazio %s non ammette: %s", sp.Key, strings.Join(missing, ", "))
	}
	// Com'erano, per riallineare il processo e per la storia.
	before := make([]*engine.Element, 0, len(ids))
	for _, id := range ids {
		b, err := s.eng.Get(ctx, tx, actor, id)
		if err != nil {
			return nil, err
		}
		before = append(before, b)
	}
	if err := audit.LockChain(ctx, tx); err != nil {
		return nil, err
	}
	// Staccare dall'epica o dalla story di prima, e dagli sprint.
	if el.ParentID != nil {
		if _, err := tx.Exec(ctx, `update elements set parent_id = null where id = $1`, el.ID); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "parent", nil, elementRef(ctx, tx, *el.ParentID)); err != nil {
			return nil, err
		}
	}
	plannedID, err := relationTypeID(ctx, tx, RelPlannedIn)
	if err != nil {
		return nil, err
	}
	for _, b := range before {
		if cur, err := currentSprint(ctx, tx, b.ID); err != nil {
			return nil, err
		} else if cur != "" {
			if _, err := tx.Exec(ctx, `delete from relations where source_id = $1 and type_id = $2`, b.ID, plannedID); err != nil {
				return nil, err
			}
			if err := engine.AddActivity(ctx, tx, b.ID, actor.MemberID, "work", "sprint", nil, elementRef(ctx, tx, cur)); err != nil {
				return nil, err
			}
		}
	}
	// Numeri nuovi, nello stesso ordine di prima. I tipi con prefisso proprio restano nella loro fascia riservata.
	var plain, aux int64
	for _, b := range before {
		var prefixed bool
		if err := tx.QueryRow(ctx, `select ref_prefix is not null from element_types where id = $1`, b.TypeID).Scan(&prefixed); err != nil {
			return nil, err
		}
		if prefixed {
			aux++
		} else {
			plain++
		}
	}
	var nextPlain, nextAux int64
	if err := tx.QueryRow(ctx, `update spaces set next_number = next_number + $2, next_aux_number = next_aux_number + $3 where id = $1
		returning next_number - $2, next_aux_number - $3`, sp.ID, plain, aux).Scan(&nextPlain, &nextAux); err != nil {
		return nil, err
	}
	oldKeys := map[string]string{}
	for _, b := range before {
		var prefixed bool
		if err := tx.QueryRow(ctx, `select ref_prefix is not null from element_types where id = $1`, b.TypeID).Scan(&prefixed); err != nil {
			return nil, err
		}
		n := nextPlain
		if prefixed {
			n = engine.AuxNumberBase + nextAux
			nextAux++
		} else {
			nextPlain++
		}
		if _, err := tx.Exec(ctx, `update elements set space_id = $2, number = $3, rank = null, version = version + 1, updated_by = $4 where id = $1`,
			b.ID, sp.ID, n, sqlval.Nullable(actor.MemberID)); err != nil {
			return nil, err
		}
		oldKeys[b.ID] = b.Key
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
			map[string]any{"space": sp.Key, "key": after.Key}, map[string]any{"space": b.SpaceKey, "key": oldKeys[b.ID]}); err != nil {
			return nil, err
		}
	}
	fresh, err := s.eng.Get(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "element.move_space", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"from_key": el.Key, "to_key": fresh.Key, "from": el.SpaceKey, "to": sp.Key, "moved": len(ids)}}); err != nil {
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
	Blocker       string         `json:"blocker,omitempty"`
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
	kids, err := tx.Query(ctx, `select distinct t.key from elements c join element_types t on t.tenant_id = c.tenant_id and t.id = c.type_id
		where c.parent_id = $1 and c.deleted_at is null`, el.ID)
	if err != nil {
		return nil, err
	}
	childTypes, err := pgx.CollectRows(kids, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := []TypeChoice{}
	for _, k := range kinds {
		if k == el.TypeKey {
			continue
		}
		var name string
		var typeID string
		var archived bool
		if err := tx.QueryRow(ctx, `select id::text, name, archived_at is not null from element_types where key = $1`, k).Scan(&typeID, &name, &archived); err != nil || archived {
			continue
		}
		c := TypeChoice{Key: k, Name: name, LostFields: []string{}}
		var admitted bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from space_types where space_id = $1 and type_id::text = $2)`, el.SpaceID, typeID).Scan(&admitted); err != nil {
			return nil, err
		}
		if !admitted {
			continue // il team non lavora con quel tipo: non lo si propone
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
		out = append(out, c)
	}
	return out, nil
}

// typePrefix: i due tipi hanno prefissi di chiave diversi (la chiave dipenderebbe dal tipo).
func (s *Service) typePrefix(ctx context.Context, tx pgx.Tx, a, b string) (bool, error) {
	var differ bool
	err := tx.QueryRow(ctx, `select (select coalesce(ref_prefix, '') from element_types where key = $1) <> (select coalesce(ref_prefix, '') from element_types where key = $2)`, a, b).Scan(&differ)
	return differ, err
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
	var newID string
	if err := tx.QueryRow(ctx, `select id::text from element_types where key = $1`, typeKey).Scan(&newID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update elements set type_id = $2, version = version + 1, updated_by = $3 where id = $1`, el.ID, newID, sqlval.Nullable(actor.MemberID)); err != nil {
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
		map[string]any{"type": after.TypeName, "key": after.TypeKey}, map[string]any{"type": el.TypeName, "key": el.TypeKey}); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "element.change_type", EntityType: after.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"key": after.Key, "from": el.TypeKey, "to": after.TypeKey, "lost_fields": choices[i].LostFields, "phase_from": el.State, "phase_to": after.State}}); err != nil {
		return nil, err
	}
	return s.eng.Get(ctx, tx, actor, el.ID)
}

// CanWorkIn dice se la persona può lavorare nello spazio (element.write o referente del team).
func (s *Service) CanWorkIn(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string) (bool, error) {
	return canWork(ctx, tx, actor, spaceID)
}

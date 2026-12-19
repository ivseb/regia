package engine

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"
)

// LinkedElement è un elemento collegato (genitore, figlio o relazione) da mostrare nel dettaglio.
type LinkedElement struct {
	ID            string `json:"id"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	Type          string `json:"type"`
	TypeName      string `json:"type_name"`
	State         string `json:"state"`
	StateCategory string `json:"state_category"`
	// Relation: per le relazioni, il nome nel verso dell'elemento (es. "dipende da").
	Relation string `json:"relation,omitempty"`
	// Solo per le relazioni (item_links.go): come si toglie e, se non da qui, dove si gestisce.
	RelationID  string `json:"relation_id,omitempty"`
	RelationKey string `json:"relation_key,omitempty"`
	CanRemove   bool   `json:"can_remove"`
	Manage      string `json:"manage,omitempty"`
	// NoAccess: l'elemento si vede solo in breve; per aprirlo serve la lettura del suo tipo (type_reads.go).
	NoAccess bool `json:"no_access,omitempty"`
}

// Links sono i collegamenti di un elemento.
type Links struct {
	Parent    *LinkedElement  `json:"parent"`
	Children  []LinkedElement `json:"children"`
	Relations []LinkedElement `json:"relations"`
	// CanAdd e AddTypes: chi può scrivere l'elemento aggiunge collegamenti, di questi tipi (item_links.go).
	CanAdd   bool      `json:"can_add"`
	AddTypes []AddType `json:"add_types"`
	// Hidden: collegamenti verso oggetti che chi legge non può vedere. Se ne dice solo il numero, senza
	// chiave né titolo: chi legge sa che c'è qualcosa, non cosa.
	Hidden int `json:"hidden"`
}

const linkedColumns = `e.id::text, coalesce(e.ref, ''), e.title, t.key, t.name, coalesce(o.name, ''), coalesce(o.category, '')`
const linkedFrom = `
	from elements e
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id`

func scanLinked(r pgx.CollectableRow) (LinkedElement, error) {
	var l LinkedElement
	err := r.Scan(&l.ID, &l.Key, &l.Title, &l.Type, &l.TypeName, &l.State, &l.StateCategory, &l.Relation)
	return l, err
}

// scanRelated legge una relazione: l'elemento collegato più il collegamento che lo lega.
func scanRelated(r pgx.CollectableRow) (LinkedElement, error) {
	var l LinkedElement
	var system bool
	err := r.Scan(&l.ID, &l.Key, &l.Title, &l.Type, &l.TypeName, &l.State, &l.StateCategory, &l.Relation,
		&l.RelationID, &l.RelationKey, &system)
	l.CanRemove = removableRelation(l.RelationKey, system)
	l.Manage = manageOf(l.RelationKey)
	return l, err
}

// ElementLinks restituisce genitore, figli (al massimo 200) e relazioni nei due versi.
// Chi non ha element.read (richiedente del portale) vede solo ciò che potrebbe aprire.
func (s *Service) ElementLinks(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) (*Links, error) {
	out := &Links{Children: []LinkedElement{}, Relations: []LinkedElement{}, AddTypes: []AddType{}}
	// Con spazi riservati o ruoli sugli spazi si controlla ogni collegamento (space_access.go).
	sc, err := s.scopeOf(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	// I collegati di un tipo con lettura propria (rischi, incidenti, fornitori) restano in breve: chiave,
	// titolo e stato si vedono, NoAccess dice che la scheda non si apre.
	hiddenTypes := HiddenTypes(actor)
	brief := func(list []LinkedElement) ([]LinkedElement, error) {
		for i := range list {
			if slices.Contains(hiddenTypes, list[i].Type) {
				ok, err := s.typeReadOK(ctx, tx, actor, list[i].ID)
				if err != nil {
					return nil, err
				}
				list[i].NoAccess = !ok
			}
		}
		return list, nil
	}
	visible := func(list []LinkedElement) ([]LinkedElement, error) {
		if actor.Has("element.read") && len(sc.hidden) == 0 && len(sc.confHidden) == 0 {
			return brief(list)
		}
		keep := list[:0]
		for _, l := range list {
			ok, err := s.CanRead(ctx, tx, actor.Brief(), l.ID)
			if err != nil {
				return nil, err
			}
			if ok {
				keep = append(keep, l)
			}
		}
		return brief(keep)
	}
	if el.ParentID != nil {
		rows, err := tx.Query(ctx, `select `+linkedColumns+`, ''`+linkedFrom+` where e.id = $1 and e.deleted_at is null`, *el.ParentID)
		if err != nil {
			return nil, err
		}
		parents, err := pgx.CollectRows(rows, scanLinked)
		if err != nil {
			return nil, err
		}
		if parents, err = visible(parents); err != nil {
			return nil, err
		}
		if len(parents) > 0 {
			out.Parent = &parents[0]
		}
	}
	rows, err := tx.Query(ctx, `select `+linkedColumns+`, ''`+linkedFrom+`
		where e.parent_id = $1 and e.deleted_at is null and not e.is_draft order by t.name, e.number limit 200`, el.ID)
	if err != nil {
		return nil, err
	}
	if out.Children, err = pgx.CollectRows(rows, scanLinked); err != nil {
		return nil, err
	}
	if out.Children, err = visible(out.Children); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `
		select `+linkedColumns+`, rt.outward_name, r.id::text, rt.key, rt.is_system`+linkedFrom+`
		join relations r on r.tenant_id = e.tenant_id and r.target_id = e.id
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
		where r.source_id = $1 and e.deleted_at is null
		union all
		select `+linkedColumns+`, rt.inward_name, r.id::text, rt.key, rt.is_system`+linkedFrom+`
		join relations r on r.tenant_id = e.tenant_id and r.source_id = e.id
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
		where r.target_id = $1 and e.deleted_at is null
		limit 200`, el.ID)
	if err != nil {
		return nil, err
	}
	if out.Relations, err = pgx.CollectRows(rows, scanRelated); err != nil {
		return nil, err
	}
	listed := len(out.Relations)
	if out.Relations, err = visible(out.Relations); err != nil {
		return nil, err
	}
	// La RLS toglie dalla query sopra i collegati che non si vedono; la tabella dei collegamenti no.
	if err := tx.QueryRow(ctx, `select count(*) from relations r
		where (r.source_id = $1 and not exists (select from elements e where e.id = r.target_id))
		   or (r.target_id = $1 and not exists (select from elements e where e.id = r.source_id))`, el.ID).Scan(&out.Hidden); err != nil {
		return nil, err
	}
	out.Hidden += listed - len(out.Relations)
	// Chi può scrivere l'elemento aggiunge e toglie collegamenti, anche se l'elemento è chiuso.
	canWrite, err := s.writeBySpace(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if canWrite {
		if out.AddTypes, err = s.addTypes(ctx, tx, el); err != nil {
			return nil, err
		}
		out.CanAdd = len(out.AddTypes) > 0
	}
	for i := range out.Relations {
		out.Relations[i].CanRemove = out.Relations[i].CanRemove && canWrite
	}
	return out, nil
}

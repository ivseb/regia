package element

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/visibility"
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

func linkedOfParent(r elementsql.GetLinkedParentRow) LinkedElement {
	return LinkedElement{ID: r.ID, Key: r.Ref, Title: r.Title, Type: r.TypeKey, TypeName: r.TypeName, State: r.State, StateCategory: r.StateCategory}
}

func linkedOfChild(r elementsql.ListLinkedChildrenRow) LinkedElement {
	return LinkedElement{ID: r.ID, Key: r.Ref, Title: r.Title, Type: r.TypeKey, TypeName: r.TypeName, State: r.State, StateCategory: r.StateCategory}
}

// linkedOfRelation legge una relazione: l'elemento collegato più il collegamento che lo lega.
func linkedOfRelation(r elementsql.ListLinkedRelationsRow) LinkedElement {
	return LinkedElement{ID: r.ID, Key: r.Ref, Title: r.Title, Type: r.TypeKey, TypeName: r.TypeName, State: r.State, StateCategory: r.StateCategory,
		Relation: r.Relation, RelationID: r.RelationID, RelationKey: r.RelationKey,
		CanRemove: removableRelation(r.RelationKey, r.IsSystem), Manage: manageOf(r.RelationKey)}
}

// linkVisibility dà il filtro che toglie dai collegati quelli che chi agisce non può leggere
// e segna come «senza accesso» quelli di tipi con lettura propria.
func (s *Service) linkVisibility(ctx context.Context, tx pgx.Tx, actor core.Actor, sc visibility.SpaceScope) func([]LinkedElement) ([]LinkedElement, error) {
	// I collegati di un tipo con lettura propria (rischi, incidenti, fornitori) restano in breve: chiave,
	// titolo e stato si vedono, NoAccess dice che la scheda non si apre.
	hiddenTypes := visibility.HiddenTypes(actor)
	brief := func(list []LinkedElement) ([]LinkedElement, error) {
		for i := range list {
			if slices.Contains(hiddenTypes, list[i].Type) {
				ok, err := s.TypeReadOK(ctx, tx, actor, list[i].ID)
				if err != nil {
					return nil, err
				}
				list[i].NoAccess = !ok
			}
		}
		return list, nil
	}
	visible := func(list []LinkedElement) ([]LinkedElement, error) {
		if actor.Has("element.read") && len(sc.Hidden) == 0 && len(sc.ConfHidden) == 0 {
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
	return visible
}

// ElementLinks restituisce genitore, figli (al massimo 200) e relazioni nei due versi.
// Chi non ha element.read (richiedente del portale) vede solo ciò che potrebbe aprire.
func (s *Service) ElementLinks(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) (*Links, error) {
	out := &Links{Children: []LinkedElement{}, Relations: []LinkedElement{}, AddTypes: []AddType{}}
	// Con spazi riservati o ruoli sugli spazi si controlla ogni collegamento (space_access.go).
	sc, err := s.ScopeOf(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	visible := s.linkVisibility(ctx, tx, actor, sc)
	q := elementsql.New(tx)
	if el.ParentID != nil {
		var parents []LinkedElement
		// Un genitore eliminato non si trova: la lista resta vuota, senza errore.
		row, err := q.GetLinkedParent(ctx, *el.ParentID)
		if err == nil {
			parents = []LinkedElement{linkedOfParent(row)}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if parents, err = visible(parents); err != nil {
			return nil, err
		}
		if len(parents) > 0 {
			out.Parent = &parents[0]
		}
	}
	children, err := q.ListLinkedChildren(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, c := range children {
		out.Children = append(out.Children, linkedOfChild(c))
	}
	if out.Children, err = visible(out.Children); err != nil {
		return nil, err
	}
	relations, err := q.ListLinkedRelations(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range relations {
		out.Relations = append(out.Relations, linkedOfRelation(r))
	}
	listed := len(out.Relations)
	if out.Relations, err = visible(out.Relations); err != nil {
		return nil, err
	}
	// La RLS toglie dalla query sopra i collegati che non si vedono; la tabella dei collegamenti no.
	hidden, err := q.CountHiddenRelations(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out.Hidden = int(hidden)
	out.Hidden += listed - len(out.Relations)
	// Chi può scrivere l'elemento aggiunge e toglie collegamenti, anche se l'elemento è chiuso.
	canWrite, err := s.WriteBySpace(ctx, tx, actor, el)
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

package knowledge

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/sqlval"
)

// Draft rimane fuori dal catalogo pubblico. Revision protegge le schede concorrenti,
// BaseVersion impedisce di sovrascrivere una versione pubblicata nel frattempo.
type Draft struct {
	ID          string    `json:"id"`
	Space       string    `json:"space"`
	Page        string    `json:"page,omitempty"`
	Parent      string    `json:"parent,omitempty"`
	Template    string    `json:"template,omitempty"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	Note        string    `json:"note"`
	Revision    int       `json:"revision"`
	BaseVersion int       `json:"base_version"`
	Updated     time.Time `json:"updated_at"`
}

func draftOf(r knowledgesql.GetDraftRow) Draft {
	return Draft{ID: r.ID, Space: r.Space, Page: r.Page, Parent: r.Parent, Template: r.Template, Title: r.Title, Body: r.Body, Note: r.Note,
		Revision: int(r.Revision), BaseVersion: int(r.BaseVersion), Updated: r.UpdatedAt}
}

// Drafts elenca le bozze private di chi chiama, solo degli spazi in cui oggi può scrivere.
func (s *Service) Drafts(ctx context.Context, tx pgx.Tx, a engine.Actor) ([]Draft, error) {
	spaces, err := s.Spaces(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	allowed := []string{}
	for _, sp := range spaces {
		if sp.Rights.Write {
			allowed = append(allowed, sp.ID)
		}
	}
	rows, err := knowledgesql.New(tx).ListDrafts(ctx, knowledgesql.ListDraftsParams{MemberID: a.MemberID, SpaceIds: allowed})
	if err != nil {
		return nil, err
	}
	list := make([]Draft, len(rows))
	for i, r := range rows {
		list[i] = draftOf(knowledgesql.GetDraftRow(r))
	}
	return list, nil
}

// Draft legge una bozza di chi chiama; ErrNotFound se è di un altro. Con lock la riga si
// blocca per la transazione. Serve il diritto di scrittura sullo spazio.
func (s *Service) Draft(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, lock bool) (Draft, error) {
	q := knowledgesql.New(tx)
	var row knowledgesql.GetDraftRow
	var err error
	if lock {
		var locked knowledgesql.LockDraftRow
		locked, err = q.LockDraft(ctx, knowledgesql.LockDraftParams{MemberID: a.MemberID, ID: id})
		row = knowledgesql.GetDraftRow(locked)
	} else {
		row, err = q.GetDraft(ctx, knowledgesql.GetDraftParams{MemberID: a.MemberID, ID: id})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.ErrNotFound
	}
	if err != nil {
		return Draft{}, err
	}
	d := draftOf(row)
	sp, err := s.readableSpace(ctx, tx, a, d.Space)
	if err != nil {
		return Draft{}, err
	}
	if !sp.Rights.Write {
		return Draft{}, engine.ErrForbidden
	}
	if d.Page != "" {
		if _, _, _, err = s.loadPage(ctx, tx, a, d.Page, false); err != nil {
			return Draft{}, err
		}
	}
	return d, nil
}

// WriteDraft crea (id vuoto) o aggiorna una bozza privata. In aggiornamento ErrStale se la
// revisione non è quella corrente; in creazione la bozza su una pagina esistente vale solo
// se la versione di base è ancora quella in vigore. Restituisce la bozza riletta.
func (s *Service) WriteDraft(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in Draft) (Draft, error) {
	if id != "" {
		d, err := s.Draft(ctx, tx, a, id, true)
		if err != nil {
			return Draft{}, err
		}
		if d.Revision != in.Revision {
			return Draft{}, ErrStale
		}
		d.Title, d.Body, d.Note = in.Title, in.Body, in.Note
		in = d
	}
	sp, err := s.readableSpace(ctx, tx, a, in.Space)
	if err != nil {
		return Draft{}, err
	}
	if !sp.Rights.Write {
		return Draft{}, engine.ErrForbidden
	}
	var pageID *string
	if id == "" {
		pageID, err = s.prepareNewDraft(ctx, tx, a, sp, &in)
		if err != nil {
			return Draft{}, err
		}
	}
	if _, ok := cleanBody(in.Body); !ok || utf8.RuneCountInString(in.Title) > 500 || utf8.RuneCountInString(in.Note) > 4000 {
		return Draft{}, engine.InvalidValue("body", "bozza non valida o troppo lunga")
	}
	q := knowledgesql.New(tx)
	if id == "" {
		id, err = q.InsertDraft(ctx, knowledgesql.InsertDraftParams{AuthorID: a.MemberID, SpaceID: sp.ID, PageID: pageID, ParentRef: in.Parent,
			Template: in.Template, Title: in.Title, Body: in.Body, Note: in.Note, BaseVersion: int32(in.BaseVersion)})
		if errors.Is(err, pgx.ErrNoRows) {
			return Draft{}, ErrStale
		}
	} else {
		err = q.UpdateDraft(ctx, knowledgesql.UpdateDraftParams{Title: in.Title, Body: in.Body, Note: in.Note, ID: id, AuthorID: a.MemberID})
	}
	if err != nil {
		return Draft{}, err
	}
	return s.Draft(ctx, tx, a, id, false)
}

// prepareNewDraft controlla pagina base, genitore e modello di una bozza nuova e li normalizza in in; restituisce la pagina modificata, se c'è.
func (s *Service) prepareNewDraft(ctx context.Context, tx pgx.Tx, a engine.Actor, sp *Space, in *Draft) (*string, error) {
	if in.Page != "" {
		el, _, k, err := s.loadPage(ctx, tx, a, in.Page, false)
		if err != nil {
			return nil, err
		}
		if el.SpaceID != sp.ID {
			return nil, engine.ErrForbidden
		}
		if k.version != in.BaseVersion {
			return nil, ErrStale
		}
		in.Parent, in.Template = "", ""
		return &el.ID, nil
	}
	in.BaseVersion = 0
	if in.Parent != "" {
		el, _, _, err := s.loadPage(ctx, tx, a, in.Parent, false)
		if err != nil {
			return nil, err
		}
		if el.SpaceID != sp.ID {
			return nil, engine.ErrNotFound
		}
		in.Parent = el.Key
	}
	if in.Template != "" && in.Body == "" {
		tpl, err := templateFor(ctx, tx, sp.ID, in.Template)
		if err != nil {
			return nil, err
		}
		name, err := knowledgesql.New(tx).MemberNameByID(ctx, a.MemberID)
		if err != nil {
			return nil, err
		}
		in.Body = fill(tpl.Body, strings.TrimSpace(in.Title), name, time.Now())
	}
	return nil, nil
}

// DiscardDraft elimina la bozza alla revisione indicata; ErrStale se nel frattempo è cambiata o non c'è più.
func (s *Service) DiscardDraft(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, revision int) error {
	rev, err := sqlval.Int32(revision)
	if err != nil {
		return err
	}
	deleted, err := knowledgesql.New(tx).DeleteDraft(ctx, knowledgesql.DeleteDraftParams{AuthorID: a.MemberID, ID: id, Revision: rev})
	if err == nil && deleted != 1 {
		return ErrStale
	}
	return err
}

// PublishDraft pubblica la bozza come nuova pagina o come nuova versione della pagina di
// partenza, poi la elimina. ErrStale se la revisione non è quella corrente o la pagina è
// cambiata dopo la base.
func (s *Service) PublishDraft(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, revision int) (*PageView, error) {
	d, err := s.Draft(ctx, tx, a, id, true)
	if err != nil {
		return nil, err
	}
	if revision != d.Revision {
		return nil, ErrStale
	}
	var v *PageView
	if d.Page == "" {
		v, err = s.CreatePage(ctx, tx, a, d.Space, CreateInput{Title: d.Title, Body: d.Body, Note: d.Note, Template: d.Template, Parent: d.Parent, prepared: true})
	} else {
		v, err = s.SavePage(ctx, tx, a, d.Page, SaveInput{Title: &d.Title, Body: d.Body, Note: d.Note, BaseVersion: d.BaseVersion})
	}
	if err != nil {
		return nil, err
	}
	return v, s.DiscardDraft(ctx, tx, a, id, revision)
}

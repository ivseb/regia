package knowledge

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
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

const draftSelect = `select d.id::text, s.key, coalesce(e.ref,''), d.parent_ref, d.template, d.title, d.note, d.revision, d.base_version,d.updated_at, `
const draftFrom = ` from kb_private_drafts d
 join spaces s on s.tenant_id=d.tenant_id and s.id=d.space_id
 left join elements e on e.tenant_id=d.tenant_id and e.id=d.page_id
 where d.author_id=$1 and (d.page_id is null or (e.ref is not null and e.deleted_at is null and e.space_id=d.space_id
 and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))))`

func readDraft(row pgx.Row) (Draft, error) {
	var d Draft
	err := row.Scan(&d.ID, &d.Space, &d.Page, &d.Parent, &d.Template, &d.Title, &d.Note, &d.Revision, &d.BaseVersion, &d.Updated, &d.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.ErrNotFound
	}
	return d, err
}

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
	rows, err := tx.Query(ctx, draftSelect+"''"+draftFrom+` and d.space_id=any($2::uuid[]) order by d.updated_at desc`, a.MemberID, allowed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Draft{}
	for rows.Next() {
		d, err := readDraft(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func (s *Service) Draft(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, lock bool) (Draft, error) {
	q := draftSelect + "d.body" + draftFrom + " and d.id::text=$2"
	if lock {
		q += " for update of d"
	}
	d, err := readDraft(tx.QueryRow(ctx, q, a.MemberID, id))
	if err != nil {
		return Draft{}, err
	}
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
	var pageID any
	if id == "" {
		if in.Page != "" {
			el, _, k, err := s.loadPage(ctx, tx, a, in.Page, false)
			if err != nil {
				return Draft{}, err
			}
			if el.SpaceID != sp.ID {
				return Draft{}, engine.ErrForbidden
			}
			if k.version != in.BaseVersion {
				return Draft{}, ErrStale
			}
			pageID = el.ID
			in.Parent, in.Template = "", ""
		} else {
			in.BaseVersion = 0
			if in.Parent != "" {
				el, _, _, err := s.loadPage(ctx, tx, a, in.Parent, false)
				if err != nil {
					return Draft{}, err
				}
				if el.SpaceID != sp.ID {
					return Draft{}, engine.ErrNotFound
				}
				in.Parent = el.Key
			}
			if in.Template != "" && in.Body == "" {
				tpl, err := templateFor(ctx, tx, sp.ID, in.Template)
				if err != nil {
					return Draft{}, err
				}
				var name string
				if err := tx.QueryRow(ctx, `select display_name from members where id=$1`, a.MemberID).Scan(&name); err != nil {
					return Draft{}, err
				}
				in.Body = fill(tpl.Body, strings.TrimSpace(in.Title), name, time.Now())
			}
		}
	}
	if _, ok := cleanBody(in.Body); !ok || utf8.RuneCountInString(in.Title) > 500 || utf8.RuneCountInString(in.Note) > 4000 {
		return Draft{}, engine.InvalidValue("body", "bozza non valida o troppo lunga")
	}
	if id == "" {
		err = tx.QueryRow(ctx, `insert into kb_private_drafts(tenant_id,author_id,space_id,page_id,parent_ref,template,title,body,note,base_version)
    values(app_tenant(),$1,$2,$3,$4,$5,$6,$7,$8,$9) on conflict do nothing returning id::text`, a.MemberID, sp.ID, pageID, in.Parent, in.Template, in.Title, in.Body, in.Note, in.BaseVersion).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return Draft{}, ErrStale
		}
	} else {
		_, err = tx.Exec(ctx, `update kb_private_drafts set title=$1,body=$2,note=$3,revision=revision+1,updated_at=now() where id=$4 and author_id=$5`, in.Title, in.Body, in.Note, id, a.MemberID)
	}
	if err != nil {
		return Draft{}, err
	}
	return s.Draft(ctx, tx, a, id, false)
}

func (s *Service) DiscardDraft(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, revision int) error {
	tag, err := tx.Exec(ctx, `delete from kb_private_drafts where author_id=$1 and id::text=$2 and revision=$3`, a.MemberID, id, revision)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrStale
	}
	return err
}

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

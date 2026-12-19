package github

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
)

type SourceReader struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

const readerDirectory = `select 'member' kind,id,display_name as name from members
 where member_type='standard' and status='active' and (access_until is null or access_until>now())
 union all select 'group',id,name from groups where system_kind is distinct from 'all_members'`

func ReaderCandidates(ctx context.Context, tx pgx.Tx, query string) ([]SourceReader, error) {
	if len([]rune(strings.TrimSpace(query))) < 2 {
		return []SourceReader{}, nil
	}
	rows, err := tx.Query(ctx, `select kind,id::text,name from (`+readerDirectory+`) d
 where strpos(lower(name),lower($1))>0 order by lower(name),id limit 21`, strings.TrimSpace(query))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[SourceReader])
}

func loadReaders(ctx context.Context, tx pgx.Tx, app string, byName map[string][]SourceReader) error {
	rows, err := tx.Query(ctx, `select a.source,case when r.member_id is null then 'group' else 'member' end,
 coalesce(r.member_id,r.group_id)::text,coalesce(m.display_name,g.name)
 from application_sources a join application_source_readers r using(tenant_id,source)
 left join members m on (m.tenant_id,m.id)=(r.tenant_id,r.member_id)
 left join groups g on (g.tenant_id,g.id)=(r.tenant_id,r.group_id)
 where a.application_id=$1 order by 4,3`, app)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var name string
		var r SourceReader
		if err := rows.Scan(&name, &r.Kind, &r.ID, &r.Name); err != nil {
			return err
		}
		byName[name] = append(byName[name], r)
	}
	return rows.Err()
}

// La revisione della sorgente è già stata verificata e bloccata nella stessa transazione.
// La disattivazione azzera le deleghe per evitare riattivazioni accidentali.
func saveReaders(ctx context.Context, tx pgx.Tx, name string, in SourceChange) error {
	if in.Remove || in.Enabled && in.Readers == nil {
		return nil
	}
	if len(in.Readers) > 100 {
		return engine.TooLong("readers", 100, "readers")
	}
	if _, err := tx.Exec(ctx, `delete from application_source_readers where source=$1`, name); err != nil {
		return err
	}
	if !in.Enabled || len(in.Readers) == 0 {
		return nil
	}
	var members, groups []string
	for _, r := range in.Readers {
		if !engine.IsUUID(r.ID) {
			return engine.ErrNotFound
		}
		switch r.Kind {
		case "member":
			members = append(members, r.ID)
		case "group":
			groups = append(groups, r.ID)
		default:
			return engine.ErrNotFound
		}
	}
	tag, err := tx.Exec(ctx, `insert into application_source_readers(source,member_id,group_id)
 select $1,case when kind='member' then id end,case when kind='group' then id end
 from (`+readerDirectory+`) d where (kind='member' and id=any($2::uuid[])) or (kind='group' and id=any($3::uuid[]))`, name, members, groups)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != int64(len(in.Readers)) {
		return engine.ErrConflict
	}
	return nil
}

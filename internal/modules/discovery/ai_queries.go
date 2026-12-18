package discovery

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// ConfirmedNote è una nota confermata, usata come contesto per l'assistente.
type ConfirmedNote struct {
	Kind    string
	Content Proposal
}

// SourceForAssistant legge l'ultima versione di una fonte.
func SourceForAssistant(ctx context.Context, tx pgx.Tx, id, source string) (version, title, body string, private bool, err error) {
	err = tx.QueryRow(ctx, `select version::text,title,body,private from discovery_sources where discovery_id=$1 and id=$2 order by version desc limit 1`, id, source).Scan(&version, &title, &body, &private)
	return
}

// ConfirmedNotes elenca le note confermate più utili al contesto, nell'ordine di importanza.
func ConfirmedNotes(ctx context.Context, tx pgx.Tx, id string) ([]ConfirmedNote, error) {
	rows, err := tx.Query(ctx, `select kind,content from (select distinct on(id) id,kind,content,version from discovery_notes where discovery_id=$1 and kind in('vision','decision','question','analysis','candidate') order by id,version desc) t where content->>'confirmed'='true' order by case kind when 'vision' then 0 when 'decision' then 1 when 'question' then 2 else 3 end,id limit 18`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConfirmedNote
	for rows.Next() {
		var n ConfirmedNote
		if err = rows.Scan(&n.Kind, &n.Content); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CachedSummary legge una sintesi ancora valida della persona.
func CachedSummary(ctx context.Context, tx pgx.Tx, id, digest string) (string, error) {
	var summary string
	err := tx.QueryRow(ctx, `select result->>'summary' from discovery_summaries where discovery_id=$1 and member_id=app_member() and digest=$2 and expires>now()`, id, digest).Scan(&summary)
	return summary, err
}

// StoreSummary toglie le sintesi scadute della persona e salva quella nuova.
func StoreSummary(ctx context.Context, tx pgx.Tx, id, digest, summary string) error {
	if _, err := tx.Exec(ctx, `delete from discovery_summaries where expires<now() and member_id=app_member()`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `insert into discovery_summaries(discovery_id,member_id,digest,result)values($1,app_member(),$2,jsonb_build_object('summary',$3::text)) on conflict do nothing`, id, digest, summary)
	return err
}

// GithubRepositoryIsUnique controlla che il nome corrisponda a un solo archivio di un collegamento GitHub attivo.
func GithubRepositoryIsUnique(ctx context.Context, tx pgx.Tx, repo string) (bool, error) {
	var unique bool
	err := tx.QueryRow(ctx, `select count(*)=1 from connector_repositories r
			  join integrations i on (i.tenant_id,i.id)=(r.tenant_id,r.integration_id)
			  where i.active and i.kind='github' and lower(r.full_name)=lower($1)
			  and r.missing_since is null and not r.archived`, repo).Scan(&unique)
	return unique, err
}

// RelatedVision è un'altra area di lavoro leggibile da tutte le persone dell'area corrente.
type RelatedVision struct {
	ID, Title, Goal, Vision string
}

// RelatedVisions cerca altre aree sugli stessi temi che ogni persona dell'area corrente può già leggere.
func RelatedVisions(ctx context.Context, tx pgx.Tx, id string, topics []string) ([]RelatedVision, error) {
	rows, err := tx.Query(ctx, `
 select d.id::text,d.title,d.goal,coalesce(v.content->>'body','')
 from discoveries d
 left join lateral (select content from discovery_notes where discovery_id=d.id and kind='vision'
 order by version desc limit 1) v on v.content->>'confirmed'='true'
 cross join lateral (select count(*) score from unnest($2::text[]) term
 where strpos(lower(d.title||' '||d.goal||' '||coalesce(v.content->>'body','')),term)>0) hit
 where d.id<>$1 and not d.archived and hit.score>0 and discovery_visible(d.id)
 and (d.owner_id=app_member() or exists(select from discovery_members m where m.discovery_id=d.id and m.member_id=app_member()))
 and not exists(select from (select owner_id m from discoveries where id=$1 union select member_id from discovery_members where discovery_id=$1) x
  where x.m<>d.owner_id and not exists(select from discovery_members dm where dm.discovery_id=d.id and dm.member_id=x.m))
 order by hit.score desc,d.changed desc,d.id limit 4`, id, topics)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RelatedVision
	for rows.Next() {
		var v RelatedVision
		if err := rows.Scan(&v.ID, &v.Title, &v.Goal, &v.Vision); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

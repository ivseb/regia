-- name: CodeFindingsOfVersion :many
-- Per ogni categoria analizzata, i rilievi della versione da installare che nessuno ha deciso di accettare. Vale l'analisi
-- di quella versione o dello stesso commit, mai di un altro; senza versione, l'ultima analisi di una versione.
with scans as (
  select distinct on (c.category, c.scanner) c.category, c.fingerprints from code_scans c
  where c.service_id = sqlc.arg(service_id)::uuid and c.category = any(sqlc.arg(categories)::text[])
    and case when sqlc.arg(version)::text = '' then c.version <> ''
      else c.version = sqlc.arg(version)::text or (sqlc.arg(commit)::text <> '' and c.commit = sqlc.arg(commit)::text) end
  order by c.category, c.scanner, (c.version = sqlc.arg(version)::text) desc, c.scanned_at desc
)
select s.category, count(distinct f.id)::int as findings from scans s
left join findings f on f.service_id = sqlc.arg(service_id)::uuid and f.category = s.category and f.fingerprint = any(s.fingerprints)
  and (f.severity = any(sqlc.arg(severities)::text[]) or f.validity = 'valid')
  and (f.category <> 'secret' or not sqlc.arg(valid_only)::boolean or f.validity = 'valid') and f.stage not in ('exception', 'false_positive', 'not_affected')
group by s.category;

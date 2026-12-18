-- Codici inglesi per i valori che i vincoli ammettevano solo in italiano.
-- Per ogni colonna: via il vincolo, valori tradotti, vincolo nuovo con lo stesso nome, default tradotto.
-- I trigger che rendono immutabili alcune righe si sospendono solo per questo aggiornamento.

create function pg_temp.recode(tbl text, col text, map jsonb) returns void language plpgsql as $$
declare k text;
begin
  for k in select jsonb_object_keys(map) loop
    execute format('update %I set %I = $1 where %I = $2', tbl, col, col) using map ->> k, k;
  end loop;
end $$;

alter table changes disable trigger change_review_grant;
alter table meeting_items disable trigger meeting_items_immutable;

-- Ambiente di prova: ruolo dell'organizzazione nel collegamento.
alter table sandbox_links drop constraint sandbox_links_role_check;
select pg_temp.recode('sandbox_links', 'role', '{"principale": "main", "prova": "sandbox"}');
alter table sandbox_links add constraint sandbox_links_role_check check (role in ('main', 'sandbox'));

-- Ratifica di una decisione d'urgenza.
alter table approval_steps drop constraint approval_steps_ratification_outcome_ck;
select pg_temp.recode('approval_steps', 'ratification_outcome', '{"ratificata": "ratified", "non_ratificata": "not_ratified"}');
alter table approval_steps add constraint approval_steps_ratification_outcome_ck
  check (ratification_outcome is null or ratification_outcome in ('ratified', 'not_ratified'));

-- Verifiche dopo il change.
alter table change_verifications drop constraint change_verifications_decided;
alter table change_verifications drop constraint change_verifications_outcome_check;
select pg_temp.recode('change_verifications', 'outcome', '{"da_fare": "todo", "non_applicabile": "not_applicable"}');
alter table change_verifications alter column outcome set default 'todo';
alter table change_verifications add constraint change_verifications_outcome_check check (outcome in ('todo', 'ok', 'ko', 'not_applicable'));
alter table change_verifications add constraint change_verifications_decided check ((outcome = 'todo') = (decided_at is null));

-- Chi ha autorizzato il change.
alter table changes drop constraint changes_authorized_via_check;
select pg_temp.recode('changes', 'authorized_via', '{"responsabile": "owner", "cab_ristretto": "restricted_cab", "esterno": "external"}');
alter table changes add constraint changes_authorized_via_check
  check (authorized_via in ('standard', 'owner', 'cab', 'restricted_cab', 'external'));

-- Scopo di un punto all'ordine del giorno.
alter table meeting_items drop constraint meeting_items_purpose_check;
select pg_temp.recode('meeting_items', 'purpose', '{"decisione": "decision", "revisione_a_posteriori": "retrospective_review", "campione": "sample", "informazione": "information", "revoca": "revocation", "ratifica": "ratification"}');
alter table meeting_items alter column purpose set default 'decision';
alter table meeting_items add constraint meeting_items_purpose_check
  check (purpose in ('decision', 'retrospective_review', 'sample', 'information', 'revocation', 'ratification'));

-- Chi ha scritto: una persona o l'assistente.
alter table regulatory_notification_drafts drop constraint regulatory_notification_drafts_source_check;
alter table wiki_pages drop constraint wiki_pages_updated_by_check;
alter table wiki_revisions drop constraint wiki_revisions_author_check;
select pg_temp.recode('regulatory_notification_drafts', 'source', '{"assistente": "assistant", "persona": "person"}');
select pg_temp.recode('wiki_pages', 'updated_by', '{"assistente": "assistant", "persona": "person"}');
select pg_temp.recode('wiki_revisions', 'author', '{"assistente": "assistant", "persona": "person"}');
alter table wiki_pages alter column updated_by set default 'person';
alter table regulatory_notification_drafts add constraint regulatory_notification_drafts_source_check check (source in ('assistant', 'person'));
alter table wiki_pages add constraint wiki_pages_updated_by_check check (updated_by in ('person', 'assistant'));
alter table wiki_revisions add constraint wiki_revisions_author_check check (author in ('person', 'assistant'));

-- Wiki: operazione di una revisione, fonte, esito dell'ultimo aggiornamento.
alter table wiki_revisions drop constraint wiki_revisions_op_check;
select pg_temp.recode('wiki_revisions', 'op', '{"crea": "create", "modifica": "update", "elimina": "delete", "ripristina": "restore", "annulla": "undo"}');
alter table wiki_revisions add constraint wiki_revisions_op_check check (op in ('create', 'update', 'delete', 'restore', 'undo'));

alter table wiki_sources drop constraint wiki_sources_kind_check;
select pg_temp.recode('wiki_sources', 'kind', '{"elemento": "element", "risposta": "answer"}');
alter table wiki_sources add constraint wiki_sources_kind_check check (kind in ('element', 'answer'));

alter table wiki_state drop constraint wiki_state_last_outcome_check;
select pg_temp.recode('wiki_state', 'last_outcome', '{"nulla": "nothing", "errore": "error"}');
alter table wiki_state add constraint wiki_state_last_outcome_check check (last_outcome is null or last_outcome in ('ok', 'nothing', 'error'));

alter table changes enable trigger change_review_grant;
alter table meeting_items enable trigger meeting_items_immutable;

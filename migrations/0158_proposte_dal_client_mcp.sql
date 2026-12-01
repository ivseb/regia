-- Proposte scritte da un assistente esterno tramite il server MCP (docs/ai-mcp.md «Proporre casi
-- di test, story e impatti», docs/sviluppo/ai.md «Proposte dal client MCP»).
--
-- Gli strumenti proponi_casi_di_test, proponi_story e proponi_impatti registrano nelle stesse
-- tabelle delle funzioni A, C e D le proposte scritte dal modello del client della persona (Claude
-- Code, Claude Desktop, un IDE): passano dagli stessi controlli di Regia e la persona le decide
-- nell'interfaccia come le altre. L'origine le distingue nella scheda e nella resa delle proposte:
-- «regia» = il modello configurato in Regia, «mcp» = il modello del client (nessun costo per
-- l'organizzazione).

alter table test_case_ai_proposals add column origin text not null default 'regia' check (origin in ('regia','mcp'));
alter table story_ai_proposals add column origin text not null default 'regia' check (origin in ('regia','mcp'));
alter table impact_ai_proposals add column origin text not null default 'regia' check (origin in ('regia','mcp'));

-- Anche l'origine di una proposta di story non cambia dopo l'inserimento.
create or replace function story_ai_proposals_immutable() returns trigger language plpgsql as $$
begin
  if new.tenant_id <> old.tenant_id or new.id <> old.id or new.epic_id <> old.epic_id or new.position <> old.position
     or new.title <> old.title or new.description <> old.description or new.criteria <> old.criteria
     or new.points is distinct from old.points or new.reason <> old.reason or new.confidence <> old.confidence
     or new.created_by <> old.created_by or new.created_at <> old.created_at or new.origin <> old.origin then
    raise exception 'le proposte di story dell''AI non si modificano';
  end if;
  if old.status <> 'proposed' and new.status is distinct from old.status then
    raise exception 'proposta di story già decisa';
  end if;
  return new;
end $$;

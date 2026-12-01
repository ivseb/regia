-- Story proposte dall'AI per un epic (funzione «story», docs/ai.md e docs/sviluppo/ai.md «Story
-- dall'epic»).
--
-- Il modello propone fino a dieci story, ognuna con titolo, descrizione, criteri di accettazione
-- in Markdown (elenco), stima indicativa in punti se la story ha il campo, motivo e confidenza.
-- Regia scarta i doppioni delle story già sotto l'epic e le story senza criteri. La persona sceglie
-- quali creare, anche cambiando titolo, descrizione, criteri e punti, e scarta le altre. Le
-- proposte non cambiano dopo la creazione (la persona cambia la story che nasce, non la proposta):
-- si aggiornano solo lo stato, la story creata e l'errore. Restano finché non si decide e le vede
-- solo chi le ha chieste: vengono da dati letti con i suoi permessi. Una nuova richiesta per lo
-- stesso epic supera quelle ancora aperte. Lo stato serve alla resa delle proposte.

create table story_ai_proposals (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  epic_id uuid not null,
  position integer not null default 0,
  title text not null check (length(title) between 1 and 500),
  description text not null default '' check (length(description) <= 4000),
  -- Criteri di accettazione in Markdown, un punto d'elenco per criterio: mai vuoti.
  criteria text not null check (length(btrim(criteria)) between 1 and 8000),
  -- Stima indicativa nel campo «punti» della story; null se il tipo non lo prevede o il modello non la dà.
  points numeric check (points is null or (points > 0 and points <= 100)),
  reason text not null default '' check (length(reason) <= 1000),
  confidence text not null check (confidence in ('alta','media','bassa')),
  -- accepted: creata com'era; edited: creata dopo averla cambiata; failed: accettata ma non creata.
  status text not null default 'proposed' check (status in ('proposed','accepted','edited','discarded','superseded','failed')),
  -- La story creata. Niente chiave esterna: la storia della proposta resta anche se la story sparisce.
  story_id uuid,
  error text check (error is null or length(error) <= 1000),
  created_by uuid not null,
  created_at timestamptz not null default now(),
  decided_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, epic_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete cascade
);
create index on story_ai_proposals (tenant_id, epic_id, created_by) where status = 'proposed';
create index on story_ai_proposals (tenant_id, created_at);
select enable_tenant_rls('story_ai_proposals');

-- Immutabili: dopo l'inserimento cambiano solo lo stato, la story creata, l'errore e la data della
-- decisione; una proposta decisa non torna aperta.
create function story_ai_proposals_immutable() returns trigger language plpgsql as $$
begin
  if new.tenant_id <> old.tenant_id or new.id <> old.id or new.epic_id <> old.epic_id or new.position <> old.position
     or new.title <> old.title or new.description <> old.description or new.criteria <> old.criteria
     or new.points is distinct from old.points or new.reason <> old.reason or new.confidence <> old.confidence
     or new.created_by <> old.created_by or new.created_at <> old.created_at then
    raise exception 'le proposte di story dell''AI non si modificano';
  end if;
  if old.status <> 'proposed' and new.status is distinct from old.status then
    raise exception 'proposta di story già decisa';
  end if;
  return new;
end $$;
create trigger story_ai_proposals_immutable before update on story_ai_proposals
  for each row execute function story_ai_proposals_immutable();

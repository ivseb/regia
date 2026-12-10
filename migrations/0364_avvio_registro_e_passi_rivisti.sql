-- «Inizia da qui»: (1) i passi «di partenza» che una persona ha riguardato e dato per buoni; (2) il registro dei
-- modelli applicati ricostruito per le organizzazioni nate dalla riga di comando, che prima non scriveva in
-- avvio_applicazioni (la pagina «Cosa è applicato» diceva «Nessun modello»).

-- Un passo con contenuti portati da un modello (o nati con l'organizzazione) conta come «di partenza, da rivedere»
-- finché qualcuno non lo conferma qui; un cambiamento fatto a mano lo rende fatto da solo.
create table avvio_passi_rivisti (
  tenant_id uuid not null references tenants(id) on delete cascade,
  step text not null check (step in ('spazi', 'processo', 'valutazioni', 'organi')),
  reviewed_by uuid,
  reviewed_at timestamptz not null default now(),
  primary key (tenant_id, step),
  foreign key (tenant_id, reviewed_by) references members (tenant_id, id) on delete set null (reviewed_by)
);
create index on avvio_passi_rivisti (tenant_id, reviewed_by);
select enable_tenant_rls('avvio_passi_rivisti');

-- Ricostruzione sicura: l'applicazione di un modello lascia sempre un evento «avvio.model.apply» nel registro di
-- audit, con la chiave del modello. Dove c'è l'evento e manca la riga, la si scrive (la data è quella dell'evento).
insert into avvio_applicazioni (tenant_id, model, kind, key, applied_by, applied_at)
select distinct on (a.tenant_id, a.payload ->> 'model')
       a.tenant_id, a.payload ->> 'model', 'modello', a.payload ->> 'model', m.id, a.at
  from audit_log a
  left join members m on m.tenant_id = a.tenant_id and m.id = a.actor_member_id
 where a.action = 'avvio.model.apply'
   and a.tenant_id is not null
   and a.payload ->> 'model' ~ '^[a-z][a-z0-9_]{0,40}$'
 order by a.tenant_id, a.payload ->> 'model', a.at desc
on conflict (tenant_id, kind, key) do nothing;

-- Gli organi di governo dei modelli applicati: si riconoscono dal nome (italiano o inglese) tra quelli che il
-- modello porta; un organo con lo stesso nome creato a mano prima del modello resta «portato dal modello» solo se
-- il modello risulta applicato, che è la stessa regola con cui il modello salta gli organi già presenti.
insert into avvio_applicazioni (tenant_id, model, kind, key, applied_by, applied_at)
select distinct on (g.tenant_id, b.key) g.tenant_id, b.model, 'organo', b.key, null, ap.applied_at
  from (values
    ('banca_assicurazione', 'rischi_ict', 'Comitato rischi ICT', 'ICT risk committee'),
    ('banca_assicurazione', 'sicurezza_info', 'Comitato sicurezza delle informazioni', 'Information security committee'),
    ('banca_assicurazione', 'architetture', 'Comitato architetture', 'Architecture board'),
    ('banca_assicurazione', 'modifiche_cab', 'Comitato modifiche (CAB)', 'Change advisory board (CAB)'),
    ('sdlc_regolato', 'comitato_investimenti', 'Comitato investimenti', 'Investment committee'),
    ('sdlc_regolato', 'design_authority', 'Design Authority', 'Design Authority'),
    ('sdlc_regolato', 'cab', 'Comitato modifiche (CAB)', 'Change advisory board (CAB)'),
    ('sdlc_regolato', 'cab_ristretto', 'CAB ristretto per le emergenze', 'Emergency CAB'),
    ('sdlc_regolato', 'comitato_rischi', 'Comitato rischi', 'Risk committee')
  ) as b(model, key, it, en)
  join avvio_applicazioni ap on ap.kind = 'modello' and ap.key = b.model
  join governance_bodies g on g.tenant_id = ap.tenant_id and g.name in (b.it, b.en)
 order by g.tenant_id, b.key, ap.applied_at
on conflict (tenant_id, kind, key) do nothing;

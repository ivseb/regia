-- Chiavi senza salti (dalla simulazione Voltaria: dopo DEM-12 la richiesta nuova era DEM-231).
--
-- Dal 0230 i tipi con prefisso proprio (IMP-, WP-, EVI-...) hanno la chiave da un contatore per tipo,
-- ma alla creazione consumavano lo stesso il numero dello spazio (elements.number, unico per spazio):
-- ogni impatto, work package o evidenza faceva saltare di uno la chiave della richiesta successiva.
-- Ora quegli elementi prendono il numero da un contatore a parte dello spazio, in una fascia riservata
-- (da un miliardo in su): il numero resta unico per spazio e non si vede mai, perché la loro chiave è
-- elements.ref. Il contatore dello spazio serve solo ai tipi che ne portano la chiave.
alter table spaces add column next_aux_number bigint not null default 1 check (next_aux_number > 0);

-- Gli elementi con prefisso già creati passano nella fascia riservata, nello stesso ordine. La chiave non
-- cambia (elements_assign_ref la lascia com'è a parità di prefisso); la data di modifica nemmeno.
alter table elements disable trigger elements_updated;
with r as (
  select e.tenant_id, e.id,
         1000000000 + row_number() over (partition by e.tenant_id, e.space_id order by e.number) as n
  from elements e
  join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
  where t.ref_prefix is not null and e.number is not null and e.number < 1000000000
)
update elements e set number = r.n from r where e.tenant_id = r.tenant_id and e.id = r.id;
alter table elements enable trigger elements_updated;

update spaces s set next_aux_number = coalesce((
  select max(e.number) - 1000000000 from elements e
  where e.tenant_id = s.tenant_id and e.space_id = s.id and e.number >= 1000000000), 0) + 1;

-- Il contatore dello spazio torna subito dopo l'ultima chiave davvero data: il massimo tra i numeri degli
-- elementi rimasti e le chiavi di prima (alias) con la chiave dello spazio, che non vanno riusate. Mai più
-- avanti di dov'era. I salti già avvenuti restano: le chiavi pubblicate non si rinumerano.
update spaces s set next_number = least(s.next_number, greatest(
  coalesce((select max(e.number) from elements e
            where e.tenant_id = s.tenant_id and e.space_id = s.id and e.number < 1000000000), 0),
  coalesce((select max(substr(a.alias, length(s.key) + 2)::bigint) from element_key_aliases a
            where a.tenant_id = s.tenant_id and a.alias ~ ('^' || s.key || '-[0-9]{1,9}$')), 0)
) + 1);

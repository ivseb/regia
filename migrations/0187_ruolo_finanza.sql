-- Verifica di usabilità: il ruolo di sistema «Finanza e PMO» si chiama «Finanza».
--
-- Il PMO non ha il ruolo (né finance.read): in «Chi approva» leggeva «Lo gestisce: Finanza e PMO» e
-- poi non poteva aprire la finanza. Il nome dice ora ciò che il ruolo fa. Si rinomina solo dove il
-- tenant ha tenuto il nome predefinito (in italiano o in inglese): un nome scelto dal tenant resta.
-- Se il tenant ha già un altro ruolo con il nome nuovo, il ruolo resta com'è.

update roles r set name = case when r.name = 'Finance and PMO' then 'Finance' else 'Finanza' end
where r.key = 'finance'
  and r.name in ('Finanza e PMO', 'Finance and PMO')
  and not exists (select 1 from roles o where o.tenant_id = r.tenant_id and o.id <> r.id
                  and o.name = case when r.name = 'Finance and PMO' then 'Finance' else 'Finanza' end);

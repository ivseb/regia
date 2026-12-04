-- Il revisore deve poter leggere tutto, finanza compresa: il ruolo di sistema «auditor» riceve
-- finance.read (mai finance.write) nei tenant esistenti; i nuovi lo hanno già dai ruoli di sistema.
update roles set permissions = permissions || array['finance.read']
  where key = 'auditor' and not permissions @> array['finance.read'];

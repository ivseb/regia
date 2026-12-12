-- L'ordine di priorità delle aree toccate di una richiesta.
--
-- Le aree toccate fanno da deliverable della richiesta: chi la analizza dice in che ordine contano per il business,
-- e quell'ordine passa alle parti del progetto che ne nascono (ext_work_package.impact_id). La colonna è la chiave
-- d'ordine scritta dal riordino; vuota = l'area non ha un ordine (com'è per tutte le aree che ci sono già).
alter table ext_impact add column priority_order integer check (priority_order >= 1);
-- Dentro una richiesta due aree non hanno lo stesso posto.
create unique index ext_impact_request_priority_uq on ext_impact (tenant_id, request_id, priority_order) where priority_order is not null;

-- La posizione che si mostra: 1, 2, 3… tra le aree della richiesta che hanno un ordine e non sono annullate (né
-- cancellate). Un'area annullata non occupa un posto, così i numeri restano senza buchi. Vuota = senza ordine.
-- La leggono l'elenco delle aree toccate e, dal legame impact_id, le parti del progetto: la priorità non si copia.
create function impact_priority(p uuid) returns integer language sql stable as $$
  select (select count(*)::integer from ext_impact y
           join elements ye on ye.tenant_id = y.tenant_id and ye.id = y.element_id and ye.deleted_at is null
           left join options yo on yo.tenant_id = ye.tenant_id and yo.id = ye.state_id
          where y.tenant_id = x.tenant_id and y.request_id = x.request_id and y.priority_order <= x.priority_order
            and coalesce(yo.category, '') <> 'cancelled')
    from ext_impact x
    join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
    left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
   where x.element_id = p and x.priority_order is not null and coalesce(o.category, '') <> 'cancelled'
$$;

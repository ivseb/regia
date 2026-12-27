-- Un ordine in un'altra valuta si salda in quella valuta: 10.000 dollari ordinati e 10.000 fatturati sono un ordine finito
-- anche se il cambio, nel frattempo, è cambiato. Prima si confrontavano gli importi già convertiti, e con un cambio più
-- basso restava aperta una parte che nessuno avrebbe più fatturato. Il fatturato si ricalcola dalle fatture dell'ordine:
-- quelle nella sua valuta al cambio dell'ordine, le altre per il loro valore convertito.
create function cost_order_invoiced(p_tenant uuid, p_order uuid) returns bigint
    language sql stable
    as $$
  select coalesce(round(sum(i.amount_cents) filter (where i.currency = o.currency) * (o.amount_base_cents::numeric / nullif(o.amount_cents, 0))), 0)::bigint
       + coalesce(sum(i.amount_base_cents) filter (where i.currency <> o.currency), 0)::bigint
  from cost_entries o left join cost_entries i on i.tenant_id = o.tenant_id and i.order_id = o.id
  where o.tenant_id = p_tenant and o.id = p_order
  group by o.id, o.amount_base_cents, o.amount_cents
$$;

create or replace function cost_entries_draw_order() returns trigger
    language plpgsql
    as $$
declare
  touched uuid;
begin
  for touched in
    select distinct x.id from (values
      (case when tg_op <> 'INSERT' then old.order_id end),
      (case when tg_op <> 'DELETE' then new.order_id end),
      (case when tg_op = 'UPDATE' and new.kind = 'committed' and new.invoiced_base_cents <> 0 then new.id end)) x(id)
    where x.id is not null order by x.id
  loop
    -- Prima il blocco e poi la somma, in due istruzioni: così due fatture insieme si vedono l'una con l'altra.
    perform 1 from cost_entries where tenant_id = coalesce(new.tenant_id, old.tenant_id) and id = touched for update;
    update cost_entries set invoiced_base_cents = cost_order_invoiced(tenant_id, id), updated_at = now()
      where tenant_id = coalesce(new.tenant_id, old.tenant_id) and id = touched;
  end loop;
  return null;
end $$;
drop trigger cost_entries_draw_order on cost_entries;
create trigger cost_entries_draw_order after insert or delete or update of order_id, amount_cents, currency, amount_base_cents on cost_entries
    for each row execute function cost_entries_draw_order();

update cost_entries o set invoiced_base_cents = cost_order_invoiced(o.tenant_id, o.id)
  where o.kind = 'committed' and o.invoiced_base_cents <> cost_order_invoiced(o.tenant_id, o.id);

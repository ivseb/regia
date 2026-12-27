-- Una fattura può dire quale ordine salda. Prima l'ordine restava intero anche dopo le sue fatture e gli stessi soldi si
-- contavano due volte: un ordine da 200 con 200 di fatture su un budget di 330 dava uno sforamento che non c'era.
-- order_id sta sulla fattura; invoiced_base_cents e order_closed sull'ordine. L'ordine vale ciò che resta da fatturare,
-- zero se è chiuso (il fornitore non fatturerà altro): i totali lo leggono da cost_rollups senza sapere delle fatture.
alter table cost_entries
    add column order_id uuid,
    add column invoiced_base_cents bigint not null default 0,
    add column order_closed boolean not null default false,
    add constraint cost_entries_order_kind_check check (order_id is null or kind = 'actual'),
    add constraint cost_entries_order_self_check check (order_id is distinct from id),
    add constraint cost_entries_tenant_id_order_id_fkey foreign key (tenant_id, order_id)
        references cost_entries (tenant_id, id) on delete set null (order_id);
create index cost_entries_order_idx on cost_entries (tenant_id, order_id) where order_id is not null;

-- Quanto pesa una voce nei totali: il consuntivo per intero, l'ordine per ciò che non è ancora fatturato.
create function cost_entry_weight(p_kind text, p_amount bigint, p_invoiced bigint, p_closed boolean) returns bigint
    language sql immutable
    as $$
  select case when p_kind <> 'committed' then p_amount when p_closed then 0 when p_invoiced = 0 then p_amount
    else greatest(p_amount - p_invoiced, 0) end
$$;

create or replace function cost_rollups_apply() returns trigger
    language plpgsql
    as $$
begin
  if tg_op in ('UPDATE', 'DELETE') then
    insert into cost_rollups as r (tenant_id, element_id, period, cost_category_id, kind, amount_base_cents, capitalizable_base_cents, updated_at)
      select o.tenant_id, o.element_id, date_trunc('month', o.entry_date)::date, o.cost_category_id, o.kind,
             -sum(w.cents), -sum(case when o.capitalizable then w.cents else 0 end), now()
      from old_rows o cross join lateral cost_entry_weight(o.kind, o.amount_base_cents, o.invoiced_base_cents, o.order_closed) w(cents)
      group by 1, 2, 3, 4, 5
    on conflict (tenant_id, element_id, period, cost_category_id, kind) do update
      set amount_base_cents = r.amount_base_cents + excluded.amount_base_cents,
          capitalizable_base_cents = r.capitalizable_base_cents + excluded.capitalizable_base_cents, updated_at = now();
  end if;
  if tg_op in ('INSERT', 'UPDATE') then
    insert into cost_rollups as r (tenant_id, element_id, period, cost_category_id, kind, amount_base_cents, capitalizable_base_cents, updated_at)
      select n.tenant_id, n.element_id, date_trunc('month', n.entry_date)::date, n.cost_category_id, n.kind,
             sum(w.cents), sum(case when n.capitalizable then w.cents else 0 end), now()
      from new_rows n cross join lateral cost_entry_weight(n.kind, n.amount_base_cents, n.invoiced_base_cents, n.order_closed) w(cents)
      group by 1, 2, 3, 4, 5
    on conflict (tenant_id, element_id, period, cost_category_id, kind) do update
      set amount_base_cents = r.amount_base_cents + excluded.amount_base_cents,
          capitalizable_base_cents = r.capitalizable_base_cents + excluded.capitalizable_base_cents, updated_at = now();
  end if;
  return null;
end $$;

-- Il fatturato dell'ordine segue le sue fatture, comunque cambino (a mano, da un file, con l'annullo di un'importazione).
create function cost_entries_draw_order() returns trigger
    language plpgsql
    as $$
begin
  if tg_op <> 'INSERT' and old.order_id is not null then
    update cost_entries set invoiced_base_cents = invoiced_base_cents - old.amount_base_cents, updated_at = now()
      where tenant_id = old.tenant_id and id = old.order_id;
  end if;
  if tg_op <> 'DELETE' and new.order_id is not null then
    update cost_entries set invoiced_base_cents = invoiced_base_cents + new.amount_base_cents, updated_at = now()
      where tenant_id = new.tenant_id and id = new.order_id;
  end if;
  return null;
end $$;
create trigger cost_entries_draw_order after insert or delete or update of order_id, amount_base_cents on cost_entries
    for each row execute function cost_entries_draw_order();

-- Il numero di un documento è unico per fornitore, non per tutta l'azienda: due fornitori hanno entrambi la fattura 12/2027.
-- Le righe importate da file tengono la loro regola, che riconosce un file caricato due volte.
drop index cost_entries_source_uq;
create unique index cost_entries_import_uq on cost_entries (tenant_id, source_ref) where source = 'import' and source_ref is not null;
create unique index cost_entries_document_uq on cost_entries (tenant_id, source, lower(coalesce(supplier, '')), source_ref)
    where source not in ('import', 'work_log') and source_ref is not null;

-- Quanto vale davvero una voce di budget approvata: l'importo scritto più i soldi arrivati, meno quelli spostati altrove.
-- Chi somma solo l'importo scritto continua a contare su un lavoro i soldi già passati a un altro.
create function budget_line_effective(line uuid, amount bigint) returns bigint
    language sql stable
    as $$
  select amount
    + coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = line and t.status = 'approved'), 0)::bigint
    - coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = line and t.status = 'approved'), 0)::bigint
$$;

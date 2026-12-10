-- Il cancello di una fase nato dal modello del piano (non aggiunto a mano): spegnerlo chiede una motivazione,
-- che resta nel registro (verifica di usabilità, P4).
alter table plan_phases add column gate_from_model boolean not null default false;

-- L'ultimo sollecito all'autore di un documento del piano documentale (un secondo nello stesso giorno non avvisa di nuovo).
alter table ext_deliverable add column reminded_at timestamptz;

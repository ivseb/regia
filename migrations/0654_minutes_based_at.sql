-- A quando risalgono le decisioni da cui nasce la bozza salvata del verbale: chi approva vede quelle arrivate dopo.
-- Le bozze già salvate restano senza data: per loro non si può dire niente di certo.
alter table meetings add column minutes_based_at timestamp with time zone;
